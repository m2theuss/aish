package ptyx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"

	gopty "github.com/aymanbagabas/go-pty"
)

// SpawnOptions configures a local CLI process attached to a native pseudoterminal.
type SpawnOptions struct {
	Command     string
	Args        []string
	Dir         string
	Env         []string
	Cols        int
	Rows        int
	SysProcAttr *syscall.SysProcAttr
	PostStart   func(pid int)
}

// Session manages a single local process attached to Windows ConPTY or Linux /dev/ptmx.
type Session struct {
	pty       gopty.Pty
	cmd       *gopty.Cmd
	done      chan struct{}
	waitErr   error
	closeOnce sync.Once
	mu        sync.Mutex
	closed    bool
}

// Spawn starts a local CLI process inside a native pseudoterminal with inherited environment.
func Spawn(ctx context.Context, opts SpawnOptions) (*Session, error) {
	if strings.TrimSpace(opts.Command) == "" {
		return nil, errors.New("ptyx: command cannot be empty")
	}
	cols := opts.Cols
	if cols <= 0 {
		cols = 80
	}
	rows := opts.Rows
	if rows <= 0 {
		rows = 24
	}

	p, err := newPty(cols, rows)
	if err != nil {
		return nil, fmt.Errorf("ptyx: open pty: %w", err)
	}
	if err := p.Resize(cols, rows); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("ptyx: initial resize %dx%d: %w", cols, rows, err)
	}

	cmdPath := opts.Command
	if !filepath.IsAbs(cmdPath) {
		resolved, err := exec.LookPath(cmdPath)
		if err != nil {
			_ = p.Close()
			return nil, fmt.Errorf("ptyx: resolve %q on PATH: %w", opts.Command, err)
		}
		cmdPath = resolved
	}

	cmd := p.CommandContext(ctx, cmdPath, opts.Args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	cmd.Env = mergeEnv(os.Environ(), opts.Env)
	if opts.SysProcAttr != nil {
		cmd.SysProcAttr = opts.SysProcAttr
	}

	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("ptyx: start %q: %w", opts.Command, err)
	}
	if opts.PostStart != nil && cmd.Process != nil {
		opts.PostStart(cmd.Process.Pid)
	}

	s := &Session{
		pty:  p,
		cmd:  cmd,
		done: make(chan struct{}),
	}

	go func() {
		s.waitErr = cmd.Wait()
		close(s.done)
		// On Windows ConPTY, closing the pseudoconsole after process exit signals EOF on the output pipe
		// without dropping bytes already buffered in the pipe.
		if runtime.GOOS == "windows" {
			s.closePTY()
		} else if up, ok := p.(gopty.UnixPty); ok {
			// The parent still holds the slave fd it handed to the child; until it is closed the master never
			// sees EIO/EOF after the child exits, so readers would block forever. Closing only the slave lets
			// the master drain buffered output and then report EIO.
			_ = up.Slave().Close()
		}
	}()

	return s, nil
}

// Read reads ANSI/VT output emitted by the attached CLI process.
func (s *Session) Read(p []byte) (int, error) {
	return s.pty.Read(p)
}

// Write forwards raw keyboard/paste bytes to the attached CLI process.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return 0, os.ErrClosed
	}
	return s.pty.Write(p)
}

// Resize updates the local pseudoterminal dimensions.
func (s *Session) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return fmt.Errorf("ptyx: invalid dimensions %dx%d", cols, rows)
	}
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return os.ErrClosed
	}
	return s.pty.Resize(cols, rows)
}

// Done returns a channel closed once the child process terminates.
func (s *Session) Done() <-chan struct{} {
	return s.done
}

// Wait blocks until the child process exits and returns its exit error, if any.
func (s *Session) Wait() error {
	<-s.done
	return s.waitErr
}

// Close terminates the child process if still running and releases the pseudoterminal handle.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	select {
	case <-s.done:
	default:
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	}

	err := s.closePTY()
	<-s.done
	return err
}

func (s *Session) closePTY() error {
	var err error
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		err = s.pty.Close()
	})
	return err
}

func mergeEnv(base, overrides []string) []string {
	idx := make(map[string]int, len(base)+len(overrides)+1)
	out := make([]string, 0, len(base)+len(overrides)+1)
	caseInsensitive := runtime.GOOS == "windows"

	put := func(kv string) {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return
		}
		norm := k
		if caseInsensitive {
			norm = strings.ToUpper(k)
		}
		if pos, exists := idx[norm]; exists {
			out[pos] = kv
			return
		}
		idx[norm] = len(out)
		out = append(out, kv)
	}

	for _, kv := range base {
		put(kv)
	}
	if _, hasTerm := idx["TERM"]; !hasTerm {
		put("TERM=xterm-256color")
	}
	for _, kv := range overrides {
		put(kv)
	}
	return out
}
