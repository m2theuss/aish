package sshx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

const (
	DefaultReadMaxBytes = 64 * 1024
	DefaultReadLines    = 200
	DefaultTailBytes    = 32 * 1024
	DefaultTailLines    = 100
)

var (
	ErrPatchTargetNotFound  = errors.New("patch target text not found in remote file")
	ErrPatchTargetAmbiguous = errors.New("patch target text matched multiple times in remote file")
)

// RemoteFileInfo describes metadata for a remote file or directory entry via SFTP.
type RemoteFileInfo struct {
	Name    string      `json:"name"`
	Path    string      `json:"path"`
	Size    int64       `json:"size"`
	Mode    os.FileMode `json:"mode"`
	IsDir   bool        `json:"is_dir"`
	ModTime time.Time   `json:"mod_time"`
}

// ReadResult returns a bounded slice of remote file content with truncation metadata.
type ReadResult struct {
	Path         string `json:"path"`
	Content      string `json:"content"`
	TotalBytes   int64  `json:"total_bytes"`
	StartLine    int    `json:"start_line,omitempty"`
	LinesRead    int    `json:"lines_read"`
	OmittedBytes int64  `json:"omitted_bytes"`
	Truncated    bool   `json:"truncated"`
}

// PatchResult reports the outcome of an exact text replacement via SFTP.
type PatchResult struct {
	Path      string `json:"path"`
	BytesSize int    `json:"bytes_size"`
}

func (c *Client) ensureSFTP() (*sftp.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.raw == nil {
		return nil, ErrClientClosed
	}
	if c.sftp != nil {
		if _, err := c.sftp.Getwd(); err == nil {
			return c.sftp, nil
		}
		_ = c.sftp.Close()
		c.sftp = nil
	}

	sc, err := sftp.NewClient(c.raw)
	if err != nil {
		return nil, fmt.Errorf("open sftp subsystem: %w", err)
	}
	c.sftp = sc
	return sc, nil
}

// StatFile inspects remote path metadata via SFTP without downloading file contents.
func (c *Client) StatFile(ctx context.Context, remotePath string) (RemoteFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return RemoteFileInfo{}, err
	}
	sc, err := c.ensureSFTP()
	if err != nil {
		return RemoteFileInfo{}, err
	}
	info, err := sc.Stat(remotePath)
	if err != nil {
		return RemoteFileInfo{}, fmt.Errorf("sftp stat %q: %w", remotePath, err)
	}
	return RemoteFileInfo{
		Name:    info.Name(),
		Path:    remotePath,
		Size:    info.Size(),
		Mode:    info.Mode(),
		IsDir:   info.IsDir(),
		ModTime: info.ModTime().UTC(),
	}, nil
}

