package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/matheusmota/aish/internal/i18n"
)

const (
	switcherFontSp   = unit.Sp(12)
	switcherActionSp = unit.Sp(10)
)

// agentChip holds the widgets of one session row of the selector.
type agentChip struct {
	resumeBtn  widget.Clickable
	suspendBtn widget.Clickable
	endBtn     widget.Clickable
	nameBtn    widget.Clickable // double click on the name opens the rename field
	hovered    bool
}

func (tu *tabUI) chip(id int) *agentChip {
	if tu.chips == nil {
		tu.chips = make(map[int]*agentChip)
	}
	c, ok := tu.chips[id]
	if !ok {
		c = &agentChip{}
		tu.chips[id] = c
	}
	return c
}

// pruneChips drops the widgets of sessions that no longer exist.
func (tu *tabUI) pruneChips(infos []AgentInfo) {
	live := make(map[int]bool, len(infos))
	for _, in := range infos {
		live[in.ID] = true
	}
	for id := range tu.chips {
		if !live[id] {
			delete(tu.chips, id)
		}
	}
}

// switcherUI is the state of the agent session selector of one tab.
type switcherUI struct {
	open      bool
	toggleBtn widget.Clickable
	backdrop  widget.Clickable
	list      widget.List
	lastCount int
	scrollTo  int // index to bring into view on the next layout, -1 for none

	// Measured on the last layout, for tests and for the tooltip.
	listRect  image.Rectangle
	tipText   string
	tipAnchor image.Rectangle // row that asked for the tooltip, in workspace coordinates
	tipRect   image.Rectangle // where the tooltip was drawn
	truncated map[int]bool    // sessions whose name does not fit in its row
}

// textWidthPx measures a single line of text in pixels.
func textWidthPx(fonts Fonts, f font.Font, pxPerEm fixed.Int26_6, s string) int {
	fonts.Shaper.LayoutString(text.Parameters{Font: f, PxPerEm: pxPerEm, MaxLines: 1, MaxWidth: 1 << 20, LineHeightScale: 1}, s)
	var w fixed.Int26_6
	for {
		g, ok := fonts.Shaper.NextGlyph()
		if !ok {
			break
		}
		w += g.Advance
	}
	return w.Ceil()
}

// layoutSwitcherButton draws the selector button for the corner of the session bar. It is empty without sessions.
func (a *App) layoutSwitcherButton(gtx layout.Context, tu *tabUI, infos []AgentInfo) layout.Dimensions {
	if len(infos) == 0 {
		return layout.Dimensions{}
	}
	dot := colTextDim
	for _, in := range infos {
		if in.Foreground {
			dot = in.Color
		}
	}
	return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return clickable(gtx, &tu.switcher.toggleBtn, func(gtx layout.Context) layout.Dimensions {
			bg := colBgInput
			if tu.switcher.open || tu.switcher.toggleBtn.Hovered() {
				bg = colBgHover
			}
			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Left: unit.Dp(9), Right: unit.Dp(9), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return inkCenteredLabel(gtx, unit.Sp(11), func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawDot(gtx, dot, unit.Dp(8)) }),
							layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), colTextPrimary, i18n.T("agent.switcher.count", len(infos)), 1)
							}),
						)
					})
				})
			})
			call := macro.Stop()
			drawBox(gtx, image.Rectangle{Max: dims.Size}, bg, colBorder)
			call.Add(gtx.Ops)
			return dims
		})
	})
}

// drawDot fills a circle of the given diameter, laid out as a square.
func drawDot(gtx layout.Context, c color.NRGBA, d unit.Dp) layout.Dimensions {
	px := gtx.Dp(d)
	r := image.Rect(0, 0, px, px)
	defer clip.UniformRRect(r, px/2).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return layout.Dimensions{Size: r.Size()}
}

// switcherState applies the button click and keeps the scroll target up to date. Call it once per frame.
func (tu *tabUI) switcherState(gtx layout.Context, infos []AgentInfo) {
	sw := &tu.switcher
	if sw.toggleBtn.Clicked(gtx) {
		sw.open = !sw.open
		if sw.open {
			sw.scrollTo = switcherScrollTarget(infos, sw.lastCount)
		}
	}
	if len(infos) == 0 {
		sw.open = false
	} else if len(infos) > sw.lastCount && sw.open {
		sw.scrollTo = len(infos) - 1 // a new session is always brought into view
	}
	sw.lastCount = len(infos)
	tu.pruneChips(infos)
}

