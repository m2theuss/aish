package ui

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png"

	"gioui.org/op/paint"
)

//go:embed assets/aish-logo.png
var embeddedLogoPNG []byte

// LoadEmbeddedLogo decodes the embedded aish PNG logo into a reusable GPU ImageOp.
func LoadEmbeddedLogo() (paint.ImageOp, bool) {
	img, _, err := image.Decode(bytes.NewReader(embeddedLogoPNG))
	if err != nil {
		return paint.ImageOp{}, false
	}
	return paint.NewImageOp(img), true
}
