package ui

import (
	"image"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/matheusmota/aish/internal/i18n"
)

const zoomSaveDelay = 400 * time.Millisecond

// zoomMenuUI is the small menu opened by the zoom level in the top bar.
type zoomMenuUI struct {
	open     bool
	levelBtn widget.Clickable
	minusBtn widget.Clickable
	plusBtn  widget.Clickable
	resetBtn widget.Clickable
	backdrop widget.Clickable
	rect     image.Rectangle // last laid out card, for tests
}

// zoomPersist keeps the zoom in the preferences file. The zoom changes through several paths (menu, shortcuts,
// wheel), so the app watches the value once per frame and saves it after the changes stop.
type zoomPersist struct {
	mu    sync.Mutex
	saved int
	timer *time.Timer
}

// restoreZoom applies the saved zoom (100% when missing or invalid) and remembers it as already saved.
func (a *App) restoreZoom() {
	z := loadSavedZoom(a.paths.Dir)
	termZoom.Store(int32(z))
	a.zoomSave.saved = z
}

// trackZoom schedules a save when the zoom differs from the saved one. Call it once per frame.
func (a *App) trackZoom() {
	cur := ZoomPercent()
	p := &a.zoomSave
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
	p.timer = time.AfterFunc(zoomSaveDelay, a.FlushZoom)
}

// FlushZoom writes the current zoom if it changed since the last save. It runs off the drawing thread and when the
// app closes, so a change made just before closing is not lost.
func (a *App) FlushZoom() {
	p := &a.zoomSave
	p.mu.Lock()
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	cur := ZoomPercent()
	if cur == p.saved {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	if err := saveZoom(a.paths.Dir, cur); err != nil {
		return // a failed write is ignored like the language one; the next change tries again
	}
	p.mu.Lock()
	p.saved = cur
	p.mu.Unlock()
}

// layoutZoomLevelButton draws the percentage that opens the menu.
func (a *App) layoutZoomLevelButton(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Right: unit.Dp(8), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := colBgInput
		if a.zoomMenu.open {
			bg = colBgHover
		}
		return drawFlatButton(gtx, a.fonts, &a.zoomMenu.levelBtn, i18n.T("zoom.level", ZoomPercent()), unit.Sp(11), bg, colBgHover, colTextMuted, colBorder, unit.Dp(8), unit.Dp(3))
	})
}

// zoomMenuState handles the clicks of the menu and the level button. Call it once per frame before drawing.
func (a *App) zoomMenuState(gtx layout.Context) {
	m := &a.zoomMenu
	if m.levelBtn.Clicked(gtx) {
		m.open = !m.open
		if m.open {
			a.closeWheelMenu() // one popup at a time, so the backdrops never stack
		}
	}
	if !m.open {
		return
	}
	if m.minusBtn.Clicked(gtx) {
		AdjustZoom(-zoomStep)
	}
	if m.plusBtn.Clicked(gtx) {
		AdjustZoom(zoomStep)
	}
	if m.resetBtn.Clicked(gtx) {
		ResetZoom()
	}
}

// layoutZoomMenu draws the floating menu under the top bar, over everything but the modals.
func (a *App) layoutZoomMenu(gtx layout.Context, barH int) {
	m := &a.zoomMenu
	m.rect = image.Rectangle{}
	if !m.open {
		return
	}
	size := gtx.Constraints.Max
	if m.backdrop.Clicked(gtx) {
		m.open = false
		return
	}
	m.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})

	w := gtx.Dp(unit.Dp(176))
	pad := gtx.Dp(unit.Dp(8))
	btn := gtx.Dp(unit.Dp(30))
	resetH := gtx.Dp(unit.Dp(28))
	h := pad*3 + btn + resetH
	x := size.X - w - gtx.Dp(unit.Dp(8))
	if x < 0 {
		x = 0
	}
	y := barH + gtx.Dp(unit.Dp(2))
	m.rect = image.Rect(x, y, x+w, y+h)

	card := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	drawBox(gtx, image.Rect(0, 0, w, h), colBgModal, colBorder)

	// Row: minus, level, plus.
	a.zoomGlyphButton(gtx, &m.minusBtn, image.Rect(pad, pad, pad+btn, pad+btn), false)
	a.zoomGlyphButton(gtx, &m.plusBtn, image.Rect(w-pad-btn, pad, w-pad, pad+btn), true)
	mid := op.Offset(image.Pt(pad+btn, pad)).Push(gtx.Ops)
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(w-2*(pad+btn), btn))
	layout.Center.Layout(lg, func(gtx layout.Context) layout.Dimensions {
		return inkCenteredLabel(gtx, unit.Sp(12), func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(12), colTextPrimary, i18n.T("zoom.level", ZoomPercent()), 1)
		})
	})
	mid.Pop()

	// Reset to 100%.
	rst := op.Offset(image.Pt(pad, pad*2+btn)).Push(gtx.Ops)
	rg := gtx
	rg.Constraints = layout.Exact(image.Pt(w-2*pad, resetH))
	clickable(rg, &m.resetBtn, func(gtx layout.Context) layout.Dimensions {
		bg := colBgInput
		if m.resetBtn.Hovered() {
			bg = colBgHover
		}
		drawBox(gtx, image.Rectangle{Max: gtx.Constraints.Max}, bg, colBorder)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return inkCenteredLabel(gtx, unit.Sp(11), func(gtx layout.Context) layout.Dimensions {
				return drawLabel(gtx, a.fonts, a.fonts.UI, unit.Sp(11), colTextPrimary, i18n.T("zoom.menu.reset"), 1)
			})
		})
	})
	rst.Pop()
	card.Pop()
}

// zoomGlyphButton draws a square button holding a minus or plus drawn as shapes (no text, so no dash character).
func (a *App) zoomGlyphButton(gtx layout.Context, btn *widget.Clickable, r image.Rectangle, plus bool) {
	off := op.Offset(r.Min).Push(gtx.Ops)
	bg := gtx
	bg.Constraints = layout.Exact(r.Size())
	clickable(bg, btn, func(gtx layout.Context) layout.Dimensions {
		fill := colBgInput
		if btn.Hovered() {
			fill = colBgHover
		}
		sz := gtx.Constraints.Max
		drawBox(gtx, image.Rectangle{Max: sz}, fill, colBorder)
		long, thick := sz.X/2, gtx.Dp(unit.Dp(2))
		cx, cy := sz.X/2, sz.Y/2
		defer clip.Rect(image.Rectangle{Max: sz}).Push(gtx.Ops).Pop()
		fillRect(gtx.Ops, image.Rect(cx-long/2, cy-thick/2, cx-long/2+long, cy-thick/2+thick), colTextPrimary)
		if plus {
			fillRect(gtx.Ops, image.Rect(cx-thick/2, cy-long/2, cx-thick/2+thick, cy-long/2+long), colTextPrimary)
		}
		return layout.Dimensions{Size: sz}
	})
	off.Pop()
}
