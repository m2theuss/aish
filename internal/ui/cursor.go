package ui

import (
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

// clickable lays out a clickable widget and shows the pointing hand cursor over it.
func clickable(gtx layout.Context, btn *widget.Clickable, w layout.Widget) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		dims := w(gtx)
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()
		return dims
	})
}
