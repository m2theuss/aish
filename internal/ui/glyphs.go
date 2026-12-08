package ui

import (
	_ "embed"

	"gioui.org/font"
	"gioui.org/font/opentype"
)

// DejaVu fonts (Bitstream Vera license, see assets/fonts/LICENSE.txt) are embedded as the glyph fallback
// for symbols, dingbats, arrows and box drawing that the Go fonts do not cover. They sit after the Go
// faces in the collection, so ordinary text keeps using the Go fonts.
//
//go:embed assets/fonts/DejaVuSansMono.ttf
var dejaVuSansMonoTTF []byte

//go:embed assets/fonts/DejaVuSans.ttf
var dejaVuSansTTF []byte

func symbolFallbackFaces() []font.FontFace {
	var out []font.FontFace
	for _, f := range []struct {
		name string
		data []byte
	}{{"DejaVu Sans Mono", dejaVuSansMonoTTF}, {"DejaVu Sans", dejaVuSansTTF}} {
		face, err := opentype.Parse(f.data)
		if err != nil {
			continue
		}
		out = append(out, font.FontFace{Font: font.Font{Typeface: font.Typeface(f.name)}, Face: face})
	}
	return out
}

// glyphSubstitutes maps characters missing from every embedded font to the closest drawable character.
// It only affects rendering; terminal contents and selection text are unchanged.
var glyphSubstitutes = map[rune]rune{
	'⎿': '└', // ⎿ -> └
	'⏺': '●', // ⏺ -> ●
	'⏵': '▶', // ⏵ -> ▶
	'⏴': '◀', // ⏴ -> ◀
}

// renderRune returns the rune to draw for r.
func renderRune(r rune) rune {
	if s, ok := glyphSubstitutes[r]; ok {
		return s
	}
	if r >= 0x2800 && r <= 0x28FF {
		return r // braille is covered by DejaVu Sans
	}
	return r
}

// renderContent applies renderRune to every rune of a cell.
func renderContent(s string) string {
	for _, r := range s {
		if _, ok := glyphSubstitutes[r]; ok {
			out := make([]rune, 0, len(s))
			for _, r := range s {
				out = append(out, renderRune(r))
			}
			return string(out)
		}
	}
	return s
}
