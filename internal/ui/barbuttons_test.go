package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

var testDpr float32 = 1

// barButtonSizes lays out the three session bar buttons the way the bar does (zero minimum height, free width) and
// returns their sizes: switcher, read mode, edit mode.
func barButtonSizes(t *testing.T, app *App, tu *tabUI, infos []AgentInfo) (sw, read, edit image.Point) {
	t.Helper()
	measure := func(w func(layout.Context) layout.Dimensions) image.Point {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Metric:      zoomMetric(unit.Metric{PxPerDp: testDpr, PxPerSp: testDpr}),
			Constraints: layout.Constraints{Max: image.Pt(1000, 30)},
			Now:         time.Now(),
		}
		return w(gtx).Size
	}
	sw = measure(func(gtx layout.Context) layout.Dimensions { return app.layoutSwitcherButton(gtx, tu, infos) })
	read = measure(func(gtx layout.Context) layout.Dimensions { return app.layoutModeButton(gtx, tu, false) })
	edit = measure(func(gtx layout.Context) layout.Dimensions { return app.layoutModeButton(gtx, tu, true) })
	return
}

func TestSessionBarButtonsShareTheSameHeight(t *testing.T) {
	defer ResetZoom()
	app, sess := connectedTab(t)
	_ = sess
	tu := app.tabs[0]
	mk := func(n int) []AgentInfo {
		var in []AgentInfo
		for i := 0; i < n; i++ {
			in = append(in, AgentInfo{ID: i + 1, Name: "agy", DisplayName: "agy", Foreground: i == 0, Color: colAtGreen})
		}
		return in
	}
	for _, dpr := range []float32{1, 1.25, 1.5, 1.75, 2, 2.25} {
		testDpr = dpr
		for _, steps := range []int{0, 5, -3} {
			ResetZoom()
			AdjustZoom(steps * zoomStep)
			for _, n := range []int{1, 3, 12} {
				sw, read, edit := barButtonSizes(t, app, tu, mk(n))
				t.Logf("zoom %d%% sessions %d: switcher %v, read %v, edit %v", ZoomPercent(), n, sw, read, edit)
				if sw.Y != read.Y || sw.Y != edit.Y {
					t.Errorf("zoom %d%% sessions %d: heights differ: switcher %d, read %d, edit %d", ZoomPercent(), n, sw.Y, read.Y, edit.Y)
				}
			}
		}
	}
	testDpr = 1
}
