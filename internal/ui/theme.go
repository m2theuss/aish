package ui

import (
	"encoding/hex"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

var (
	colBgTerminal   = color.NRGBA{R: 0x0D, G: 0x11, B: 0x17, A: 0xFF}
	colBgTabBar     = color.NRGBA{R: 0x16, G: 0x1B, B: 0x22, A: 0xFF}
	colBgTabActive  = color.NRGBA{R: 0x1B, G: 0x22, B: 0x2C, A: 0xFF}
	colBgTabIdle    = color.NRGBA{R: 0x11, G: 0x16, B: 0x1D, A: 0xFF}
	colBgSidebar    = color.NRGBA{R: 0x13, G: 0x18, B: 0x20, A: 0xFF}
	colBgMicroBar   = color.NRGBA{R: 0x16, G: 0x1B, B: 0x22, A: 0xFF}
	colBgInput      = color.NRGBA{R: 0x0B, G: 0x0F, B: 0x15, A: 0xFF}
	colBgHover      = color.NRGBA{R: 0x1C, G: 0x24, B: 0x32, A: 0xFF}
	colBgModal      = color.NRGBA{R: 0x15, G: 0x1B, B: 0x26, A: 0xFF}
	colBgBackdrop   = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xB8}
	colBgBannerWarn = color.NRGBA{R: 0x24, G: 0x1B, B: 0x0E, A: 0xFF}
	colBgBannerErr  = color.NRGBA{R: 0x28, G: 0x12, B: 0x15, A: 0xFF}
	colBgCompose    = color.NRGBA{R: 0x0E, G: 0x1E, B: 0x15, A: 0xFF}
	colBgSelection  = color.NRGBA{R: 0x26, G: 0x4F, B: 0x78, A: 0xFF}

	colBorder      = color.NRGBA{R: 0x22, G: 0x2B, B: 0x3A, A: 0xFF}
	colBorderFocus = color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF}
	colTextPrimary = color.NRGBA{R: 0xE6, G: 0xED, B: 0xF3, A: 0xFF}
	colTextMuted   = color.NRGBA{R: 0x8B, G: 0x94, B: 0x9E, A: 0xFF}
	colTextDim     = color.NRGBA{R: 0x58, G: 0x62, B: 0x70, A: 0xFF}

	colAccentBlue  = color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF}
	colAtGreen     = color.NRGBA{R: 0x3F, G: 0xB9, B: 0x50, A: 0xFF}
	colReadOnly    = color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF}
	colReadOnlyBg  = color.NRGBA{R: 0x0D, G: 0x28, B: 0x21, A: 0xFF}
	colWriteMode   = color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0xFF}
	colWriteModeBg = color.NRGBA{R: 0x2B, G: 0x1E, B: 0x0B, A: 0xFF}
	colDanger      = color.NRGBA{R: 0xEF, G: 0x44, B: 0x44, A: 0xFF}
	colDangerBg    = color.NRGBA{R: 0x32, G: 0x14, B: 0x17, A: 0xFF}
	colCursor      = color.NRGBA{R: 0x58, G: 0xA6, B: 0xFF, A: 0xFF}
)

// ServerColorPalette offers quick server color swatches in the Add/Edit modal.
var ServerColorPalette = []string{
	"#3B82F6",
	"#10B981",
	"#EF4444",
	"#F59E0B",
	"#8B5CF6",
	"#06B6D4",
	"#EC4899",
	"#64748B",
}

// Fonts bundles the embedded Go Regular (UI) and Go Mono (terminal) fonts and shaper.
type Fonts struct {
	Shaper *text.Shaper
	UI     font.Font
	Mono   font.Font
}

// LoadEmbeddedFonts initializes a text.Shaper using only embedded gioui.org/font/gofont faces.
func LoadEmbeddedFonts() Fonts {
	faces := gofont.Collection()
	uiTypeface := font.Typeface("Go")
	monoTypeface := font.Typeface("Go Mono")

	for _, f := range faces {
		name := string(f.Font.Typeface)
		if strings.Contains(strings.ToLower(name), "mono") {
			monoTypeface = f.Font.Typeface
			break
		}
	}
	for _, f := range faces {
		name := string(f.Font.Typeface)
		if !strings.Contains(strings.ToLower(name), "mono") && !strings.Contains(strings.ToLower(name), "smallcaps") {
			uiTypeface = f.Font.Typeface
			break
		}
	}

	shaper := text.NewShaper(
		text.NoSystemFonts(),
		text.WithCollection(faces),
	)
	return Fonts{
		Shaper: shaper,
		UI:     font.Font{Typeface: uiTypeface},
		Mono:   font.Font{Typeface: monoTypeface},
	}
}

