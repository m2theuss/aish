package sshx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	DefaultExecTimeout        = 30 * time.Second
	DefaultExecMaxOutputBytes = 64 * 1024
)

// ExecOptions configures a non-PTY isolated SSH exec channel invocation.
type ExecOptions struct {
	Command        string
	Timeout        time.Duration
	MaxOutputBytes int
}

// ExecResult captures bounded stdout/stderr, exit status, and head+tail truncation metadata.
type ExecResult struct {
	Command        string `json:"command"`
	Stdout         string `json:"stdout"`
	Stderr         string `json:"stderr"`
	ExitCode       int    `json:"exit_code"`
	Truncated      bool   `json:"truncated"`
	OmittedBytes   int64  `json:"omitted_bytes"`
	TimedOut       bool   `json:"timed_out,omitempty"`
	DurationMillis int64  `json:"duration_ms"`
}

// Exec runs Command on an isolated SSH exec channel (no PTY) with timeout and head+tail truncation.
func (c *Client) Exec(ctx context.Context, opts ExecOptions) (ExecResult, error) {
	return c.execInternal(ctx, opts, "")
}

// ExecWithSudo executes Command via `sudo -S -p ""` feeding sudoPassword strictly through in-memory stdin.
// Callers (such as mcpbridge) MUST only invoke this in Write mode after explicit user approval.
func (c *Client) ExecWithSudo(ctx context.Context, opts ExecOptions, sudoPassword string) (ExecResult, error) {
	if strings.TrimSpace(opts.Command) == "" {
		return ExecResult{}, fmt.Errorf("command cannot be empty")
	}
	if sudoPassword == "" {
		return ExecResult{}, fmt.Errorf("sudo password cannot be empty")
	}

	wrapped := BuildSudoCommand(opts.Command)
	sudoOpts := opts
	sudoOpts.Command = wrapped
	return c.execInternal(ctx, sudoOpts, sudoPassword)
}

// BuildSudoCommand normalizes a command to run under non-interactive `sudo -S -p "" sh -c <cmd>`.
func BuildSudoCommand(command string) string {
	trimmed := strings.TrimSpace(command)
	if strings.HasPrefix(trimmed, "sudo ") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "sudo "))
	}
	return "sudo -S -p '' sh -c " + shellSingleQuote(trimmed)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func (c *Client) execInternal(ctx context.Context, opts ExecOptions, sudoPassword string) (ExecResult, error) {
	if strings.TrimSpace(opts.Command) == "" {
		return ExecResult{}, fmt.Errorf("command cannot be empty")
	}
	raw, err := c.getRaw()
	if err != nil {
		return ExecResult{}, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultExecTimeout
	}
	maxBytes := opts.MaxOutputBytes
	if maxBytes <= 0 {
		maxBytes = DefaultExecMaxOutputBytes
	}

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sess, err := raw.NewSession()
	if err != nil {
		return ExecResult{}, fmt.Errorf("open ssh exec session: %w", err)
	}
	defer sess.Close()

	stdoutBuf := newHeadTailBuffer(maxBytes)
	stderrBuf := newHeadTailBuffer(maxBytes)
	sess.Stdout = stdoutBuf
	sess.Stderr = stderrBuf

	if sudoPassword != "" {
		pwBytes := make([]byte, len(sudoPassword)+1)
		copy(pwBytes, sudoPassword)
		pwBytes[len(pwBytes)-1] = '\n'
		sess.Stdin = bytes.NewReader(pwBytes)
		defer clear(pwBytes)
	}

	start := time.Now()
	if err := sess.Start(opts.Command); err != nil {
		return ExecResult{}, fmt.Errorf("start remote command: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- sess.Wait()
	}()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-waitCh:
	case <-execCtx.Done():
		timedOut = errors.Is(execCtx.Err(), context.DeadlineExceeded)
		_ = sess.Signal(ssh.SIGKILL)
		_ = sess.Close()
		waitErr = <-waitCh
	}

	exitCode := 0
	if waitErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitStatus()
		} else if !timedOut && !errors.Is(execCtx.Err(), context.Canceled) {
			return ExecResult{}, fmt.Errorf("wait remote command: %w", waitErr)
		} else {
			exitCode = -1
		}
	}

	stdoutStr, outOmitted := stdoutBuf.Render()
	stderrStr, errOmitted := stderrBuf.Render()
	totalOmitted := outOmitted + errOmitted

	res := ExecResult{
		Command:        opts.Command,
		Stdout:         stdoutStr,
		Stderr:         stderrStr,
		ExitCode:       exitCode,
		Truncated:      totalOmitted > 0,
		OmittedBytes:   totalOmitted,
		TimedOut:       timedOut,
		DurationMillis: time.Since(start).Milliseconds(),
	}
	if timedOut {
		return res, context.DeadlineExceeded
	}
	if errors.Is(execCtx.Err(), context.Canceled) {
		return res, context.Canceled
	}
	return res, nil
}

// headTailBuffer retains up to limit bytes by keeping the first half (head) and last half (tail)
// of a stream without unbounded memory growth.
type headTailBuffer struct {
	mu       sync.Mutex
	headMax  int
	tailMax  int
	head     []byte
	tail     []byte
	tailPos  int
	tailFull bool
	total    int64
}

func newHeadTailBuffer(limit int) *headTailBuffer {
	if limit < 64 {
		limit = 64
	}
	headMax := limit / 2
	tailMax := limit - headMax
	return &headTailBuffer{
		headMax: headMax,
		tailMax: tailMax,
		head:    make([]byte, 0, headMax),
		tail:    make([]byte, tailMax),
	}
}

func (b *headTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := len(p)
	b.total += int64(n)

	rem := p
	if len(b.head) < b.headMax {
		need := b.headMax - len(b.head)
		if len(rem) <= need {
			b.head = append(b.head, rem...)
			return n, nil
		}
		b.head = append(b.head, rem[:need]...)
		rem = rem[need:]
	}

	if b.tailMax > 0 && len(rem) > 0 {
		for _, ch := range rem {
			b.tail[b.tailPos] = ch
			b.tailPos = (b.tailPos + 1) % b.tailMax
			if b.tailPos == 0 {
				b.tailFull = true
			}
		}
	}
	return n, nil
}

func (b *headTailBuffer) Render() (string, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.total <= int64(b.headMax+b.tailMax) {
		var tailPart []byte
		if b.tailFull {
			tailPart = append(b.tail[b.tailPos:], b.tail[:b.tailPos]...)
		} else {
			tailPart = b.tail[:b.tailPos]
		}
		combined := make([]byte, 0, len(b.head)+len(tailPart))
		combined = append(combined, b.head...)
		combined = append(combined, tailPart...)
		return string(combined), 0
	}

	tailBytes := make([]byte, 0, b.tailMax)
	if b.tailFull {
		tailBytes = append(tailBytes, b.tail[b.tailPos:]...)
		tailBytes = append(tailBytes, b.tail[:b.tailPos]...)
	} else {
		tailBytes = append(tailBytes, b.tail[:b.tailPos]...)
	}

	omitted := b.total - int64(len(b.head)+len(tailBytes))
	marker := fmt.Sprintf("\n... [%d bytes omitted] ...\n", omitted)

	var out strings.Builder
	out.Grow(len(b.head) + len(marker) + len(tailBytes))
	out.Write(b.head)
	out.WriteString(marker)
	out.Write(tailBytes)
	return out.String(), omitted
}

var _ io.Writer = (*headTailBuffer)(nil)
