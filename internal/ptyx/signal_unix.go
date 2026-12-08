//go:build !windows

package ptyx

import (
	"errors"
	"syscall"
)

// SupportsSuspend reports whether the process can be paused and resumed.
const SupportsSuspend = true

func (s *Session) signalGroup(sig syscall.Signal) error {
	if s.cmd == nil || s.cmd.Process == nil {
		return errors.New("ptyx: process not started")
	}
	pid := s.cmd.Process.Pid
	// The child is a session leader (Setsid), so its pid is also its process group id.
	if err := syscall.Kill(-pid, sig); err != nil {
		return syscall.Kill(pid, sig)
	}
	return nil
}

// Suspend pauses the child process group (SIGSTOP).
func (s *Session) Suspend() error { return s.signalGroup(syscall.SIGSTOP) }

// Resume continues a suspended child process group (SIGCONT).
func (s *Session) Resume() error { return s.signalGroup(syscall.SIGCONT) }

// Interrupt sends SIGINT to the child process group.
func (s *Session) Interrupt() error { return s.signalGroup(syscall.SIGINT) }

// Kill forcibly ends the child process group, resuming it first if it is stopped.
func (s *Session) Kill() error {
	_ = s.signalGroup(syscall.SIGCONT)
	return s.signalGroup(syscall.SIGKILL)
}
