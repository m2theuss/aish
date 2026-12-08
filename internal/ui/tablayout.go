package ui

import (
	"image"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// tabIndicatorH is the height of the colored active indicator at the top of a tab.
func tabIndicatorH(gtx layout.Context) int { return gtx.Dp(unit.Dp(2)) }

// tabPadX is the symmetric horizontal padding of a tab so its content is centered between the borders.
func tabPadX(gtx layout.Context) unit.Dp { return unit.Dp(10) }

// centerOffset returns the offset that centers content of height content inside a container of height container.
func centerOffset(container, content int) int {
	if content >= container {
		return 0
	}
	return (container - content) / 2
}

var (
	capRatioOnce sync.Once
	capRatio     float64
)

// capHeightRatio is the cap height of the UI font as a fraction of the em size. Digits, capitals and the
// middle dot are centered near half of it, so it defines the visual (ink) center of tab titles.
func capHeightRatio() float64 {
	capRatioOnce.Do(func() {
		capRatio = 0.7
		f, err := sfnt.Parse(goregular.TTF)
		if err != nil {
			return
		}
		var b sfnt.Buffer
		gi, err := f.GlyphIndex(&b, 'H')
		if err != nil || gi == 0 {
			return
		}
		const ppem = 1000
		bounds, _, err := f.GlyphBounds(&b, gi, fixed.I(ppem), 0)
		if err != nil {
			return
		}
		if h := float64(-bounds.Min.Y) / 64 / ppem; h > 0.4 && h < 1 {
			capRatio = h
		}
	})
	return capRatio
}

// inkCenterY returns the distance from the top of a text box to the visual center of its capitals and
// digits. baseline is Gio's Dimensions.Baseline: the distance from the box bottom up to the text baseline.
func inkCenterY(boxH, baseline int, ppemPx float64) float64 {
	return float64(boxH-baseline) - capHeightRatio()*ppemPx/2
}

// textInkPadding returns the top and bottom padding that make the ink center of a text box coincide with
// the center of the padded box, so a flex row with Middle alignment lines up ink centers.
func textInkPadding(boxH, baseline int, ppemPx float64) (top, bottom int) {
	c := inkCenterY(boxH, baseline, ppemPx)
	diff := float64(boxH) - 2*c // > 0: ink above box center, pad on top
	switch {
	case diff > 0.5:
		return int(diff + 0.5), 0
	case diff < -0.5:
		return 0, int(-diff + 0.5)
	}
	return 0, 0
}

// inkCenteredLabel lays out a text widget so that the visual center of its text is the vertical center
// of the returned box.
func inkCenteredLabel(gtx layout.Context, sizeSp unit.Sp, w layout.Widget) layout.Dimensions {
	// Parents (an exact-height bar, a Flex cross axis) may force a minimum height; measure the natural
	// text box instead so Baseline refers to the real text bottom.
	gtx.Constraints.Min.Y = 0
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	top, bottom := textInkPadding(dims.Size.Y, dims.Baseline, float64(gtx.Sp(sizeSp)))
	off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(dims.Size.X, dims.Size.Y+top+bottom), Baseline: dims.Baseline + bottom}
}

// tabRowGeometry returns, for a row of items with the given heights aligned on their vertical centers,
// the row height and the y position of each item. The test uses it with measured text boxes.
func tabRowGeometry(heights ...int) (rowH int, ys []int) {
	for _, h := range heights {
		if h > rowH {
			rowH = h
		}
	}
	for _, h := range heights {
		ys = append(ys, (rowH-h)/2)
	}
	return rowH, ys
}
