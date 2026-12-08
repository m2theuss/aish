package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// handleZoomInput applies window wide zoom shortcuts that no focused widget consumed, and registers a
// scroll area under the whole window so Ctrl plus scroll zooms the interface anywhere.
func (a *App) handleZoomInput(gtx layout.Context) {
	filters := []event.Filter{
		pointer.Filter{Target: &a.zoomTag, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -120, Max: 120}},
	}
	for _, n := range []key.Name{"+", "=", "-", "_", "0"} {
		filters = append(filters, key.Filter{Name: n, Required: key.ModCtrl, Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if d, reset, ok := zoomKey(string(e.Name)); ok {
				if reset {
					ResetZoom()
				} else {
					AdjustZoom(d)
				}
			}
		case pointer.Event:
			if e.Kind == pointer.Scroll && e.Modifiers.Contain(key.ModCtrl) {
				if e.Scroll.Y < 0 {
					AdjustZoom(zoomStep)
				} else if e.Scroll.Y > 0 {
					AdjustZoom(-zoomStep)
				}
			}
		}
	}
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.zoomTag)
	area.Pop()
}
