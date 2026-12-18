package ui

import (
	"github.com/matheusmota/aish/internal/i18n"
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/matheusmota/aish/internal/terminal"
)

// TerminalView renders a TabSession's VT100 grid on the GPU and handles keyboard, mouse, selection, and clipboard.
type TerminalView struct {
	focusTag   struct{}
	scrollX    int // horizontal scroll in pixels when the area is narrower than the minimum columns
	maxScrollX int
	needFocus  bool
	dragging   bool
	dragPos    image.Point // last pointer position (pixels) while dragging a selection
	scrollAt   time.Time   // time of the last autoscroll step; zero while the pointer is inside the text
	scrollRest float64     // fraction of a line carried between autoscroll steps
	cellW      int
	cellH      int
	ascent     int
	lastPxPer  fixed.Int26_6
	filters    []event.Filter
}

// RequestFocus schedules keyboard focus acquisition on the next frame.
func (tv *TerminalView) RequestFocus() {
	tv.needFocus = true
}

// Focus immediately requests keyboard focus on the terminal viewport for the current frame.
func (tv *TerminalView) Focus(gtx layout.Context) {
	tv.needFocus = false
	gtx.Execute(key.FocusCmd{Tag: &tv.focusTag})
}

func (tv *TerminalView) ensureFilters() []event.Filter {
	if tv.filters != nil {
		return tv.filters
	}
	specialKeys := []key.Name{
		key.NameEnter,
		key.NameReturn,
		key.NameTab,
		key.NameEscape,
		key.NameDeleteBackward,
		key.NameDeleteForward,
		key.NameLeftArrow,
		key.NameRightArrow,
		key.NameUpArrow,
		key.NameDownArrow,
		key.NameHome,
		key.NameEnd,
		key.NamePageUp,
		key.NamePageDown,
		key.NameF1, key.NameF2, key.NameF3, key.NameF4,
		key.NameF5, key.NameF6, key.NameF7, key.NameF8,
		key.NameF9, key.NameF10, key.NameF11, key.NameF12,
	}

	filters := make([]event.Filter, 0, len(specialKeys)+6)
	filters = append(filters,
		key.FocusFilter{Target: &tv.focusTag},
		pointer.Filter{
			Target:  &tv.focusTag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -120, Max: 120},
			ScrollX: pointer.ScrollRange{Min: -120, Max: 120},
		},
		transfer.TargetFilter{Target: &tv.focusTag, Type: "application/text"},
		// Match all Ctrl+<key> and Ctrl+Shift+<key> shortcuts without suppressing printable EditEvents.
		key.Filter{Focus: &tv.focusTag, Required: key.ModCtrl, Optional: key.ModShift | key.ModAlt | key.ModSuper},
		key.Filter{Focus: &tv.focusTag, Name: "2", Required: key.ModAlt, Optional: key.ModShift},
	)
	for _, name := range specialKeys {
		filters = append(filters, key.Filter{
			Focus:    &tv.focusTag,
			Name:     name,
			Optional: key.ModShift | key.ModAlt | key.ModCtrl,
		})
	}
	tv.filters = filters
	return tv.filters
}

func (tv *TerminalView) ensureCellMetrics(gtx layout.Context, fonts Fonts) {
	pxPerEm := fixed.I(gtx.Sp(terminalFontSize()))
	if pxPerEm <= 0 {
		pxPerEm = fixed.I(13)
	}
	if tv.cellW > 0 && tv.cellH > 0 && tv.lastPxPer == pxPerEm {
		return
	}
	tv.lastPxPer = pxPerEm

	fonts.Shaper.LayoutString(text.Parameters{
		Font:            fonts.Mono,
		PxPerEm:         pxPerEm,
		MaxLines:        1,
		MaxWidth:        1 << 20,
		LineHeightScale: 1,
	}, "M")
	g, ok := fonts.Shaper.NextGlyph()
	for {
		if _, more := fonts.Shaper.NextGlyph(); !more {
			break
		}
	}
	if !ok {
		tv.cellW = 8
		tv.cellH = 17
		tv.ascent = 13
		return
	}

	adv := g.Advance.Ceil()
	if adv < 6 {
		adv = 8
	}
	asc := g.Ascent.Ceil()
	desc := g.Descent.Ceil()
	h := asc + desc + 3
	if h < 12 {
		h = 16
	}
	tv.cellW = adv
	tv.cellH = h
	tv.ascent = asc + 1
}

