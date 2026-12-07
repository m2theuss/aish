//go:build linux && !cgo

package ui

import (
	"errors"
	"fmt"
	"os"
	"time"
)

var errLinuxCGORequired = errors.New("aish GUI on Linux requires building natively with CGO_ENABLED=1 (Wayland/X11/EGL headers)")

type windowHandle struct{}

func (h *windowHandle) invalidate() {}

// RunMainLoop reports that native Linux GUI builds require CGO_ENABLED=1 for X11/Wayland windowing.
func RunMainLoop(a *App, autoExitAfter time.Duration) {
	if err := a.Run(autoExitAfter); err != nil {
		fmt.Fprintf(os.Stderr, "aish: %v\n", err)
		os.Exit(1)
	}
}

// Run returns errLinuxCGORequired when built for Linux with CGO_ENABLED=0.
func (a *App) Run(_ time.Duration) error {
	return errLinuxCGORequired
}