// layoutSwitcherList draws the floating list under the session bar, over the terminal. barH is the height of the
// session bar, in pixels. Everything is in the coordinates of the workspace.
func (a *App) layoutSwitcherList(gtx layout.Context, tu *tabUI, infos []AgentInfo, barH int) {
	sw := &tu.switcher
	sw.listRect, sw.tipText, sw.tipRect, sw.truncated = image.Rectangle{}, "", image.Rectangle{}, map[int]bool{}
	if !sw.open || len(infos) == 0 {
		return
	}
	size := gtx.Constraints.Max

	// Click outside closes it.
	if sw.backdrop.Clicked(gtx) {
		sw.open = false
		return
	}
	bd := op.Offset(image.Pt(0, barH)).Push(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-barH))
	sw.backdrop.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	bd.Pop()

	w := switcherListWidth(gtx.Metric, size.X)
	h := switcherListHeight(gtx.Metric, len(infos), size.Y-barH-2*gtx.Dp(unit.Dp(4)))
	x := size.X - w - gtx.Dp(unit.Dp(8))
	if x < 0 {
		x = 0
	}
	y := barH + gtx.Dp(unit.Dp(4))
	sw.listRect = image.Rect(x, y, x+w, y+h)

	if sw.scrollTo >= 0 {
		sw.list.List.Axis = layout.Vertical
		sw.list.ScrollTo(sw.scrollTo)
		sw.scrollTo = -1
	}

	card := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	drawBox(gtx, image.Rect(0, 0, w, h), colBgModal, colBorder)
	inner := clip.Rect(image.Rect(0, 0, w, h)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(w, h))
	sw.list.Axis = layout.Vertical
	sw.list.Layout(lgtx, len(infos), func(gtx layout.Context, i int) layout.Dimensions {
		return a.layoutSwitcherRow(gtx, tu, infos[i], i, y, x)
	})
	a.drawListScrollbar(gtx, sw, len(infos), w, h)
	inner.Pop()
	card.Pop()

	// Tooltip with the full name, drawn above the list and outside its clip.
	if sw.tipText != "" {
		a.drawSwitcherTip(gtx, sw, size)
	}
}

// drawListScrollbar draws a thin scrollbar on the right of the list when it scrolls.
func (a *App) drawListScrollbar(gtx layout.Context, sw *switcherUI, n, w, h int) {
	if !switcherScrolls(gtx.Metric, n, h) {
		return
	}
	p := sw.list.Position
	count := p.Count
	if count <= 0 || count >= n {
		return
	}
	thumbH := h * count / n
	if thumbH < gtx.Dp(unit.Dp(16)) {
		thumbH = gtx.Dp(unit.Dp(16))
	}
	rowH := gtx.Dp(unit.Dp(switcherRowDp))
	scrolled := p.First*rowH + p.Offset
	total := n * rowH
	top := 0
	if total > h {
		top = (h - thumbH) * scrolled / (total - h)
	}
	if top < 0 {
		top = 0
	}
	if top+thumbH > h {
		top = h - thumbH
	}
	bar := gtx.Dp(unit.Dp(3))
	fillRect(gtx.Ops, image.Rect(w-bar-2, top, w-2, top+thumbH), colTextDim)
}

// layoutSwitcherRow draws one session: color dot, name and, at the right, the state or (on hover) the actions.
func (a *App) layoutSwitcherRow(gtx layout.Context, tu *tabUI, info AgentInfo, idx, listY, listX int) layout.Dimensions {
	sw := &tu.switcher
	chip := tu.chip(info.ID)
	rowH := gtx.Dp(unit.Dp(switcherRowDp))
	w := gtx.Constraints.Max.X
	size := image.Pt(w, rowH)

	// Hover: the whole row, including its buttons, counts as hovered. The handler is added after the row content
	// (on top) in pass through mode, so it sees the pointer and still lets the buttons below it see it too.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: chip, Kinds: pointer.Enter | pointer.Leave | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				chip.hovered = true
			case pointer.Leave, pointer.Cancel:
				chip.hovered = false
			}
		}
	}

	if chip.hovered {
		fillRect(gtx.Ops, image.Rectangle{Max: size}, colBgHover)
	}
	name := "@" + info.DisplayName
	var nameW int
	rowGtx := gtx
	rowGtx.Constraints = layout.Exact(size)
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return a.switcherRowContent(gtx, tu, chip, info, name, &nameW)
		})
	})

	full := textWidthPx(a.fonts, a.fonts.UI, fixed.I(gtx.Sp(switcherFontSp)), name)
	if nameW > 0 && full > nameW {
		sw.truncated[info.ID] = true
		if chip.hovered {
			sw.tipText = name
			// Row position in the workspace, from the list position of the previous frame.
			top := listY + (idx-sw.list.Position.First)*rowH - sw.list.Position.Offset
			sw.tipAnchor = image.Rect(listX, top, listX+w, top+rowH)
		}
	}
	fillRect(gtx.Ops, image.Rect(0, rowH-1, w, rowH), colBorder)

	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, chip)
	area.Pop()
	pass.Pop()
	return layout.Dimensions{Size: size}
}

