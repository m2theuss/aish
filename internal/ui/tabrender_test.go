package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// inkRange returns the first and last row containing pixels accepted by match.
func inkRange(img *image.RGBA, match func(c color.RGBA) bool) (lo, hi int, ok bool) {
	lo, hi = 1<<30, -1
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if match(img.RGBAAt(x, y)) {
				if y < lo {
					lo = y
				}
				if y > hi {
					hi = y
				}
			}
		}
	}
	return lo, hi, hi >= 0
}

// TestRenderedTabContentIsCenteredOnOneAxis renders the real tab drawing code on a headless GPU and
// measures pixels: color square, title text and the whole tab must share the same vertical center.
func TestRenderedTabContentIsCenteredOnOneAxis(t *testing.T) {
	const W, barH = 360, 36
	w, err := headless.NewWindow(W, barH)
	if err != nil {
		t.Skipf("headless GPU not available: %v", err)
	}
	defer w.Release()
	a := &App{fonts: LoadEmbeddedFonts()}

	type theme struct {
		name         string
		bg, text, sq color.NRGBA
	}
	// Pure colors that cannot be confused with each other or with the tab backgrounds.
	themes := []theme{
		{"dark", color.NRGBA{A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{R: 255, A: 255}},
		{"light", color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBA{G: 140, A: 255}, color.NRGBA{R: 200, A: 255}},
	}
	saved := [5]color.NRGBA{colBgTabIdle, colBgTabActive, colBorder, colTextMuted, colTextPrimary}
	defer func() {
		colBgTabIdle, colBgTabActive, colBorder, colTextMuted, colTextPrimary = saved[0], saved[1], saved[2], saved[3], saved[4]
	}()

	for _, th := range themes {
		for _, active := range []bool{false, true} {
			for _, title := range []string{"05 · @claude", "Servidor Web Produção"} {
				colBgTabIdle, colBgTabActive, colBorder = th.bg, th.bg, th.bg
				colTextMuted, colTextPrimary = th.text, th.text

				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(W, barH)}}
				fillRect(gtx.Ops, image.Rect(0, 0, W, barH), th.bg)
				tu := &tabUI{}
				a.layoutTabItem(gtx, tu, barH, active, th.sq, title)
				if err := w.Frame(&ops); err != nil {
					t.Fatal(err)
				}
				img := image.NewRGBA(image.Rect(0, 0, W, barH))
				if err := w.Screenshot(img); err != nil {
					t.Fatal(err)
				}

				isSq := func(c color.RGBA) bool {
					return int(c.R) > 150 && int(c.G) < 90 && int(c.B) < 90 && th.sq.R > 150
				}
				// The active indicator also uses the square color; skip its rows.
				indicator := tabIndicatorH(gtx)
				if !active {
					indicator = 0
				}
				sqImg := img.SubImage(image.Rect(0, indicator, W, barH)).(*image.RGBA)
				sLo, sHi, ok := inkRange(sqImg, isSq)
				if !ok {
					t.Fatalf("%s: color square not found", th.name)
				}
				isText := func(c color.RGBA) bool {
					if th.name == "dark" {
						return c.G > 120 && c.R < 80
					}
					return c.G > 60 && c.G < 200 && c.R < 80 && c.B < 80
				}
				tLo, tHi, ok := inkRange(img.SubImage(image.Rect(0, indicator, W, barH-1)).(*image.RGBA), isText)
				if !ok {
					t.Fatalf("%s %q: text not found", th.name, title)
				}
				sqC := float64(sLo+sHi) / 2
				txC := float64(tLo+tHi) / 2
				tabC := float64(barH-1-1) / 2
				t.Logf("%s active=%v %q: square %.1f text %.1f tab %.1f", th.name, active, title, sqC, txC, tabC)
				if d := sqC - txC; d > 1.5 || d < -1.5 {
					t.Errorf("%s active=%v %q: square center %.1f vs text center %.1f", th.name, active, title, sqC, txC)
				}
				if d := txC - tabC; d > 1.5 || d < -1.5 {
					t.Errorf("%s active=%v %q: text center %.1f vs tab center %.1f", th.name, active, title, txC, tabC)
				}
			}
		}
	}
}
