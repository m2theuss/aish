//go:build !windows

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestMinimumSizesAreDefined(t *testing.T) {
	if minWindowWDp < 480 || minWindowHDp < 300 {
		t.Fatalf("window minimum too small: %dx%d", minWindowWDp, minWindowHDp)
	}
	if sidebarMinDp < 160 || sidebarMinDp > sidebarMaxDp {
		t.Fatalf("bad sidebar range %d..%d", sidebarMinDp, sidebarMaxDp)
	}
	if termMinCols < 40 {
		t.Fatalf("terminal minimum columns %d", termMinCols)
	}
}

func TestSidebarWidthStaysInRangeAndTerminalKeepsItsMinimum(t *testing.T) {
	for _, zoom := range []float32{0.6, 1, 1.5, 2.5} {
		m := unit.Metric{PxPerDp: zoom, PxPerSp: zoom}
		cellW := int(8 * zoom)
		for _, w := range []int{480, 640, 800, 1040, 1280, 1920, 3840} {
			sw := sidebarWidthPx(m, w)
			if lo, hi := m.Dp(unit.Dp(sidebarMinDp)), m.Dp(unit.Dp(sidebarMaxDp)); sw < lo || sw > hi {
				t.Errorf("zoom %v width %d: sidebar %d outside [%d,%d]", zoom, w, sw, lo, hi)
			}
			if sidebarFits(m, w, cellW) && w-sw < terminalMinWidthPx(m, cellW) {
				t.Errorf("zoom %v width %d: sidebar reported as fitting but terminal gets %d < %d", zoom, w, w-sw, terminalMinWidthPx(m, cellW))
			}
		}
	}
	m := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	if !sidebarFits(m, minWindowWDp, 10) {
		t.Error("at the minimum window and 100% zoom the sidebar still fits next to the minimum terminal")
	}
	if sidebarFits(unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, minWindowWDp, 15) {
		t.Error("at the minimum window and 150% zoom the sidebar must collapse")
	}
	if !sidebarFits(m, 1920, 8) {
		t.Error("a large window must keep the sidebar")
	}
}

func TestClampHScroll(t *testing.T) {
	cases := []struct{ off, content, view, want, max int }{
		{-5, 500, 300, 0, 200}, {50, 500, 300, 50, 200}, {999, 500, 300, 200, 200}, {10, 200, 300, 0, 0},
	}
	for _, c := range cases {
		got, mx := clampHScroll(c.off, c.content, c.view)
		if got != c.want || mx != c.max {
			t.Errorf("clampHScroll(%d,%d,%d) = %d,%d want %d,%d", c.off, c.content, c.view, got, mx, c.want, c.max)
		}
	}
}

func TestTerminalKeepsMinimumColumnsAndScrollsHorizontallyWhenNarrow(t *testing.T) {
	_, sess := connectedTab(t)
	narrow := newInputHarness(t, sess, 300, 400)
	narrow.frame()
	narrow.frame()
	sess.mu.Lock()
	cols := sess.cols
	sess.mu.Unlock()
	if cols < termMinCols {
		t.Fatalf("terminal squeezed to %d columns", cols)
	}
	if narrow.tv.maxScrollX <= 0 {
		t.Fatal("a narrow area must offer horizontal scrolling")
	}

	wide := newInputHarness(t, sess, 1600, 400)
	wide.frame()
	wide.frame()
	if wide.tv.maxScrollX != 0 || wide.tv.scrollX != 0 {
		t.Fatalf("a wide area must not scroll horizontally (max %d, at %d)", wide.tv.maxScrollX, wide.tv.scrollX)
	}
}

func TestShiftWheelScrollsHorizontallyAndSelectionFollows(t *testing.T) {
	_, sess := connectedTab(t)
	sess.Engine.Write([]byte("\x1b[2J\x1b[Habcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOP"))
	h := newInputHarness(t, sess, 300, 400)
	h.frame()
	h.frame()
	cell := h.tv.cellW
	h.wheel(10, key.ModShift) // one notch to the right
	if h.tv.scrollX <= 0 {
		t.Fatalf("Shift+wheel must scroll sideways, at %d", h.tv.scrollX)
	}
	cols := h.tv.scrollX / cell
	// Select three cells at the left edge of the visible area: they are the columns that scrolled into view.
	y := float32(gtxPad(h) + 2)
	x0 := float32(8 + 1) // just inside the left padding
	h.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x0, y)})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x0+float32(2*cell), y)})
	h.frame()
	got := sess.Engine.SelectedText()
	want := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOP"[cols : cols+3]
	if got != want {
		t.Fatalf("selection after scrolling %d columns = %q, want %q", cols, got, want)
	}
}

func gtxPad(h *inputHarness) int { return termPadYDp }

