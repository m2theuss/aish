package ui

import "gioui.org/unit"

// Minimum sizes. Below them the interface keeps its content intact: the sidebar collapses first and the
// terminal then scrolls horizontally instead of being squeezed.
const (
	minWindowWDp     = 640 // smallest window width
	minWindowHDp     = 420 // smallest window height
	sidebarMaxDp     = 252 // sidebar width in wide windows
	sidebarMinDp     = 200 // sidebar width in narrow windows
	termMinCols      = 40  // terminal never has fewer columns than this
	termMinRows      = 4
	termPadXDp       = 8
	termPadYDp       = 6
	hScrollBarDp     = 4
	sidebarWindowPct = 26 // sidebar takes this percent of the window, within [min, max]
)

// sidebarWidthPx returns the sidebar width for a window of the given width, all in pixels, within the
// minimum and maximum widths.
func sidebarWidthPx(m unit.Metric, windowW int) int {
	lo, hi := m.Dp(unit.Dp(sidebarMinDp)), m.Dp(unit.Dp(sidebarMaxDp))
	w := windowW * sidebarWindowPct / 100
	if w < lo {
		w = lo
	}
	if w > hi {
		w = hi
	}
	return w
}

// terminalMinWidthPx is the narrowest terminal area (grid and padding) that is never squeezed.
func terminalMinWidthPx(m unit.Metric, cellW int) int {
	if cellW <= 0 {
		cellW = m.Sp(unit.Sp(baseFontSp)) * 6 / 10 // estimate before the first real measurement
		if cellW < 6 {
			cellW = 6
		}
	}
	return termMinCols*cellW + 2*m.Dp(unit.Dp(termPadXDp))
}

// sidebarFits reports whether the sidebar and the minimum terminal fit side by side in the window.
func sidebarFits(m unit.Metric, windowW, cellW int) bool {
	return windowW-sidebarWidthPx(m, windowW) >= terminalMinWidthPx(m, cellW)
}

// clampHScroll limits a horizontal scroll offset to [0, contentW-viewW].
func clampHScroll(offset, contentW, viewW int) (clamped, maxOffset int) {
	maxOffset = contentW - viewW
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset < 0 {
		offset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	return offset, maxOffset
}