// Layout processes input events, updates dynamic cols x rows, and draws the terminal grid and inline @ compose bar.
func (tv *TerminalView) Layout(gtx layout.Context, fonts Fonts, tab *TabSession, allowFocus bool) layout.Dimensions {
	size := gtx.Constraints.Max
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}

	fillRect(gtx.Ops, image.Rectangle{Max: size}, colBgTerminal)
	if tab == nil {
		return layout.Dimensions{Size: size}
	}

	tv.ensureCellMetrics(gtx, fonts)

	padX := gtx.Dp(unit.Dp(termPadXDp))
	padY := gtx.Dp(unit.Dp(termPadYDp))
	compose := tab.Router.ComposeState()
	composeHeight := 0
	if compose.Active {
		composeHeight = gtx.Dp(unit.Dp(34))
	}

	gridW := size.X - padX*2
	gridH := size.Y - padY*2 - composeHeight
	// Never squeeze below the minimum columns: keep them and scroll horizontally instead.
	if min := termMinCols * tv.cellW; gridW < min {
		gridW = min
	}
	if gridH < tv.cellH*3 {
		gridH = tv.cellH * 3
	}

	cols := gridW / tv.cellW
	rows := gridH / tv.cellH
	if cols < termMinCols {
		cols = termMinCols
	}
	if rows < termMinRows {
		rows = termMinRows
	}
	tab.Resize(cols, rows)
	tv.scrollX, tv.maxScrollX = clampHScroll(tv.scrollX, cols*tv.cellW+2*padX, size.X)
	drawPadX := padX - tv.scrollX

	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &tv.focusTag)
	if allowFocus {
		key.InputHintOp{Tag: &tv.focusTag, Hint: key.HintAny}.Add(gtx.Ops)
	}
	tv.processEvents(gtx, tab, drawPadX, padY, allowFocus)
	tv.autoScroll(gtx, tab, drawPadX, padY, rows)
	if tv.needFocus && allowFocus {
		tv.needFocus = false
		gtx.Execute(key.FocusCmd{Tag: &tv.focusTag})
	}
	area.Pop()

	snap := tab.ViewEngine().Snapshot()
	focused := gtx.Focused(&tv.focusTag) && allowFocus
	gridClip := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	tv.drawGrid(gtx, fonts, tab, snap, drawPadX, padY, focused && !compose.Active)
	gridClip.Pop()
	tv.drawScrollbar(gtx.Ops, snap, size.X, size.Y-composeHeight)
	tv.drawHScrollbar(gtx, size.X, size.Y-composeHeight, cols*tv.cellW+2*padX)

	if compose.Active {
		barRect := image.Rect(0, size.Y-composeHeight, size.X, size.Y)
		tv.drawComposeBar(gtx, fonts, barRect, compose, tab.composeHint(compose))
	}
	tv.drawNotice(gtx, fonts, tab.Notice(), size, composeHeight)

	return layout.Dimensions{Size: size}
}

func (tv *TerminalView) processEvents(gtx layout.Context, tab *TabSession, padX, padY int, allowFocus bool) {
	filters := tv.ensureFilters()
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			tab.invalidate()
		case pointer.Event:
			tv.handlePointer(gtx, tab, e, padX, padY, allowFocus)
		case transfer.DataEvent:
			rc := e.Open()
			if rc != nil {
				data, err := io.ReadAll(io.LimitReader(rc, 256*1024))
				_ = rc.Close()
				if err == nil && len(data) > 0 {
					tab.noteTextPaste()
					tab.HandleKey(terminal.KeyEvent{
						Kind: terminal.KeyPaste,
						Text: string(data),
					})
				}
			}
		case key.EditEvent:
			if !allowFocus || e.Text == "" {
				continue
			}
			tab.ViewEngine().ClearSelection()
			for _, r := range e.Text {
				if r == '\r' || r == '\n' {
					tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})
				} else {
					tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: r})
				}
			}
		case key.Event:
			if !allowFocus || e.State != key.Press {
				continue
			}
			tv.handleKeyPress(gtx, tab, e)
		}
	}
}

