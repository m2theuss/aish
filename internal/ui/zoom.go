package ui

import (
	"sync/atomic"

	"gioui.org/unit"

	"github.com/matheusmota/aish/internal/settings"
)

const (
	zoomMin     = 60  // percent
	zoomMax     = 250 // percent
	zoomDefault = 100
	zoomStep    = 10
	baseFontSp  = 13
)

var termZoom atomic.Int32

func init() { termZoom.Store(zoomDefault) }

// ZoomPercent returns the current terminal zoom level in percent.
func ZoomPercent() int { return int(termZoom.Load()) }

// AdjustZoom changes the zoom by delta percent, clamped to [zoomMin, zoomMax].
func AdjustZoom(delta int) int {
	for {
		old := termZoom.Load()
		n := int(old) + delta
		if n < zoomMin {
			n = zoomMin
		}
		if n > zoomMax {
			n = zoomMax
		}
		if termZoom.CompareAndSwap(old, int32(n)) {
			return n
		}
	}
}

// ResetZoom restores the default zoom level.
func ResetZoom() { termZoom.Store(zoomDefault) }

// settingsZoomKey is the zoom field of the preferences file.
const settingsZoomKey = "zoom"

// loadSavedZoom returns the zoom stored in the preferences file in dir. A missing file or field, a corrupt file and
// any value that is not an integer between zoomMin and zoomMax give the default (100%).
func loadSavedZoom(dir string) int {
	n, ok := settings.GetInt(dir, settingsZoomKey)
	if !ok || n < zoomMin || n > zoomMax {
		return zoomDefault
	}
	return n
}

// saveZoom writes the zoom to the preferences file, keeping the other preferences.
func saveZoom(dir string, percent int) error { return settings.Set(dir, settingsZoomKey, percent) }

// terminalFontSize returns the terminal font size before zoom. The zoom itself scales the whole interface
// through the layout metric (see zoomMetric), so the terminal, tabs, sidebar and dialogs always agree.
func terminalFontSize() unit.Sp { return unit.Sp(baseFontSp) }

// zoomMetric returns m scaled by the current zoom level.
func zoomMetric(m unit.Metric) unit.Metric {
	f := float32(ZoomPercent()) / 100
	m.PxPerDp *= f
	m.PxPerSp *= f
	return m
}

// zoomKey maps a Ctrl+<key> name to a zoom action; ok is false when the key is not a zoom shortcut.
func zoomKey(name string) (delta int, reset bool, ok bool) {
	switch name {
	case "+", "=":
		return zoomStep, false, true
	case "-", "_":
		return -zoomStep, false, true
	case "0":
		return 0, true, true
	}
	return 0, false, false
}
