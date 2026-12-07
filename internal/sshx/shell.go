package sshx

import (
	"fmt"
	"io"
	"sync"

	"golang.org/x/crypto/ssh"
)

// ShellOptions configures the interactive PTY shell channel.
type ShellOptions struct {
	Term string
	Cols int
	Rows int
}

// ShellSession wraps the interactive SSH PTY shell channel multiplexed on Client.
type ShellSession struct {
	mu      sync.Mutex
	session *ssh.Session
	stdin   io.WriteCloser
	stdout  io.Reader
	stderr  io.Reader
	closed  bool
}

// OpenShell opens an interactive PTY shell session over the active SSH connection.
func (c *Client) OpenShell(opts ShellOptions) (*ShellSession, error) {
	raw, err := c.getRaw()
	if err != nil {
		return nil, err
	}

	if opts.Term == "" {
		opts.Term = "xterm-256color"
	}
	if opts.Cols <= 0 {
		opts.Cols = 80
	}
	if opts.Rows <= 0 {
		opts.Rows = 24
	}

	sess, err := raw.NewSession()
	if err != nil {
		return nil, fmt.Errorf("open ssh shell session: %w", err)
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty(opts.Term, opts.Rows, opts.Cols, modes); err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("request remote pty: %w", err)
	}

	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("ssh stdin pipe: %w", err)
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("ssh stdout pipe: %w", err)
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("ssh stderr pipe: %w", err)
	}

	if err := sess.Shell(); err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("start remote shell: %w", err)
	}

	return &ShellSession{
		session: sess,
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
	}, nil
}

// Write forwards raw terminal input bytes to the remote shell PTY.
func (s *ShellSession) Write(p []byte) (int, error) {
	s.mu.Lock()
	closed := s.closed
	stdin := s.stdin
	s.mu.Unlock()
	if closed || stdin == nil {
		return 0, io.ErrClosedPipe
	}
	return stdin.Write(p)
}

// Stdout returns the remote shell stdout stream.
func (s *ShellSession) Stdout() io.Reader {
	return s.stdout
}

// Stderr returns the remote shell stderr stream.
func (s *ShellSession) Stderr() io.Reader {
	return s.stderr
}

// Resize notifies the remote PTY of updated terminal dimensions.
func (s *ShellSession) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return fmt.Errorf("invalid terminal dimensions %dx%d", cols, rows)
	}
	s.mu.Lock()
	closed := s.closed
	sess := s.session
	s.mu.Unlock()
	if closed || sess == nil {
		return io.ErrClosedPipe
	}
	return sess.WindowChange(rows, cols)
}

// Wait blocks until the remote shell exits.
func (s *ShellSession) Wait() error {
	return s.session.Wait()
}

// Close closes the interactive SSH shell session.
func (s *ShellSession) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	stdin := s.stdin
	sess := s.session
	s.mu.Unlock()

	if stdin != nil {
		_ = stdin.Close()
	}
	if sess != nil {
		return sess.Close()
	}
	return nil
}
