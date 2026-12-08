// Package clipimage reads an image from the operating system clipboard. The Gio toolkit only exposes text, so
// images come from platform code (native calls on Windows, wl-paste or xclip on Linux).
package clipimage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	// MaxBytes is the largest image accepted (5 MiB).
	MaxBytes = 5 << 20
	// Timeout bounds one clipboard read.
	Timeout = 3 * time.Second
	// countCap bounds how much of an oversized image is read just to report its size.
	countCap = 256 << 20
)

// Format is an accepted image format.
type Format string

const (
	PNG  Format = "png"
	JPEG Format = "jpeg"
)

// Ext is the file extension of the format, without the dot.
func (f Format) Ext() string {
	if f == JPEG {
		return "jpg"
	}
	return "png"
}

// Image is an image read from the clipboard.
type Image struct {
	Data   []byte
	Format Format
}

var (
	// ErrNoImage means the clipboard holds no image (it is empty or holds something else).
	ErrNoImage = errors.New("clipboard has no image")
	// ErrHasText means the clipboard holds text as well as an image; text wins, so no image is returned.
	ErrHasText = errors.New("clipboard also has text")
	// ErrUnsupportedFormat means the clipboard image is not PNG or JPEG.
	ErrUnsupportedFormat = errors.New("clipboard image is not PNG or JPEG")
	// ErrNoTool means no tool to read the clipboard is installed (Linux).
	ErrNoTool = errors.New("no clipboard tool found")
)

// TooLargeError reports an image over the size limit.
type TooLargeError struct {
	Size  int64 // bytes read; at least the limit plus one when the image was cut short
	Limit int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("image has %d bytes, the limit is %d", e.Size, e.Limit)
}

// Reader reads the image on the clipboard. Implementations must honor the context and never block the caller
// beyond it.
type Reader interface {
	Image(ctx context.Context) (Image, error)
}

var (
	pngSig  = []byte("\x89PNG\r\n\x1a\n")
	jpegSig = []byte{0xFF, 0xD8, 0xFF}
)

// Detect finds the format from the first bytes, ignoring any type the source declared.
func Detect(data []byte) (Format, bool) {
	switch {
	case bytes.HasPrefix(data, pngSig):
		return PNG, true
	case bytes.HasPrefix(data, jpegSig):
		return JPEG, true
	}
	return "", false
}

// Validate checks size and format of data read from the clipboard.
func Validate(data []byte) (Image, error) {
	if len(data) == 0 {
		return Image{}, ErrNoImage
	}
	if len(data) > MaxBytes {
		return Image{}, &TooLargeError{Size: int64(len(data)), Limit: MaxBytes}
	}
	f, ok := Detect(data)
	if !ok {
		return Image{}, ErrUnsupportedFormat
	}
	return Image{Data: data, Format: f}, nil
}

// ReadLimited reads r keeping at most MaxBytes in memory. When r holds more, it returns a TooLargeError whose size
// is the real size (counted without storing it, up to a cap).
func ReadLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) <= MaxBytes {
		return data, nil
	}
	rest, _ := io.Copy(io.Discard, io.LimitReader(r, countCap))
	return nil, &TooLargeError{Size: int64(len(data)) + rest, Limit: MaxBytes}
}
