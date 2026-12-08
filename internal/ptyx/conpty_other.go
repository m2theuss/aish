//go:build !windows

package ptyx

import gopty "github.com/aymanbagabas/go-pty"

func newPty(cols, rows int) (gopty.Pty, error) { return gopty.New() }
