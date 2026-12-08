//go:build windows

package ptyx

import "errors"

// SupportsSuspend is false on Windows: ConPTY children cannot be paused reliably; suspend only detaches.
const SupportsSuspend = false

var errUnsupported = errors.New("ptyx: operation not supported on windows")

// Suspend is not supported on Windows.
func (s *Session) Suspend() error { return errUnsupported }

// Resume is not supported on Windows.
func (s *Session) Resume() error { return errUnsupported }

// Interrupt sends Ctrl+C by writing ETX to the console.
func (s *Session) Interrupt() error {
	_, err := s.Write([]byte{0x03})
	return err
}

// Kill terminates the child process.
func (s *Session) Kill() error {
	if s.cmd != nil && s.cmd.Process != nil {
		return s.cmd.Process.Kill()
	}
	return errors.New("ptyx: process not started")
}
