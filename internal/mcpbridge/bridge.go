package mcpbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/sshx"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RemoteExecutor defines the SSH/SFTP operations used by the MCP bridge.
// *sshx.Client implements this interface directly.
type RemoteExecutor interface {
	StatFile(ctx context.Context, remotePath string) (sshx.RemoteFileInfo, error)
	ListDir(ctx context.Context, remotePath string) ([]sshx.RemoteFileInfo, error)
	ReadFileWindow(ctx context.Context, remotePath string, offsetLine, limitLines, maxBytes int) (sshx.ReadResult, error)
	TailFile(ctx context.Context, remotePath string, tailBytes int64, maxLines int) (sshx.ReadResult, error)
	WriteFile(ctx context.Context, remotePath string, content []byte) error
	PatchFile(ctx context.Context, remotePath, oldText, newText string, maxFileBytes int64) (sshx.PatchResult, error)
	Exec(ctx context.Context, opts sshx.ExecOptions) (sshx.ExecResult, error)
	ExecWithSudo(ctx context.Context, opts sshx.ExecOptions, sudoPassword string) (sshx.ExecResult, error)
}

// Config configures an ephemeral per-invocation MCP bridge bound to an active SSH tab.
type Config struct {
	Remote    RemoteExecutor
	Safety    *SafetyGate
	Workspace *config.TabWorkspace
	AgentName string
	GetPWD    func() string
}

// Bridge hosts the in-memory MCP server over authenticated loopback Streamable HTTP (or stdio).
type Bridge struct {
	cfg      Config
	server   *mcp.Server
	token    string
	url      string
	httpSrv  *http.Server
	listener net.Listener
	mu       sync.Mutex
	closed   bool
}

// New creates a configured MCP Bridge with all zero-footprint SFTP and SSH exec tools registered.
func New(cfg Config) (*Bridge, error) {
	if cfg.Remote == nil {
		return nil, errors.New("mcpbridge: remote executor is required")
	}
	if cfg.Safety == nil {
		cfg.Safety = NewSafetyGate(nil)
	}

	token, err := generateBearerToken()
	if err != nil {
		return nil, err
	}

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "aish",
		Version: "0.1.0",
	}, nil)

	b := &Bridge{
		cfg:    cfg,
		server: srv,
		token:  token,
	}
	b.registerTools()
	return b, nil
}

// StartHTTP binds the Streamable HTTP MCP server exclusively to 127.0.0.1:0 with Bearer auth.
func (b *Bridge) StartHTTP() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.httpSrv != nil {
		return nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("mcpbridge: listen loopback: %w", err)
	}

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return b.server
	}, nil)

	mux := http.NewServeMux()
	mux.Handle("/mcp", b.requireBearerAuth(mcpHandler))

	httpSrv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	b.listener = ln
	b.httpSrv = httpSrv
	b.url = fmt.Sprintf("http://%s/mcp", ln.Addr().String())

	go func() {
		_ = httpSrv.Serve(ln)
	}()
	return nil
}

// ServeStdio serves the MCP protocol directly over standard input/output.
func (b *Bridge) ServeStdio(ctx context.Context) error {
	return b.server.Run(ctx, &mcp.StdioTransport{})
}

// URL returns the loopback Streamable HTTP endpoint (http://127.0.0.1:<port>/mcp).
func (b *Bridge) URL() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.url
}

// Token returns the per-invocation CSPRNG Bearer token required in Authorization headers.
func (b *Bridge) Token() string {
	return b.token
}

// Close shuts down the loopback HTTP server cleanly.
func (b *Bridge) Close(ctx context.Context) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	srv := b.httpSrv
	b.mu.Unlock()

	if srv != nil {
		return srv.Shutdown(ctx)
	}
	return nil
}

