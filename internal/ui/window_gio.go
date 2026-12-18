//go:build windows || (linux && cgo)

package ui

import (
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
)

type windowHandle struct {
	w *app.Window
}

func (h *windowHandle) invalidate() {
	if h != nil && h.w != nil {
		h.w.Invalidate()
	}
}

// RunMainLoop launches the Gio window loop on the OS main thread.
func RunMainLoop(a *App, autoExitAfter time.Duration) {
	go func() {
		if err := a.Run(autoExitAfter); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

// Run creates the native OS window and executes the Gio frame loop until closed.
func (a *App) Run(autoExitAfter time.Duration) error {
	// Application id: Wayland app_id and X11 class, matches StartupWMClass in aish.desktop.
	app.ID = AppID
	w := new(app.Window)
	w.Option(
		app.Title("aish"),
		app.Size(unit.Dp(1040), unit.Dp(680)),
		app.MinSize(unit.Dp(minWindowWDp), unit.Dp(minWindowHDp)),
	)
	a.win = &windowHandle{w: w}

	if autoExitAfter > 0 {
		timer := time.NewTimer(autoExitAfter)
		defer timer.Stop()
		go func() {
			<-timer.C
			os.Exit(0)
		}()
	}

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.ViewEvent:
			handleViewEvent(e)
		case app.DestroyEvent:
			a.FlushZoom()
			a.FlushWheelStep()
			a.CloseAllTabs()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.Layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