func parseHexColor(s string) color.NRGBA {
	trimmed := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(trimmed) != 6 {
		return colAccentBlue
	}
	raw, err := hex.DecodeString(trimmed)
	if err != nil || len(raw) != 3 {
		return colAccentBlue
	}
	return color.NRGBA{R: raw[0], G: raw[1], B: raw[2], A: 0xFF}
}

func fillRect(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	defer clip.Rect(r).Push(ops).Pop()
	paint.ColorOp{Color: c}.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func strokeRect(ops *op.Ops, r image.Rectangle, c color.NRGBA, thickness int) {
	if r.Empty() || thickness <= 0 {
		return
	}
	fillRect(ops, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+thickness), c)
	fillRect(ops, image.Rect(r.Min.X, r.Max.Y-thickness, r.Max.X, r.Max.Y), c)
	fillRect(ops, image.Rect(r.Min.X, r.Min.Y, r.Min.X+thickness, r.Max.Y), c)
	fillRect(ops, image.Rect(r.Max.X-thickness, r.Min.Y, r.Max.X, r.Max.Y), c)
}

func colorMaterial(ops *op.Ops, c color.NRGBA) op.CallOp {
	m := op.Record(ops)
	paint.ColorOp{Color: c}.Add(ops)
	return m.Stop()
}

func drawLabel(gtx layout.Context, fonts Fonts, f font.Font, size unit.Sp, c color.NRGBA, txt string, maxLines int) layout.Dimensions {
	mat := colorMaterial(gtx.Ops, c)
	lbl := widget.Label{MaxLines: maxLines}
	return lbl.Layout(gtx, fonts.Shaper, f, size, txt, mat)
}

func drawFlatButton(
	gtx layout.Context,
	fonts Fonts,
	btn *widget.Clickable,
	label string,
	size unit.Sp,
	bg, hoverBg, fg, borderCol color.NRGBA,
	padX, padY unit.Dp,
) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		curBg := bg
		if btn.Hovered() {
			curBg = hoverBg
		}
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{
			Left:   padX,
			Right:  padX,
			Top:    padY,
			Bottom: padY,
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return drawLabel(gtx, fonts, fonts.UI, size, fg, label, 1)
		})
		call := macro.Stop()

		box := image.Rectangle{Max: dims.Size}
		fillRect(gtx.Ops, box, curBg)
		if borderCol.A > 0 {
			strokeRect(gtx.Ops, box, borderCol, 1)
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func drawTextInput(
	gtx layout.Context,
	fonts Fonts,
	ed *widget.Editor,
	placeholder string,
	size unit.Sp,
) layout.Dimensions {
	border := colBorder
	if gtx.Focused(ed) {
		border = colBorderFocus
	}

	macro := op.Record(gtx.Ops)
	dims := layout.Inset{
		Left:   unit.Dp(8),
		Right:  unit.Dp(8),
		Top:    unit.Dp(6),
		Bottom: unit.Dp(6),
	}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if ed.Len() == 0 && placeholder != "" {
			phMacro := op.Record(gtx.Ops)
			_ = drawLabel(gtx, fonts, fonts.UI, size, colTextDim, placeholder, 1)
			phMacro.Stop().Add(gtx.Ops)
		}
		textMat := colorMaterial(gtx.Ops, colTextPrimary)
		selMat := colorMaterial(gtx.Ops, colBgSelection)
		return ed.Layout(gtx, fonts.Shaper, fonts.UI, size, textMat, selMat)
	})
	call := macro.Stop()

	box := image.Rectangle{Max: dims.Size}
	fillRect(gtx.Ops, box, colBgInput)
	strokeRect(gtx.Ops, box, border, 1)
	call.Add(gtx.Ops)
	return dims
}
