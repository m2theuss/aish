package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"
)

type shaped struct {
	id  []text.GlyphID
	adv []fixed.Int26_6
}

// gidMask extracts the glyph index (0 is .notdef) from a Gio GlyphID: glyph id in the low 32 bits.
const gidMask = 1<<32 - 1

func shape(sh *text.Shaper, f font.Font, s string) shaped {
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(14), MaxLines: 1, MaxWidth: 1 << 20, LineHeightScale: 1}, s)
	var out shaped
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		out.id = append(out.id, g.ID)
		out.adv = append(out.adv, g.Advance)
	}
	return out
}

func TestSymbolAndBoxDrawingGlyphsHaveFallback(t *testing.T) {
	fonts := LoadEmbeddedFonts()
	for _, f := range []font.Font{fonts.Mono, fonts.UI} {
		for _, r := range "❯▶✓✗•→←↑↓●○■□─│┌┐└┘├┤┬┴┼═║╔╗╚╝█▀▄░▒▓⠋⠙⠹" {
			g := shape(fonts.Shaper, f, string(r))
			if len(g.id) == 0 {
				t.Errorf("no glyph for %q (%s)", r, f.Typeface)
				continue
			}
			for _, id := range g.id {
				if id&gidMask == 0 {
					t.Errorf("missing glyph (.notdef) for %q (%s)", r, f.Typeface)
				}
			}
		}
	}
}

func TestSubstitutedGlyphsAreDrawable(t *testing.T) {
	fonts := LoadEmbeddedFonts()
	for in := range glyphSubstitutes {
		out := renderContent(string(in))
		if out == string(in) {
			t.Errorf("%q not substituted", in)
		}
		for _, id := range shape(fonts.Shaper, fonts.Mono, out).id {
			if id&gidMask == 0 {
				t.Errorf("substitute for %q is not drawable", in)
			}
		}
	}
}

func TestPlainTextRenderingUnchangedByFallback(t *testing.T) {
	withFallback := LoadEmbeddedFonts()
	plain := text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	for _, s := range []string{"The quick brown fox 0123456789 {}[]()<>@#$%&*+=/\\|~^`'\";:,.?!_-", "ls -la /var/log"} {
		for _, f := range []font.Font{withFallback.Mono, withFallback.UI} {
			a := shape(withFallback.Shaper, f, s)
			b := shape(plain, f, s)
			if len(a.id) != len(b.id) {
				t.Fatalf("glyph count differs for %q", s)
			}
			for i := range a.id {
				if a.id[i] != b.id[i] || a.adv[i] != b.adv[i] {
					t.Fatalf("plain text changed at %d for %q (%s)", i, s, f.Typeface)
				}
			}
		}
	}
}

func TestTabContentCentering(t *testing.T) {
	if centerOffset(34, 14) != 10 || centerOffset(10, 14) != 0 || centerOffset(35, 15) != 10 {
		t.Fatal("centerOffset mismatch")
	}
	// Equal space above and below for even remainders.
	for h := 10; h < 40; h += 2 {
		for c := 4; c < h; c += 2 {
			top := centerOffset(h, c)
			if top != h-c-top {
				t.Fatalf("not centered: container %d content %d", h, c)
			}
		}
	}
}

func TestTabTitleElementsShareTheSameVerticalCenter(t *testing.T) {
	type palette struct {
		name   string
		fg, sq color.NRGBA
	}
	palettes := []palette{
		{"dark", color.NRGBA{R: 0xE5, G: 0xE7, B: 0xEB, A: 0xFF}, color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF}},
		{"light", color.NRGBA{R: 0x11, G: 0x18, B: 0x27, A: 0xFF}, color.NRGBA{R: 0x05, G: 0x96, B: 0x69, A: 0xFF}},
	}
	fonts := LoadEmbeddedFonts()
	for _, pal := range palettes {
		for _, px := range []float32{1, 1.25, 1.5, 2} {
			for _, title := range []string{"05 · @claude", "Servidor Web Produção", "05 ·"} {
				var ops op.Ops
				gtx := layout.Context{
					Ops:         &ops,
					Metric:      unit.Metric{PxPerDp: px, PxPerSp: px},
					Constraints: layout.Constraints{Max: image.Pt(800, 200)},
				}
				dims := inkCenteredLabel(gtx, unit.Sp(12), func(gtx layout.Context) layout.Dimensions {
					return drawLabel(gtx, fonts, fonts.UI, unit.Sp(12), pal.fg, title, 1)
				})
				sq := gtx.Dp(unit.Dp(9))
				rowH, ys := tabRowGeometry(sq, dims.Size.Y)
				squareCenter := float64(ys[0]) + float64(sq)/2
				textInk := float64(ys[1]) + inkCenterY(dims.Size.Y, dims.Baseline, float64(gtx.Sp(unit.Sp(12))))
				if d := squareCenter - textInk; d > 1 || d < -1 {
					t.Errorf("%s px=%v %q: square center %.1f vs text ink center %.1f", pal.name, px, title, squareCenter, textInk)
				}
				// Whole tab: the row is centered in the area under the indicator.
				barH, indicator := gtx.Dp(unit.Dp(36)), gtx.Dp(unit.Dp(2))
				area := barH - 1 - indicator
				top := indicator + centerOffset(area, rowH)
				above := float64(top)
				below := float64(barH-1) - float64(top+rowH)
				if d := above - float64(indicator) - below; d > 1 || d < -1 {
					t.Errorf("%s px=%v: row not centered in tab (above %.1f, below %.1f)", pal.name, px, above-float64(indicator), below)
				}
			}
		}
	}
}

func TestZoomScalesWholeInterfaceMetric(t *testing.T) {
	defer ResetZoom()
	ResetZoom()
	base := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	if m := zoomMetric(base); m != base {
		t.Fatalf("100%% must not change the metric: %+v", m)
	}
	AdjustZoom(zoomStep * 5) // 150%
	m := zoomMetric(base)
	if m.PxPerDp != 1.5 || m.PxPerSp != 1.5 {
		t.Fatalf("zoom must scale both dp and sp: %+v", m)
	}
	if terminalFontSize() != unit.Sp(baseFontSp) {
		t.Fatal("terminal font must not be scaled twice")
	}
}
