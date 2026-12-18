package ui

import (
	"image"
	"strconv"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/i18n"
)

// wheelMenuUI is the small popup opened by the "lines per wheel event" button in the top bar. Unlike the zoom menu
// it also closes on Esc: it takes the keyboard focus while open, so the Esc never reaches the terminal.
type wheelMenuUI struct {
	open      bool
	levelBtn  widget.Clickable
	minusBtn  widget.Clickable
	plusBtn   widget.Clickable
	backdrop  widget.Clickable
	focusTag  bool
	needFocus bool            // take the keyboard on the first frame the popup is drawn, when its tag exists
	rect      image.Rectangle // last laid out card, for tests
}

// wheelPersist keeps the lines per wheel event in the preferences file, the same way zoomPersist keeps the zoom.
type wheelPersist struct {
	mu    sync.Mutex
	saved int
	timer *time.Timer
}

// restoreWheelStep applies the saved value (1 when missing or invalid) and remembers it as already saved.
func (a *App) restoreWheelStep() {
	n := loadSavedWheelStep(a.paths.Dir)
	wheelStep.Store(int32(n))
	a.wheelSave.saved = n
}

// trackWheelStep schedules a save when the value differs from the saved one. Call it once per frame.
func (a *App) trackWheelStep() {
	cur := WheelStep()
	p := &a.wheelSave
	p.mu.Lock()
	defer p.mu.Unlock()
	if cur == p.saved {
		if p.timer != nil {
			p.timer.Stop()
			p.timer = nil
		}
		return
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	p.timer = time.AfterFunc(zoomSaveDelay, a.FlushWheelStep)
}

// FlushWheelStep writes the current value if it changed since the last save. It runs off the drawing thread and
// when the app closes, so a change made just before closing is not lost.
func (a *App) FlushWheelStep() {
	p := &a.wheelSave
	p.mu.Lock()
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	cur := WheelStep()
	if cur == p.saved {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	if err := saveWheelStep(a.paths.Dir, cur); err != nil {
		return // a failed write is ignored like the zoom one; the next change tries again
	}
	p.mu.Lock()
	p.saved = cur
	p.mu.Unlock()
}

// closeWheelMenu closes the popup and gives the keyboard back to the terminal of the active tab.
func (a *App) closeWheelMenu() {
	if !a.wheelMenu.open {
		return
	}
	a.wheelMenu.open = false
	if a.activeTab >= 0 && a.activeTab < len(a.tabs) {
		a.tabs[a.activeTab].termView.RequestFocus()
	}
}

// layoutWheelStepButton draws the "↕ N" button that opens the popup.
func (a *App) layoutWheelStepButton(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Right: unit.Dp(8), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := colBgInput
		if a.wheelMenu.open {
			bg = colBgHover
		}
		return drawFlatButton(gtx, a.fonts, &a.wheelMenu.levelBtn, i18n.T("wheel.level", WheelStep()), unit.Sp(11), bg, colBgHover, colTextMuted, colBorder, unit.Dp(8), unit.Dp(3))
	})
}

// wheelMenuState handles the button, the popup clicks and the Esc key. Call it once per frame before drawing.
func (a *App) wheelMenuState(gtx layout.Context) {
	m := &a.wheelMenu
	if m.levelBtn.Clicked(gtx) {
		if m.open {
			a.closeWheelMenu()
		} else {
			m.open = true
			a.zoomMenu.open = false // one popup at a time, so the backdrops never stack
			m.needFocus = true
		}
	}
	if !m.open {
		return
	}
	for { // makes the tag focusable; the focus events themselves are not needed
		if _, ok := gtx.Event(key.FocusFilter{Target: &m.focusTag}); !ok {
			break
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &m.focusTag, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			a.closeWheelMenu()
			return
		}
	}
	if m.minusBtn.Clicked(gtx) {
		SetWheelStep(WheelStep() - 1)
	}
	if m.plusBtn.Clicked(gtx) {
		SetWheelStep(WheelStep() + 1)
	}
}

// layoutWheelMenu draws the popup under the top bar, over everything but the modals.
func (a *App) layoutWheelMenu(gtx layout.Context, barH int) {
	m := &a.wheelMenu
	m.rect = image.Rectangle{}
	if !m.open {
		return
	}
	size := gtx.Constraints.Max
	if m.backdrop.Clicked(gtx) {
		a.closeWheelMenu()
		return
	}
	event.Op(gtx.Ops, &m.focusTag) // makes the tag focusable, so the Esc filter gets the key
	if m.needFocus {
		m.needFocus = false
		gtx.Execute(key.FocusCmd{Tag: &m.focusTag})
	}
	m.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})

	w := gtx.Dp(unit.Dp(176))
	pad := gtx.Dp(unit.Dp(8))
	btn := gtx.Dp(unit.Dp(30))
	titleH := gtx.Dp(unit.Dp(18))
	h := pad*3 + titleH + btn
	x := size.X - w - gtx.Dp(unit.Dp(8))
	if x < 0 {
		x = 0
	}
	y := barH + gtx.Dp(unit.Dp(2))
	m.rect = image.Rect(x, y, x+w, y+h)

	card := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	drawBox(gtx, image.Rect(0, 0, w, h), colBgModal, colBorder)

	// Title: says what the control is for.
	tt := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	tg := gtx
	tg.Constraints = layout.Exact(image.Pt(w-2*pad, titleH))
	layout.Center.Layout(tg, func(gtx layout.Context) layout.Dimensions {
		return inkCenteredLabel(gtx, unit.Sp(11), func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), colTextMuted, i18n.T("wheel.menu.title"), 1)
		})
	})
	tt.Pop()

	// Row: minus, value, plus.
	row := pad*2 + titleH
	a.zoomGlyphButton(gtx, &m.minusBtn, image.Rect(pad, row, pad+btn, row+btn), false)
	a.zoomGlyphButton(gtx, &m.plusBtn, image.Rect(w-pad-btn, row, w-pad, row+btn), true)
	mid := op.Offset(image.Pt(pad+btn, row)).Push(gtx.Ops)
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(w-2*(pad+btn), btn))
	layout.Center.Layout(lg, func(gtx layout.Context) layout.Dimensions {
		return inkCenteredLabel(gtx, unit.Sp(12), func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colTextPrimary, strconv.Itoa(WheelStep()), 1)
		})
	})
	mid.Pop()
	card.Pop()
}