func (tv *TerminalView) handlePointer(gtx layout.Context, tab *TabSession, e pointer.Event, padX, padY int, allowFocus bool) {
	col := (int(e.Position.X) - padX) / tv.cellW
	row := (int(e.Position.Y) - padY) / tv.cellH

	switch e.Kind {
	case pointer.Scroll:
		if e.Modifiers.Contain(key.ModCtrl) {
			if e.Scroll.Y < 0 {
				AdjustZoom(zoomStep)
			} else if e.Scroll.Y > 0 {
				AdjustZoom(-zoomStep)
			}
			tab.invalidate()
			return
		}
		// Shift plus wheel, or a horizontal wheel, moves the view sideways when the terminal is wider than the window.
		if dx := e.Scroll.X; dx != 0 || e.Modifiers.Contain(key.ModShift) {
			if dx == 0 {
				dx = e.Scroll.Y
			}
			if tv.maxScrollX > 0 {
				tv.scrollX, _ = clampHScroll(tv.scrollX+hScrollStep(dx, tv.cellW), tv.maxScrollX+1, 1)
				tab.invalidate()
				return
			}
		}
		if n := wheelLines(e.Scroll.Y); n != 0 {
			// A full screen agent (alternate screen) has no history of its own to show: the wheel goes to it as
			// mouse reports, or as arrow keys when it did not ask for the mouse. The shell is never affected.
			if !tab.WheelToAgent(wheelDirection(e.Scroll.Y), col, row) {
				tab.ViewEngine().ScrollLines(historyWheelLines(e.Scroll.Y))
				if tv.dragging {
					// The text under the pointer changed: extend the selection without waiting for a move.
					tv.dragPos = image.Pt(int(e.Position.X), int(e.Position.Y))
					tab.ViewEngine().UpdateSelection(col, row)
				}
			}
		}
		tab.invalidate()

	case pointer.Press:
		if allowFocus {
			gtx.Execute(key.FocusCmd{Tag: &tv.focusTag})
		}
		if e.Buttons.Contain(pointer.ButtonSecondary) {
			if tab.ViewEngine().HasSelection() {
				sel := tab.ViewEngine().SelectedText()
				if sel != "" {
					gtx.Execute(clipboard.WriteCmd{
						Type: "application/text",
						Data: io.NopCloser(strings.NewReader(sel)),
					})
				}
				tab.ViewEngine().ClearSelection()
				tab.invalidate()
			} else {
				gtx.Execute(clipboard.ReadCmd{Tag: &tv.focusTag})
				tab.BeginImagePaste()
			}
			return
		}
		if e.Buttons.Contain(pointer.ButtonPrimary) {
			tv.dragging = true
			tv.dragPos = image.Pt(int(e.Position.X), int(e.Position.Y))
			tv.stopAutoScroll()
			tab.ViewEngine().StartSelection(col, row)
			tab.invalidate()
		}

	case pointer.Drag:
		if tv.dragging {
			tv.dragPos = image.Pt(int(e.Position.X), int(e.Position.Y))
			tab.ViewEngine().UpdateSelection(col, row)
			tab.invalidate()
		}

	case pointer.Release, pointer.Cancel:
		tv.dragging = false
		tv.stopAutoScroll()
	}
}

func (tv *TerminalView) stopAutoScroll() {
	tv.scrollAt = time.Time{}
	tv.scrollRest = 0
}

// autoScroll scrolls the history while a selection is dragged past the top or bottom of the text, even if the
// pointer stays still (no pointer event arrives then, so the next frame is requested explicitly). The amount
// depends only on the elapsed time, never on how many frames were drawn.
func (tv *TerminalView) autoScroll(gtx layout.Context, tab *TabSession, padX, padY, rows int) {
	if !tv.dragging {
		return
	}
	eng := tab.ViewEngine()
	dir, dist := dragEdge(tv.dragPos.Y, padY, rows, tv.cellH)
	if dir == 0 || eng.IsAltScreen() {
		tv.stopAutoScroll()
		return
	}
	if tv.scrollAt.IsZero() {
		tv.scrollAt = gtx.Now
	}
	elapsed := gtx.Now.Sub(tv.scrollAt)
	tv.scrollAt = gtx.Now
	var n int
	n, tv.scrollRest = autoScrollLines(dist, elapsed, tv.scrollRest)
	row := 0
	if dir < 0 {
		eng.ScrollLines(n)
	} else {
		eng.ScrollLines(-n)
		row = rows - 1
	}
	eng.UpdateSelection((tv.dragPos.X-padX)/tv.cellW, row)
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(autoScrollInterval)})
}

