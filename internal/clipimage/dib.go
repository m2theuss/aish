package clipimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

var errBadDIB = errors.New("unsupported bitmap on the clipboard")

// DIBToPNG converts a Windows device independent bitmap (CF_DIB or CF_DIBV5, header plus pixels, no file header)
// to PNG. It handles the 24 and 32 bit uncompressed forms that screenshots use, bottom up or top down. Alpha is
// ignored (clipboard bitmaps often carry garbage there), so the result is opaque.
func DIBToPNG(dib []byte) ([]byte, error) {
	if len(dib) < 40 {
		return nil, errBadDIB
	}
	hdrSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	if hdrSize < 40 || hdrSize > len(dib) {
		return nil, errBadDIB
	}
	w := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	h := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bpp := int(binary.LittleEndian.Uint16(dib[14:16]))
	comp := binary.LittleEndian.Uint32(dib[16:20])
	clrUsed := int(binary.LittleEndian.Uint32(dib[32:36]))
	topDown := h < 0
	if topDown {
		h = -h
	}
	if w <= 0 || h <= 0 || w > 32768 || h > 32768 {
		return nil, errBadDIB
	}
	if (bpp != 24 && bpp != 32) || (comp != 0 && comp != 3) { // BI_RGB or BI_BITFIELDS
		return nil, fmt.Errorf("%w (%d bit, compression %d)", errBadDIB, bpp, comp)
	}
	off := hdrSize
	if comp == 3 && hdrSize == 40 {
		off += 12 // three channel masks follow the basic header
	}
	off += clrUsed * 4
	stride := ((w*bpp + 31) / 32) * 4
	if off+stride*h > len(dib) {
		return nil, fmt.Errorf("%w (truncated)", errBadDIB)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	bytesPP := bpp / 8
	for y := 0; y < h; y++ {
		srcY := y
		if !topDown {
			srcY = h - 1 - y
		}
		row := dib[off+srcY*stride:]
		for x := 0; x < w; x++ {
			px := row[x*bytesPP:]
			img.SetNRGBA(x, y, color.NRGBA{R: px[2], G: px[1], B: px[0], A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