func (b *Bridge) requireBearerAuth(next http.Handler) http.Handler {
	expected := []byte("Bearer " + b.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if len(got) != len(expected) || subtle.ConstantTimeCompare(got, expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="aish-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (b *Bridge) resolveRemotePath(p string) string {
	trimmed := strings.TrimSpace(p)
	pwd := ""
	if b.cfg.GetPWD != nil {
		pwd = strings.TrimSpace(b.cfg.GetPWD())
	}
	if trimmed == "" || trimmed == "." {
		if pwd != "" && strings.HasPrefix(pwd, "/") {
			return pwd
		}
		return "."
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "~") {
		return trimmed
	}
	if pwd != "" && strings.HasPrefix(pwd, "/") {
		return path.Clean(path.Join(pwd, trimmed))
	}
	return trimmed
}

func (b *Bridge) record(tool, summary, outcome string) {
	if b.cfg.Workspace == nil {
		return
	}
	b.cfg.Workspace.RecordMCPAction(config.MCPActionRecord{
		Agent:   b.cfg.AgentName,
		Tool:    tool,
		Summary: summary,
		Outcome: outcome,
	})
}

type sftpListInput struct {
	Path string `json:"path,omitempty" jsonschema:"Remote directory path (defaults to current tracked $PWD)"`
}

type sftpListOutput struct {
	Path    string                `json:"path"`
	Entries []sshx.RemoteFileInfo `json:"entries"`
}

type sftpStatInput struct {
	Path string `json:"path" jsonschema:"Remote file or directory path"`
}

type sftpReadInput struct {
	Path       string `json:"path" jsonschema:"Remote file path"`
	OffsetLine int    `json:"offset_line,omitempty" jsonschema:"1-based starting line number (default 1)"`
	LimitLines int    `json:"limit_lines,omitempty" jsonschema:"Maximum lines to read (default 200)"`
	MaxBytes   int    `json:"max_bytes,omitempty" jsonschema:"Maximum bytes to return (default 65536)"`
}

type sftpTailInput struct {
	Path      string `json:"path" jsonschema:"Remote file path"`
	TailBytes int64  `json:"tail_bytes,omitempty" jsonschema:"Trailing byte window to seek from EOF (default 32768)"`
	MaxLines  int    `json:"max_lines,omitempty" jsonschema:"Maximum trailing lines to return (default 100)"`
}

type sftpWriteInput struct {
	Path    string `json:"path" jsonschema:"Remote file path to create or overwrite"`
	Content string `json:"content" jsonschema:"UTF-8 text content to write"`
}

type sftpWriteOutput struct {
	Path         string `json:"path"`
	BytesWritten int    `json:"bytes_written"`
}

type sftpPatchInput struct {
	Path    string `json:"path" jsonschema:"Remote file path to patch"`
	OldText string `json:"old_text" jsonschema:"Exact unique text snippet to replace"`
	NewText string `json:"new_text" jsonschema:"Replacement text"`
}

type sshExecInput struct {
	Command        string `json:"command" jsonschema:"Remote shell command to execute"`
	TimeoutSec     int    `json:"timeout_sec,omitempty" jsonschema:"Execution timeout in seconds (default 30)"`
	MaxOutputBytes int    `json:"max_output_bytes,omitempty" jsonschema:"Maximum stdout/stderr bytes retained via head+tail truncation"`
	UseSudo        bool   `json:"use_sudo,omitempty" jsonschema:"Run with sudo -S (requires Write mode and explicit user approval)"`
}

func (b *Bridge) registerTools() {
	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_list",
		Description: "List files and directories on the remote SSH server via SFTP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpListInput) (*mcp.CallToolResult, sftpListOutput, error) {
		target := b.resolveRemotePath(in.Path)
		entries, err := b.cfg.Remote.ListDir(ctx, target)
		if err != nil {
			b.record("sftp_list", target, "error")
			return nil, sftpListOutput{}, err
		}
		b.record("sftp_list", fmt.Sprintf("%s (%d entries)", target, len(entries)), "ok")
		return nil, sftpListOutput{Path: target, Entries: entries}, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_stat",
		Description: "Inspect metadata (size, permissions, modified time) of a remote path via SFTP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpStatInput) (*mcp.CallToolResult, sshx.RemoteFileInfo, error) {
		target := b.resolveRemotePath(in.Path)
		info, err := b.cfg.Remote.StatFile(ctx, target)
		if err != nil {
			b.record("sftp_stat", target, "error")
			return nil, sshx.RemoteFileInfo{}, err
		}
		b.record("sftp_stat", fmt.Sprintf("%s (%d bytes)", target, info.Size), "ok")
		return nil, info, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_read",
		Description: "Read a paginated line/byte window of a remote file via SFTP without downloading huge files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpReadInput) (*mcp.CallToolResult, sshx.ReadResult, error) {
		target := b.resolveRemotePath(in.Path)
		res, err := b.cfg.Remote.ReadFileWindow(ctx, target, in.OffsetLine, in.LimitLines, in.MaxBytes)
		if err != nil {
			b.record("sftp_read", target, "error")
			return nil, sshx.ReadResult{}, err
		}
		b.record("sftp_read", fmt.Sprintf("%s (line %d, %d lines)", target, res.StartLine, res.LinesRead), "ok")
		res.Content = wrapUntrusted("sftp_read:"+target, res.Content)
		return nil, res, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_tail",
		Description: "Read the trailing lines of a remote file via SFTP Stat()+Seek() without downloading the whole file.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpTailInput) (*mcp.CallToolResult, sshx.ReadResult, error) {
		target := b.resolveRemotePath(in.Path)
		res, err := b.cfg.Remote.TailFile(ctx, target, in.TailBytes, in.MaxLines)
		if err != nil {
			b.record("sftp_tail", target, "error")
			return nil, sshx.ReadResult{}, err
		}
		b.record("sftp_tail", fmt.Sprintf("%s (%d lines)", target, res.LinesRead), "ok")
		res.Content = wrapUntrusted("sftp_tail:"+target, res.Content)
		return nil, res, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_write",
		Description: "Create or overwrite a remote file via SFTP. Blocked while the tab is in READ-ONLY mode.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpWriteInput) (*mcp.CallToolResult, sftpWriteOutput, error) {
		target := b.resolveRemotePath(in.Path)
		if !b.cfg.Safety.IsWriteAllowed() {
			b.record("sftp_write", target, "denied:read-only")
			return nil, sftpWriteOutput{}, ErrReadOnlyMode
		}
		data := []byte(in.Content)
		if err := b.cfg.Remote.WriteFile(ctx, target, data); err != nil {
			b.record("sftp_write", target, "error")
			return nil, sftpWriteOutput{}, err
		}
		b.record("sftp_write", fmt.Sprintf("%s (%d bytes)", target, len(data)), "ok")
		return nil, sftpWriteOutput{Path: target, BytesWritten: len(data)}, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "sftp_patch",
		Description: "Replace a unique text snippet in a remote file via SFTP. Blocked while the tab is in READ-ONLY mode.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sftpPatchInput) (*mcp.CallToolResult, sshx.PatchResult, error) {
		target := b.resolveRemotePath(in.Path)
		if !b.cfg.Safety.IsWriteAllowed() {
			b.record("sftp_patch", target, "denied:read-only")
			return nil, sshx.PatchResult{}, ErrReadOnlyMode
		}
		res, err := b.cfg.Remote.PatchFile(ctx, target, in.OldText, in.NewText, 0)
		if err != nil {
			b.record("sftp_patch", target, "error")
			return nil, sshx.PatchResult{}, err
		}
		b.record("sftp_patch", target, "ok")
		return nil, res, nil
	})

	mcp.AddTool(b.server, &mcp.Tool{
		Name:        "ssh_exec",
		Description: "Execute a remote command over an isolated SSH exec channel. In READ-ONLY mode, allowlisted diagnostic commands run directly and others require 1-click user confirmation.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sshExecInput) (*mcp.CallToolResult, sshx.ExecResult, error) {
		cmd := strings.TrimSpace(in.Command)
		if cmd == "" {
			return nil, sshx.ExecResult{}, errors.New("command cannot be empty")
		}

		execOpts := sshx.ExecOptions{
			Command:        cmd,
			Timeout:        time.Duration(in.TimeoutSec) * time.Second,
			MaxOutputBytes: in.MaxOutputBytes,
		}

		wantsSudo := in.UseSudo || isSudoCommand(cmd)
		if wantsSudo {
			if !b.cfg.Safety.IsWriteAllowed() {
				b.record("ssh_exec", cmd, "denied:sudo-read-only")
				return nil, sshx.ExecResult{}, ErrReadOnlyMode
			}
			decision, err := b.cfg.Safety.RequestApproval(ctx, ApprovalRequest{
				Kind:    ApprovalSudo,
				Command: cmd,
				Reason:  "Privileged sudo execution requires explicit approval",
			})
			if err != nil {
				b.record("ssh_exec", cmd, "denied:sudo-unapproved")
				return nil, sshx.ExecResult{}, err
			}
			if decision.SudoPassword == "" {
				b.record("ssh_exec", cmd, "denied:missing-sudo-password")
				return nil, sshx.ExecResult{}, errors.New("sudo execution requires password provided at approval time")
			}
			res, err := b.cfg.Remote.ExecWithSudo(ctx, execOpts, decision.SudoPassword)
			if err != nil {
				b.record("ssh_exec", cmd, "error")
				return nil, wrapExecResult(res), err
			}
			b.record("ssh_exec", fmt.Sprintf("sudo: %s (exit=%d)", cmd, res.ExitCode), "ok")
			return nil, wrapExecResult(res), nil
		}

		if !b.cfg.Safety.IsWriteAllowed() && !IsDiagnosticAllowlisted(cmd) {
			if _, err := b.cfg.Safety.RequestApproval(ctx, ApprovalRequest{
				Kind:    ApprovalExec,
				Command: cmd,
				Reason:  "Command is outside the READ-ONLY diagnostic allowlist",
			}); err != nil {
				b.record("ssh_exec", cmd, "denied")
				return nil, sshx.ExecResult{}, err
			}
		}

		res, err := b.cfg.Remote.Exec(ctx, execOpts)
		if err != nil {
			b.record("ssh_exec", cmd, "error")
			return nil, wrapExecResult(res), err
		}
		b.record("ssh_exec", fmt.Sprintf("%s (exit=%d)", cmd, res.ExitCode), "ok")
		return nil, wrapExecResult(res), nil
	})
}

func wrapExecResult(res sshx.ExecResult) sshx.ExecResult {
	res.Stdout = wrapUntrusted("ssh_exec:stdout", res.Stdout)
	res.Stderr = wrapUntrusted("ssh_exec:stderr", res.Stderr)
	return res
}

func generateBearerToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("mcpbridge: generate bearer token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