func (tv *TerminalView) handleKeyPress(gtx layout.Context, tab *TabSession, e key.Event) {
	ctrl := e.Modifiers.Contain(key.ModCtrl)
	shift := e.Modifiers.Contain(key.ModShift)
	alt := e.Modifiers.Contain(key.ModAlt)

	// Clipboard shortcuts: Ctrl+Shift+C / Ctrl+Shift+V (plus Ctrl+C when selection is active).
	if ctrl && shift && strings.EqualFold(string(e.Name), "C") {
		if sel := tab.ViewEngine().SelectedText(); sel != "" {
			gtx.Execute(clipboard.WriteCmd{
				Type: "application/text",
				Data: io.NopCloser(strings.NewReader(sel)),
			})
			tab.ViewEngine().ClearSelection()
		}
		return
	}
	if ctrl && shift && strings.EqualFold(string(e.Name), "V") {
		gtx.Execute(clipboard.ReadCmd{Tag: &tv.focusTag})
		tab.BeginImagePaste()
		return
	}
	if ctrl && !shift && strings.EqualFold(string(e.Name), "C") && tab.ViewEngine().HasSelection() {
		if sel := tab.ViewEngine().SelectedText(); sel != "" {
			gtx.Execute(clipboard.WriteCmd{
				Type: "application/text",
				Data: io.NopCloser(strings.NewReader(sel)),
			})
			tab.ViewEngine().ClearSelection()
			tab.invalidate()
			return
		}
	}

	if ctrl && !alt {
		if d, reset, ok := zoomKey(string(e.Name)); ok {
			if reset {
				ResetZoom()
			} else {
				AdjustZoom(d)
			}
			tab.invalidate()
			return
		}
	}

	// Alt+2 / Alt+Shift+2 fallback shortcut to force local @ composition.
	if alt && string(e.Name) == "2" {
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyForceAtCompose})
		return
	}

	// Shift+PageUp / Shift+PageDown local scrollback navigation.
	if shift && e.Name == key.NamePageUp {
		tab.ViewEngine().ScrollLines(10)
		tab.invalidate()
		return
	}
	if shift && e.Name == key.NamePageDown {
		tab.ViewEngine().ScrollLines(-10)
		tab.invalidate()
		return
	}

	if ctrl && len(e.Name) == 1 {
		ch := e.Name[0]
		if ch >= 'A' && ch <= 'Z' {
			ctrlByte := ch - 'A' + 1
			switch ch {
			case 'C':
				tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyCtrlC})
			case 'U':
				tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyCtrlU})
			case 'V':
				gtx.Execute(clipboard.ReadCmd{Tag: &tv.focusTag})
				tab.BeginImagePaste()
			default:
				tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte{ctrlByte}})
			}
			return
		}
		switch ch {
		case '[':
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEscape})
			return
		case '\\':
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte{0x1c}})
			return
		case ']':
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte{0x1d}})
			return
		case '2', '@':
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyForceAtCompose})
			return
		}
	}

	switch e.Name {
	case key.NameEnter, key.NameReturn:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})
	case key.NameDeleteBackward:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyBackspace})
	case key.NameDeleteForward:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyDelete})
	case key.NameTab:
		if shift {
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[Z")})
		} else {
			tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyTab})
		}
	case key.NameEscape:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEscape})
	case key.NameLeftArrow:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyLeft})
	case key.NameRightArrow:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRight})
	case key.NameUpArrow:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyUp})
	case key.NameDownArrow:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyDown})
	case key.NameHome:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyHome})
	case key.NameEnd:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnd})
	case key.NamePageUp:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[5~")})
	case key.NamePageDown:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[6~")})
	case key.NameF1:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1bOP")})
	case key.NameF2:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1bOQ")})
	case key.NameF3:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1bOR")})
	case key.NameF4:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1bOS")})
	case key.NameF5:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[15~")})
	case key.NameF6:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[17~")})
	case key.NameF7:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[18~")})
	case key.NameF8:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[19~")})
	case key.NameF9:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[20~")})
	case key.NameF10:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[21~")})
	case key.NameF11:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[23~")})
	case key.NameF12:
		tab.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRawSSH, RawBytes: []byte("\x1b[24~")})
	}
}

func (tv *TerminalView) drawGrid(gtx layout.Context, fonts Fonts, tab *TabSession, snap terminal.ScreenSnapshot, padX, padY int, showCursor bool) {
	pxPerEm := tv.lastPxPer
	var glyphBuf [16]text.Glyph

	// Pass 1: Batched horizontal background runs (including selection tint and cursor block).
	for rowIdx, line := range snap.Lines {
		y0 := padY + rowIdx*tv.cellH
		y1 := y0 + tv.cellH

		runStart := 0
		var runCol color.NRGBA
		hasRun := false

		for colIdx, cell := range line {
			bg := cell.BG
			if tab.ViewEngine().IsSelected(colIdx, rowIdx) {
				bg = colBgSelection
			}
			if showCursor && !snap.CursorHidden && rowIdx == snap.CursorY && colIdx == snap.CursorX {
				bg = colCursor
			}

			drawBg := bg != colBgTerminal
			if !drawBg {
				if hasRun {
					fillRect(gtx.Ops, image.Rect(padX+runStart*tv.cellW, y0, padX+colIdx*tv.cellW, y1), runCol)
					hasRun = false
				}
				continue
			}

			if !hasRun {
				runStart = colIdx
				runCol = bg
				hasRun = true
			} else if bg != runCol {
				fillRect(gtx.Ops, image.Rect(padX+runStart*tv.cellW, y0, padX+colIdx*tv.cellW, y1), runCol)
				runStart = colIdx
				runCol = bg
			}
		}
		if hasRun {
			fillRect(gtx.Ops, image.Rect(padX+runStart*tv.cellW, y0, padX+len(line)*tv.cellW, y1), runCol)
		}
	}

	// Pass 2: Crisp glyph shaping per visible non-blank cell aligned strictly to monospace grid.
	if !showCursor && !snap.CursorHidden && snap.CursorY >= 0 && snap.CursorY < snap.Rows && snap.CursorX >= 0 && snap.CursorX < snap.Cols {
		cx0 := padX + snap.CursorX*tv.cellW
		cy0 := padY + snap.CursorY*tv.cellH
		strokeRect(gtx.Ops, image.Rect(cx0, cy0, cx0+tv.cellW, cy0+tv.cellH), colTextDim, 1)
	}
	for rowIdx, line := range snap.Lines {
		y0 := padY + rowIdx*tv.cellH
		baselineY := y0 + tv.ascent

		for colIdx, cell := range line {
			if cell.Width == 0 || cell.Content == "" || cell.Content == " " {
				if cell.Underline {
					fg := cell.FG
					x0 := padX + colIdx*tv.cellW
					fillRect(gtx.Ops, image.Rect(x0, y0+tv.cellH-2, x0+tv.cellW, y0+tv.cellH-1), fg)
				}
				continue
			}

			fg := cell.FG
			if showCursor && !snap.CursorHidden && rowIdx == snap.CursorY && colIdx == snap.CursorX {
				fg = colBgTerminal
			}

			f := fonts.Mono
			if cell.Bold {
				f.Weight = font.Bold
			}
			if cell.Italic {
				f.Style = font.Italic
			}

			x0 := padX + colIdx*tv.cellW
			if cell.Underline {
				w := tv.cellW
				if cell.Width > 1 {
					w *= cell.Width
				}
				fillRect(gtx.Ops, image.Rect(x0, y0+tv.cellH-2, x0+w, y0+tv.cellH-1), fg)
			}

			fonts.Shaper.LayoutString(text.Parameters{
				Font:             f,
				PxPerEm:          pxPerEm,
				MaxLines:         1,
				MaxWidth:         1 << 20,
				LineHeightScale:  1,
				DisableSpaceTrim: true,
			}, renderContent(cell.Content))

			gs := glyphBuf[:0]
			for {
				g, ok := fonts.Shaper.NextGlyph()
				if !ok {
					break
				}
				gs = append(gs, g)
			}
			if len(gs) == 0 {
				continue
			}

			// shaper.Shape(gs) places gs[0]'s dot at (0, 0) and ignores glyph Y offsets.
			dot := f32.Pt(float32(x0)+float32(gs[0].X)/64.0, float32(baselineY))
			t := op.Affine(f32.AffineId().Offset(dot)).Push(gtx.Ops)
			path := fonts.Shaper.Shape(gs)
			outline := clip.Outline{Path: path}.Op().Push(gtx.Ops)
			paint.ColorOp{Color: fg}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			outline.Pop()
			if call := fonts.Shaper.Bitmaps(gs); call != (op.CallOp{}) {
				call.Add(gtx.Ops)
			}
			t.Pop()
		}
	}
}

func (tv *TerminalView) drawScrollbar(ops *op.Ops, snap terminal.ScreenSnapshot, width, height int) {
	if snap.ScrollbackLen <= 0 || height <= 8 {
		return
	}
	total := snap.ScrollbackLen + snap.Rows
	if total <= snap.Rows {
		return
	}

	barW := 4
	thumbH := (height * snap.Rows) / total
	if thumbH < 18 {
		thumbH = 18
	}
	avail := height - thumbH
	topLine := snap.ScrollbackLen - snap.ScrollOffset
	thumbY := 0
	if snap.ScrollbackLen > 0 {
		thumbY = (avail * topLine) / snap.ScrollbackLen
	}
	r := image.Rect(width-barW-2, thumbY, width-2, thumbY+thumbH)
	fillRect(ops, r, colBorder)
}

func (tv *TerminalView) drawComposeBar(gtx layout.Context, fonts Fonts, bar image.Rectangle, compose terminal.ComposeState, hint string) {
	fillRect(gtx.Ops, bar, colBgCompose)
	fillRect(gtx.Ops, image.Rect(bar.Min.X, bar.Min.Y, bar.Max.X, bar.Min.Y+1), colAtGreen)

	runes := []rune(compose.Text)
	cur := compose.Cursor
	if cur < 0 {
		cur = 0
	}
	if cur > len(runes) {
		cur = len(runes)
	}
	display := string(runes[:cur]) + "|" + string(runes[cur:])

	off := op.Offset(bar.Min).Push(gtx.Ops)
	barGtx := gtx
	barGtx.Constraints = layout.Exact(bar.Size())
	layout.Inset{
		Left:   unit.Dp(10),
		Right:  unit.Dp(10),
		Top:    unit.Dp(7),
		Bottom: unit.Dp(6),
	}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, fonts, fonts.UI, unit.Sp(11), colAtGreen, strings.ToUpper(i18n.T("agent.label")), 1)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, fonts, fonts.Mono, unit.Sp(13), colAtGreen, display, 1)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, fonts, fonts.UI, unit.Sp(11), colTextMuted, hint, 1)
			}),
		)
	})
	off.Pop()
}

