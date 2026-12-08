package clipimage

import (
	"bytes"
	"errors"
	"testing"
)

var tinyPNG = append(append([]byte{}, pngSig...), []byte("rest")...)
var tinyJPEG = append(append([]byte{}, jpegSig...), []byte("rest")...)

func TestDetectUsesTheBytesNotTheDeclaredType(t *testing.T) {
	if f, ok := Detect(tinyPNG); !ok || f != PNG {
		t.Fatalf("png: %v %v", f, ok)
	}
	if f, ok := Detect(tinyJPEG); !ok || f != JPEG {
		t.Fatalf("jpeg: %v %v", f, ok)
	}
	for name, data := range map[string][]byte{
		"gif":  []byte("GIF89a..."),
		"webp": []byte("RIFF....WEBPVP8 "),
		"bmp":  []byte("BM......"),
		"text": []byte("hello"),
	} {
		if _, ok := Detect(data); ok {
			t.Errorf("%s must not be detected as PNG or JPEG", name)
		}
	}
}

func TestFormatExtensions(t *testing.T) {
	if PNG.Ext() != "png" || JPEG.Ext() != "jpg" {
		t.Fatalf("extensions: %s %s", PNG.Ext(), JPEG.Ext())
	}
}

func TestValidate(t *testing.T) {
	if _, err := Validate(nil); !errors.Is(err, ErrNoImage) {
		t.Fatalf("empty: %v", err)
	}
	if img, err := Validate(tinyPNG); err != nil || img.Format != PNG {
		t.Fatalf("png: %+v %v", img, err)
	}
	if _, err := Validate([]byte("GIF89a....")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("gif: %v", err)
	}
	exact := append(append([]byte{}, pngSig...), make([]byte, MaxBytes-len(pngSig))...)
	if _, err := Validate(exact); err != nil {
		t.Fatalf("an image of exactly the limit is accepted: %v", err)
	}
	over := append(exact, 0)
	var tl *TooLargeError
	if _, err := Validate(over); !errors.As(err, &tl) || tl.Size != MaxBytes+1 || tl.Limit != MaxBytes {
		t.Fatalf("over the limit: %v", err)
	}
}

func TestReadLimitedKeepsMemoryBoundedAndReportsTheRealSize(t *testing.T) {
	small, err := ReadLimited(bytes.NewReader(tinyPNG))
	if err != nil || !bytes.Equal(small, tinyPNG) {
		t.Fatalf("small read: %v", err)
	}
	big := bytes.NewReader(make([]byte, 7<<20))
	var tl *TooLargeError
	if _, err := ReadLimited(big); !errors.As(err, &tl) || tl.Size != 7<<20 {
		t.Fatalf("7 MiB image: %v", err)
	}
}