// ListDir lists entries in a remote directory via SFTP, sorted with directories first.
func (c *Client) ListDir(ctx context.Context, remotePath string) ([]RemoteFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sc, err := c.ensureSFTP()
	if err != nil {
		return nil, err
	}
	entries, err := sc.ReadDir(remotePath)
	if err != nil {
		return nil, fmt.Errorf("sftp readdir %q: %w", remotePath, err)
	}

	out := make([]RemoteFileInfo, 0, len(entries))
	for _, info := range entries {
		out = append(out, RemoteFileInfo{
			Name:    info.Name(),
			Path:    path.Join(remotePath, info.Name()),
			Size:    info.Size(),
			Mode:    info.Mode(),
			IsDir:   info.IsDir(),
			ModTime: info.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// ReadFileWindow streams a remote file starting at 1-based offsetLine, bounding both lines and bytes.
func (c *Client) ReadFileWindow(ctx context.Context, remotePath string, offsetLine, limitLines, maxBytes int) (ReadResult, error) {
	if err := ctx.Err(); err != nil {
		return ReadResult{}, err
	}
	if offsetLine < 1 {
		offsetLine = 1
	}
	if limitLines <= 0 {
		limitLines = DefaultReadLines
	}
	if maxBytes <= 0 {
		maxBytes = DefaultReadMaxBytes
	}

	sc, err := c.ensureSFTP()
	if err != nil {
		return ReadResult{}, err
	}
	f, err := sc.Open(remotePath)
	if err != nil {
		return ReadResult{}, fmt.Errorf("sftp open %q: %w", remotePath, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return ReadResult{}, fmt.Errorf("sftp stat %q: %w", remotePath, err)
	}

	reader := bufio.NewReaderSize(f, 32*1024)
	var out strings.Builder
	currentLine := 0
	linesRead := 0
	bytesRead := int64(0)
	truncated := false

	for {
		if err := ctx.Err(); err != nil {
			return ReadResult{}, err
		}
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			currentLine++
			bytesRead += int64(len(line))
			if currentLine >= offsetLine {
				if linesRead >= limitLines || out.Len()+len(line) > maxBytes {
					if out.Len() == 0 && len(line) > maxBytes {
						out.WriteString(line[:maxBytes])
						linesRead++
					}
					truncated = true
					break
				}
				out.WriteString(line)
				linesRead++
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return ReadResult{}, fmt.Errorf("sftp read %q: %w", remotePath, readErr)
		}
	}

	omitted := info.Size() - int64(out.Len())
	if omitted < 0 {
		omitted = 0
	}
	if !truncated && offsetLine > 1 && info.Size() > int64(out.Len()) {
		truncated = true
	}

	return ReadResult{
		Path:         remotePath,
		Content:      out.String(),
		TotalBytes:   info.Size(),
		StartLine:    offsetLine,
		LinesRead:    linesRead,
		OmittedBytes: omitted,
		Truncated:    truncated,
	}, nil
}

// TailFile reads only the trailing byte window of a remote file using Stat()+Seek() so multi-GB logs are never downloaded.
func (c *Client) TailFile(ctx context.Context, remotePath string, tailBytes int64, maxLines int) (ReadResult, error) {
	if err := ctx.Err(); err != nil {
		return ReadResult{}, err
	}
	if tailBytes <= 0 {
		tailBytes = DefaultTailBytes
	}
	if maxLines <= 0 {
		maxLines = DefaultTailLines
	}

	sc, err := c.ensureSFTP()
	if err != nil {
		return ReadResult{}, err
	}
	f, err := sc.Open(remotePath)
	if err != nil {
		return ReadResult{}, fmt.Errorf("sftp open %q: %w", remotePath, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return ReadResult{}, fmt.Errorf("sftp stat %q: %w", remotePath, err)
	}
	size := info.Size()
	if size == 0 {
		return ReadResult{
			Path:       remotePath,
			TotalBytes: 0,
		}, nil
	}

	startOffset := int64(0)
	if size > tailBytes {
		startOffset = size - tailBytes
		if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
			return ReadResult{}, fmt.Errorf("sftp seek %q: %w", remotePath, err)
		}
	}

	data, err := io.ReadAll(io.LimitReader(f, tailBytes))
	if err != nil {
		return ReadResult{}, fmt.Errorf("sftp tail read %q: %w", remotePath, err)
	}

	trimmedMidLine := false
	if startOffset > 0 {
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 && nl+1 < len(data) {
			data = data[nl+1:]
			trimmedMidLine = true
		}
	}

	rawText := string(data)
	allLines := splitKeepLines(rawText)
	truncated := startOffset > 0 || trimmedMidLine
	if len(allLines) > maxLines {
		allLines = allLines[len(allLines)-maxLines:]
		truncated = true
	}

	content := strings.Join(allLines, "")
	omitted := size - int64(len(content))
	if omitted < 0 {
		omitted = 0
	}

	return ReadResult{
		Path:         remotePath,
		Content:      content,
		TotalBytes:   size,
		LinesRead:    len(allLines),
		OmittedBytes: omitted,
		Truncated:    truncated,
	}, nil
}

// WriteFile writes content to remotePath over SFTP (creating or truncating).
func (c *Client) WriteFile(ctx context.Context, remotePath string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sc, err := c.ensureSFTP()
	if err != nil {
		return err
	}
	f, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("sftp open for write %q: %w", remotePath, err)
	}

	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return fmt.Errorf("sftp write %q: %w", remotePath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("sftp close %q: %w", remotePath, err)
	}
	return nil
}

// PatchFile performs a deterministic single-occurrence replacement in remotePath over SFTP.
func (c *Client) PatchFile(ctx context.Context, remotePath, oldText, newText string, maxFileBytes int64) (PatchResult, error) {
	if err := ctx.Err(); err != nil {
		return PatchResult{}, err
	}
	if oldText == "" {
		return PatchResult{}, fmt.Errorf("oldText cannot be empty")
	}
	if maxFileBytes <= 0 {
		maxFileBytes = 2 * 1024 * 1024 // 2 MiB safety cap for in-memory patching
	}

	sc, err := c.ensureSFTP()
	if err != nil {
		return PatchResult{}, err
	}
	f, err := sc.Open(remotePath)
	if err != nil {
		return PatchResult{}, fmt.Errorf("sftp open %q: %w", remotePath, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return PatchResult{}, fmt.Errorf("sftp stat %q: %w", remotePath, err)
	}
	if info.Size() > maxFileBytes {
		_ = f.Close()
		return PatchResult{}, fmt.Errorf("remote file %q exceeds patch size limit (%d > %d bytes)", remotePath, info.Size(), maxFileBytes)
	}

	raw, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	_ = f.Close()
	if err != nil {
		return PatchResult{}, fmt.Errorf("sftp read %q: %w", remotePath, err)
	}

	text := string(raw)
	count := strings.Count(text, oldText)
	if count == 0 {
		return PatchResult{}, fmt.Errorf("%w: %s", ErrPatchTargetNotFound, remotePath)
	}
	if count > 1 {
		return PatchResult{}, fmt.Errorf("%w (%d occurrences): %s", ErrPatchTargetAmbiguous, count, remotePath)
	}

	updated := []byte(strings.Replace(text, oldText, newText, 1))
	if err := c.WriteFile(ctx, remotePath, updated); err != nil {
		return PatchResult{}, err
	}
	return PatchResult{
		Path:      remotePath,
		BytesSize: len(updated),
	}, nil
}

func splitKeepLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
