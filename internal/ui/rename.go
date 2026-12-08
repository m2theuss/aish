package ui

import (
	"errors"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/i18n"
)

// renameWhere says which name was double clicked: the one in the selector list or the one in the session bar.
type renameWhere int

const (
	renameInList renameWhere = iota + 1
	renameInBar
)

const (
	renameBarFieldDp = 170 // width of the rename field in the session bar
	renameBarLabelDp = 170 // widest the name label gets in the session bar
)

// renameUI is the rename field state of one tab. Only one field is open at a time.
type renameUI struct {
	active   bool
	id       int // session being renamed
	where    renameWhere
	ed       widget.Editor
	err      string
	backdrop widget.Clickable

	needFocus bool
	sawFocus  bool
	errRect   image.Rectangle // where the error message was drawn
}

// start opens the field for a session with its current name selected.
func (r *renameUI) start(id int, where renameWhere, current string) {
	r.active, r.id, r.where, r.err = true, id, where, ""
	r.ed.SingleLine, r.ed.Submit = true, true
	r.ed.SetText(current)
	r.ed.SetCaret(0, r.ed.Len())
	r.needFocus, r.sawFocus = true, false
}

// cancel closes the field without changing anything.
func (r *renameUI) cancel() { r.active, r.err, r.errRect = false, "", image.Rectangle{} }

func (r *renameUI) editing(id int, where renameWhere) bool {
	return r.active && r.id == id && r.where == where
}

// renameMessage turns a refusal from RenameAgent into the text shown to the user.
func renameMessage(err error) string {
	switch {
	case errors.Is(err, ErrAgentNameEmpty):
		return i18n.T("agent.rename.empty")
	case errors.Is(err, ErrAgentNameInUse):
		return i18n.T("agent.rename.inuse")
	}
	return err.Error()
}

// renameUpdate reads the field's input once per frame, before it is laid out: Enter confirms, Esc and losing the
// focus cancel, typing clears the error.
func (tu *tabUI) renameUpdate(gtx layout.Context, infos []AgentInfo) {
	r := &tu.rename
	if !r.active {
		return
	}
	found := false
	for _, in := range infos {
		if in.ID == r.id {
			found = true
		}
	}
	if !found || (r.where == renameInList && !tu.switcher.open) {
		r.cancel()
		return
	}
	if r.needFocus {
		r.needFocus = false
		gtx.Execute(key.FocusCmd{Tag: &r.ed})
	}
	if gtx.Focused(&r.ed) {
		r.sawFocus = true
	} else if r.sawFocus {
		r.cancel()
		tu.termView.RequestFocus()
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &r.ed, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			r.cancel()
			tu.termView.RequestFocus()
			return
		}
	}
	for {
		ev, ok := r.ed.Update(gtx)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case widget.ChangeEvent:
			r.err = ""
		case widget.SubmitEvent:
			if err := tu.session.RenameAgent(r.id, e.Text); err != nil {
				r.err = renameMessage(err)
				continue
			}
			r.cancel()
			tu.termView.RequestFocus()
			return
		}
	}
}

// layoutRenameField draws the rename field with the given width.
func (a *App) layoutRenameField(gtx layout.Context, r *renameUI, width int) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
	border := colBorderFocus
	if r.err != "" {
		border = colDanger
	}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return drawEditorBody(gtx, a.fonts, &r.ed, "", switcherFontSp)
	})
	call := macro.Stop()
	drawBox(gtx, image.Rectangle{Max: dims.Size}, colBgInput, border)
	call.Add(gtx.Ops)
	return dims
}

// layoutRenameLayer draws the click catcher of a rename started in the session bar: a click outside cancels.
// barH is the session bar height in pixels.
func (a *App) layoutRenameLayer(gtx layout.Context, tu *tabUI, barH int) {
	r := &tu.rename
	if !r.active {
		return
	}
	size := gtx.Constraints.Max
	if r.where == renameInBar {
		if r.backdrop.Clicked(gtx) {
			r.cancel()
			tu.termView.RequestFocus()
			return
		}
		st := op.Offset(image.Pt(0, barH)).Push(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(size.X, size.Y-barH))
		r.backdrop.Layout(bg, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
	}
}

// layoutRenameError draws the refusal message above everything else, under the session bar or under the list.
func (a *App) layoutRenameError(gtx layout.Context, tu *tabUI, barH int) {
	r := &tu.rename
	r.errRect = image.Rectangle{}
	if !r.active || r.err == "" {
		return
	}
	size := gtx.Constraints.Max
	w := gtx.Dp(unit.Dp(260))
	if w > size.X-8 {
		w = size.X - 8
	}
	h := gtx.Dp(unit.Dp(switcherRowDp)) - gtx.Dp(unit.Dp(6))
	x := size.X - w - gtx.Dp(unit.Dp(8))
	y := barH + gtx.Dp(unit.Dp(4))
	if r.where == renameInList && !tu.switcher.listRect.Empty() {
		lr := tu.switcher.listRect
		x, y = lr.Max.X-w, lr.Max.Y+gtx.Dp(unit.Dp(4))
		if y+h > size.Y {
			y = lr.Min.Y - h - gtx.Dp(unit.Dp(4))
		}
	}
	if x < 0 {
		x = 0
	}
	r.errRect = image.Rect(x, y, x+w, y+h)
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	drawBox(gtx, image.Rect(0, 0, w, h), colDangerBg, colDanger)
	eg := gtx
	eg.Constraints = layout.Exact(image.Pt(w, h))
	layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(eg, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, a.fonts, a.fonts.UI, switcherFontSp, colTextPrimary, r.err, 1)
			})
		})
	})
	st.Pop()
}

// layoutBarName draws the name of the foreground session in the session bar: a label that opens the rename field on a
// double click, or the field itself while renaming. It is empty when no session is in front.
func (a *App) layoutBarName(gtx layout.Context, tu *tabUI, infos []AgentInfo) layout.Dimensions {
	var fg *AgentInfo
	for i := range infos {
		if infos[i].Foreground {
			fg = &infos[i]
		}
	}
	if fg == nil {
		return layout.Dimensions{}
	}
	return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if tu.rename.editing(fg.ID, renameInBar) {
			return a.layoutRenameField(gtx, &tu.rename, gtx.Dp(unit.Dp(renameBarFieldDp)))
		}
		if max := gtx.Dp(unit.Dp(renameBarLabelDp)); gtx.Constraints.Max.X > max {
			gtx.Constraints.Max.X = max
		}
		return clickable(gtx, &tu.barNameBtn, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawDot(gtx, fg.Color, unit.Dp(8)) }),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					mat := colorMaterial(gtx.Ops, colTextPrimary)
					lbl := widget.Label{MaxLines: 1, Truncator: "..."}
					return lbl.Layout(gtx, a.fonts.Shaper, a.fonts.UI, unit.Sp(11), "@"+fg.DisplayName, mat)
				}),
			)
		})
	})
}