// wheelDirection is the direction of one wheel event, whatever the size of the delta the system reports: 1 scrolls
// up, -1 scrolls down and 0 is no scroll. A full screen agent such as Claude Code receives one report (or arrow
// key) in this direction per event.
func wheelDirection(dy float32) int {
	switch {
	case dy < 0:
		return 1
	case dy > 0:
		return -1
	}
	return 0
}

// historyWheelLines is the history scroll for one wheel event: the configured lines per wheel event (see
// WheelStep), in the direction of the wheel (positive scrolls up). The horizontal scroll keeps using wheelLines.
func historyWheelLines(dy float32) int { return wheelDirection(dy) * WheelStep() }

// wheelLines converts a wheel delta (negative is up, in Gio scroll units: about 10 per notch on X11) into history
// lines: positive scrolls up. A notch moves 1 line, small touchpad deltas move at least one line and a single
// event never jumps more than 30 lines.
func wheelLines(dy float32) int {
	if dy == 0 {
		return 0
	}
	mag := dy
	if mag < 0 {
		mag = -mag
	}
	n := int(mag*0.1 + 0.5)
	if n < 1 {
		n = 1
	}
	if n > 30 {
		n = 30
	}
	if dy < 0 {
		return n
	}
	return -n
}

// hScrollStep converts a wheel delta into a horizontal scroll in pixels: about 3 columns per notch, at
// least one column.
func hScrollStep(dx float32, cellW int) int {
	n := wheelLines(dx) // negative for dx > 0
	return -n * cellW
}

// drawHScrollbar draws a thin horizontal scrollbar at the bottom of the grid when the content is wider than the view.
func (tv *TerminalView) drawHScrollbar(gtx layout.Context, viewW, bottomY, contentW int) {
	if tv.maxScrollX <= 0 || contentW <= 0 {
		return
	}
	h := gtx.Dp(unit.Dp(hScrollBarDp))
	track := image.Rect(0, bottomY-h, viewW, bottomY)
	fillRect(gtx.Ops, track, colBgSidebar)
	thumbW := viewW * viewW / contentW
	if thumbW < 24 {
		thumbW = 24
	}
	x := (viewW - thumbW) * tv.scrollX / tv.maxScrollX
	fillRect(gtx.Ops, image.Rect(x, bottomY-h, x+thumbW, bottomY), colTextDim)
}
