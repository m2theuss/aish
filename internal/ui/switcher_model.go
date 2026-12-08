package ui

import (
	"image/color"

	"gioui.org/unit"
)

// Sizes of the agent session selector, in dp.
const (
	switcherRowDp    = 30  // height of one session in the list
	switcherMaxRows  = 8   // the list shows at most this many sessions before it scrolls
	switcherWidthDp  = 320 // width of the list in wide windows
	switcherMinDp    = 200 // narrowest list
	switcherMarginDp = 12  // space kept between the list and the window edge
)

// sessionPalette holds the session colors. Green and yellow are left out on purpose: they mean active and suspended.
var sessionPalette = [...]color.NRGBA{
	{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF}, // blue
	{R: 0xA7, G: 0x8B, B: 0xFA, A: 0xFF}, // violet
	{R: 0xF4, G: 0x72, B: 0xB6, A: 0xFF}, // pink
	{R: 0x22, G: 0xD3, B: 0xEE, A: 0xFF}, // cyan
	{R: 0x81, G: 0x8C, B: 0xF8, A: 0xFF}, // indigo
	{R: 0xFB, G: 0x71, B: 0x85, A: 0xFF}, // rose
	{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF}, // slate
	{R: 0xE8, G: 0x79, B: 0xF9, A: 0xFF}, // fuchsia
}

// sessionColor returns the color of the session with the given id. It never changes during the life of the session.
func sessionColor(id int) color.NRGBA {
	n := len(sessionPalette)
	return sessionPalette[((id%n)+n)%n]
}

// stateColor is green for an active session and yellow for a suspended one.
func stateColor(suspended bool) color.NRGBA {
	if suspended {
		return colWriteMode
	}
	return colReadOnly
}

// switcherListWidth returns the list width in pixels: the standard width, reduced to fit the window, never
// below the minimum.
func switcherListWidth(m unit.Metric, windowW int) int {
	w := m.Dp(unit.Dp(switcherWidthDp))
	if limit := windowW - 2*m.Dp(unit.Dp(switcherMarginDp)); w > limit {
		w = limit
	}
	if lo := m.Dp(unit.Dp(switcherMinDp)); w < lo {
		w = lo
	}
	return w
}

// switcherListHeight returns the list height in pixels for n sessions: n rows up to the maximum, and no more than
// the space available below the bar. With room for at least one row the list never shows half a row.
func switcherListHeight(m unit.Metric, n, availH int) int {
	row := m.Dp(unit.Dp(switcherRowDp))
	if n > switcherMaxRows {
		n = switcherMaxRows
	}
	h := n * row
	if h > availH {
		h = availH / row * row
		if h < row && availH >= row {
			h = row
		}
	}
	if h < 0 {
		h = 0
	}
	return h
}

// switcherScrolls reports whether n sessions do not fit in a list of height h and so the list scrolls.
func switcherScrolls(m unit.Metric, n, h int) bool {
	return n*m.Dp(unit.Dp(switcherRowDp)) > h
}

// switcherScrollTarget is the index to bring into view when the list opens or a session is added: the newest session
// when the count grew, otherwise the foreground one, otherwise the first.
func switcherScrollTarget(infos []AgentInfo, prevCount int) int {
	if len(infos) > prevCount && len(infos) > 0 {
		return len(infos) - 1
	}
	for i, in := range infos {
		if in.Foreground {
			return i
		}
	}
	return 0
}
