package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"sync"

	"golang.org/x/image/draw"
)

var netWMIconSizes = []int{16, 32, 48, 128}

var (
	cachedNetWMIconOnce sync.Once
	cachedNetWMIcon     []uint32
)

// BuildNetWMIconPayload decodes pngData and encodes multi-size ARGB words for EWMH _NET_WM_ICON:
// each icon frame consists of [width, height, argb_0, argb_1, ...].
func BuildNetWMIconPayload(pngData []byte, sizes []int) ([]uint32, error) {
	src, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("decode PNG logo: %w", err)
	}
	if src.Bounds().Empty() {
		return nil, fmt.Errorf("PNG logo has empty bounds")
	}

	var out []uint32
	for _, sz := range sizes {
		if sz <= 0 {
			continue
		}
		dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		out = append(out, uint32(sz), uint32(sz))
		for y := 0; y < sz; y++ {
			rowOff := y * dst.Stride
			for x := 0; x < sz; x++ {
				p := dst.Pix[rowOff+x*4:]
				word := (uint32(p[3]) << 24) | (uint32(p[0]) << 16) | (uint32(p[1]) << 8) | uint32(p[2])
				out = append(out, word)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid icon sizes requested")
	}
	return out, nil
}

func defaultNetWMIconPayload() []uint32 {
	cachedNetWMIconOnce.Do(func() {
		if payload, err := BuildNetWMIconPayload(embeddedLogoPNG, netWMIconSizes); err == nil {
			cachedNetWMIcon = payload
		}
	})
	return cachedNetWMIcon
}
