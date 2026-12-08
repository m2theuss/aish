package clipimage

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

// makeDIB builds a 2x2 bitmap: pixels in BGR(A) order, rows as stored (bottom row first unless topDown).
func makeDIB(bpp int, topDown bool, comp uint32, rows [][]byte) []byte {
	h := int32(2)
	if topDown {
		h = -2
	}
	hdr := make([]byte, 40)
	binary.LittleEndian.PutUint32(hdr[0:], 40)
	binary.LittleEndian.PutUint32(hdr[4:], 2)
	binary.LittleEndian.PutUint32(hdr[8:], uint32(h))
	binary.LittleEndian.PutUint16(hdr[12:], 1)
	binary.LittleEndian.PutUint16(hdr[14:], uint16(bpp))
	binary.LittleEndian.PutUint32(hdr[16:], comp)
	out := hdr
	if comp == 3 {
		out = append(out, make([]byte, 12)...)
	}
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}

func TestDIBToPNG32BitBottomUp(t *testing.T) {
	// stored bottom row first: bottom = blue,green ; top = red,white (BGRA)
	bottom := []byte{255, 0, 0, 0, 0, 255, 0, 0}
	top := []byte{0, 0, 255, 0, 255, 255, 255, 0}
	data, err := DIBToPNG(makeDIB(32, false, 3, [][]byte{bottom, top}))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	check := func(x, y int, r, g, b uint32) {
		gr, gg, gb, ga := img.At(x, y).RGBA()
		if gr>>8 != r || gg>>8 != g || gb>>8 != b || ga>>8 != 255 {
			t.Errorf("(%d,%d) = %d,%d,%d,%d", x, y, gr>>8, gg>>8, gb>>8, ga>>8)
		}
	}
	check(0, 0, 255, 0, 0)
	check(1, 0, 255, 255, 255)
	check(0, 1, 0, 0, 255)
	check(1, 1, 0, 255, 0)
}

func TestDIBToPNG24BitTopDownWithRowPadding(t *testing.T) {
	// 2 pixels of 3 bytes = 6 bytes, padded to 8 per row
	r0 := []byte{0, 0, 255, 0, 255, 0, 9, 9}
	r1 := []byte{255, 0, 0, 1, 2, 3, 9, 9}
	data, err := DIBToPNG(makeDIB(24, true, 0, [][]byte{r0, r1}))
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(data))
	if r, g, b, _ := img.At(0, 0).RGBA(); r>>8 != 255 || g != 0 || b != 0 {
		t.Fatalf("top left must be red: %d %d %d", r>>8, g, b)
	}
	if r, g, b, _ := img.At(0, 1).RGBA(); r != 0 || g != 0 || b>>8 != 255 {
		t.Fatalf("bottom left must be blue")
	}
}

func TestDIBToPNGRefusesBadInput(t *testing.T) {
	for name, d := range map[string][]byte{
		"short":     []byte{1, 2, 3},
		"8 bit":     makeDIB(8, false, 0, [][]byte{{0, 0, 0, 0}, {0, 0, 0, 0}}),
		"truncated": makeDIB(32, false, 0, [][]byte{{0, 0, 0, 0}}),
		"rle":       makeDIB(24, false, 1, [][]byte{{0}, {0}}),
	} {
		if _, err := DIBToPNG(d); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}