func TestAppLayoutAtSmallAndLargeSizes(t *testing.T) {
	defer ResetZoom()
	app, sess := connectedTab(t)
	_ = sess
	sizes := []image.Point{{640, 420}, {800, 500}, {1040, 680}, {1920, 1080}}
	for _, zoomSteps := range []int{0, 5} {
		ResetZoom()
		AdjustZoom(zoomSteps * zoomStep)
		for _, size := range sizes {
			var r input.Router
			frame := func() {
				var ops op.Ops
				m := zoomMetric(unit.Metric{PxPerDp: 1, PxPerSp: 1})
				gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: m, Constraints: layout.Constraints{Max: size}, Now: time.Now()}
				app.Layout(gtx)
				r.Frame(&ops)
			}
			app.sidebarOpen, app.sidebarForced = true, false
			frame()
			frame()
			m := zoomMetric(unit.Metric{PxPerDp: 1, PxPerSp: 1})
			visible := app.sidebarVisible(layout.Context{Metric: m})
			wantVisible := sidebarFits(m, size.X, app.activeCellW())
			if visible != wantVisible {
				t.Errorf("size %v zoom %d%%: sidebar visible=%v want %v", size, ZoomPercent(), visible, wantVisible)
			}
			termW := size.X
			if visible {
				termW -= sidebarWidthPx(m, size.X)
			}
			tv := app.tabs[0].termView
			if termW >= terminalMinWidthPx(m, app.activeCellW()) && tv.maxScrollX != 0 {
				t.Errorf("size %v zoom %d%%: terminal has %dpx, enough, yet scrolls horizontally", size, ZoomPercent(), termW)
			}
			if termW < terminalMinWidthPx(m, app.activeCellW()) && tv.maxScrollX == 0 {
				t.Errorf("size %v zoom %d%%: terminal has only %dpx but does not scroll", size, ZoomPercent(), termW)
			}
		}
	}
}

func TestSidebarButtonReopensCollapsedSidebarAndWidenResets(t *testing.T) {
	app, _ := connectedTab(t)
	app.sidebarOpen = true
	narrow := layout.Context{Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}}
	app.windowW = 640
	if app.sidebarVisible(narrow) {
		t.Fatal("collapsed at the minimum window")
	}
	app.toggleSidebar(narrow)
	if !app.sidebarVisible(narrow) || !app.sidebarOpen {
		t.Fatal("clicking the button must reopen the sidebar on purpose")
	}
	app.toggleSidebar(narrow)
	if app.sidebarOpen || app.sidebarVisible(narrow) {
		t.Fatal("a second click closes it")
	}
	app.sidebarOpen = true
	app.windowW = 1920
	if !app.sidebarVisible(narrow) || app.sidebarForced {
		t.Fatal("a wide window shows the sidebar without a forced flag")
	}
}

// TestRenderedAppKeepsContentVisibleAtSmallAndLargeSizes renders the whole window on a headless GPU and checks
// that the tab color square and the terminal text are still drawn, in small and large windows and zooms.
func TestRenderedAppKeepsContentVisibleAtSmallAndLargeSizes(t *testing.T) {
	defer ResetZoom()
	app, sess := connectedTab(t)
	fillLines(sess.Engine, 30)
	green := func(c [4]uint8) bool { return c[1] > 150 && c[0] < 60 && c[2] > 90 && c[2] < 160 } // server color #10B981
	for _, z := range []int{0, 5, 15} {
		for _, size := range []image.Point{{640, 420}, {1040, 680}, {1920, 1080}} {
			ResetZoom()
			AdjustZoom(z * zoomStep)
			win, err := headless.NewWindow(size.X, size.Y)
			if err != nil {
				t.Skipf("headless GPU not available: %v", err)
			}
			var r input.Router
			app.sidebarOpen, app.sidebarForced = true, false
			for i := 0; i < 3; i++ {
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}, Now: time.Now()}
				app.Layout(gtx)
				r.Frame(&ops)
				if i == 2 {
					_ = win.Frame(&ops)
				}
			}
			img := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
			_ = win.Screenshot(img)
			win.Release()

			barH := int(36 * float32(ZoomPercent()) / 100)
			foundSquare, foundText := false, false
			for y := 0; y < size.Y; y++ {
				for x := 0; x < size.X; x++ {
					c := img.RGBAAt(x, y)
					px := [4]uint8{c.R, c.G, c.B, c.A}
					if y < barH && green(px) {
						foundSquare = true
					}
					if y > barH*2 && c.R > 200 && c.G > 200 && c.B > 200 {
						foundText = true
					}
				}
			}
			if !foundSquare {
				t.Errorf("%v zoom %d%%: tab color square not rendered", size, ZoomPercent())
			}
			if !foundText {
				t.Errorf("%v zoom %d%%: terminal text not rendered", size, ZoomPercent())
			}
		}
	}
}