// switcherRowContent lays out the inside of a row: color dot, name and the state or the hover actions.
func (a *App) switcherRowContent(gtx layout.Context, tu *tabUI, chip *agentChip, info AgentInfo, name string, nameW *int) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawDot(gtx, info.Color, unit.Dp(9)) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if tu.rename.editing(info.ID, renameInList) {
				return a.layoutRenameField(gtx, &tu.rename, gtx.Constraints.Max.X)
			}
			*nameW = gtx.Constraints.Max.X
			return clickable(gtx, &chip.nameBtn, func(gtx layout.Context) layout.Dimensions {
				mat := colorMaterial(gtx.Ops, colTextPrimary)
				lbl := widget.Label{MaxLines: 1, Truncator: "..."}
				return lbl.Layout(gtx, a.fonts.Shaper, a.fonts.UI, switcherFontSp, name, mat)
			})
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if chip.hovered && !tu.rename.editing(info.ID, renameInList) {
				return a.layoutSwitcherActions(gtx, chip, info)
			}
			stateTxt := i18n.T("agent.state.active")
			if info.Suspended {
				stateTxt = i18n.T("agent.state.suspended")
			}
			return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), stateColor(info.Suspended), stateTxt, 1)
		}),
	)
}

// layoutSwitcherActions draws the hover actions: Resume (suspended) or Suspend (active), and End.
func (a *App) layoutSwitcherActions(gtx layout.Context, chip *agentChip, info AgentInfo) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if info.Suspended {
					return drawFlatButton(gtx, a.fonts, &chip.resumeBtn, i18n.T("agent.resume"), switcherActionSp, colReadOnlyBg, colBgHover, colReadOnly, colReadOnly, unit.Dp(6), unit.Dp(2))
				}
				return drawFlatButton(gtx, a.fonts, &chip.suspendBtn, i18n.T("agent.suspend"), switcherActionSp, colBgInput, colBgHover, colTextPrimary, colTextDim, unit.Dp(6), unit.Dp(2))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return drawFlatButton(gtx, a.fonts, &chip.endBtn, i18n.T("agent.end"), switcherActionSp, colDangerBg, colDanger, colTextPrimary, colDanger, unit.Dp(6), unit.Dp(2))
		}),
	)
}

// drawSwitcherTip draws the tooltip with the full session name just below the hovered row.
func (a *App) drawSwitcherTip(gtx layout.Context, sw *switcherUI, size image.Point) {
	pad := gtx.Dp(unit.Dp(6))
	tw := textWidthPx(a.fonts, a.fonts.UI, fixed.I(gtx.Sp(switcherFontSp)), sw.tipText)
	boxW := tw + 2*pad + 2
	if max := size.X - 8; boxW > max {
		boxW = max
	}
	boxH := gtx.Dp(unit.Dp(switcherRowDp)) - gtx.Dp(unit.Dp(6))
	x := sw.tipAnchor.Min.X + gtx.Dp(unit.Dp(10))
	if x+boxW > size.X-4 {
		x = size.X - 4 - boxW
	}
	y := sw.tipAnchor.Max.Y + 2
	if y+boxH > size.Y {
		y = sw.tipAnchor.Min.Y - boxH - 2
	}
	sw.tipRect = image.Rect(x, y, x+boxW, y+boxH)
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	drawBox(gtx, image.Rect(0, 0, boxW, boxH), colBgInput, colBorderFocus)
	tg := gtx
	tg.Constraints = layout.Exact(image.Pt(boxW, boxH))
	layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(tg, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, a.fonts, a.fonts.UI, switcherFontSp, colTextPrimary, sw.tipText, 1)
		})
	})
	st.Pop()
}
