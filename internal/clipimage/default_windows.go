//go:build windows

package clipimage

import (
	"context"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	cfDIBV5       = 17
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procIsFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardData  = user32.NewProc("GetClipboardData")
	procRegisterFormat    = user32.NewProc("RegisterClipboardFormatW")
	procGlobalLock        = kernel32.NewProc("GlobalLock")
	procGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
	procGlobalSize        = kernel32.NewProc("GlobalSize")
)

type winReader struct{}

// Default returns the native Windows clipboard reader (no CGO).
func Default() Reader { return winReader{} }

func available(format uintptr) bool {
	r, _, _ := procIsFormatAvailable.Call(format)
	return r != 0
}

// openClipboard retries for a short while because another program often holds the clipboard for a moment.
func openClipboard(ctx context.Context) error {
	for i := 0; i < 10; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(30 * time.Millisecond):
		}
	}
	return fmt.Errorf("clipboard is busy")
}

func readHandle(format uintptr) ([]byte, error) {
	h, _, _ := procGetClipboardData.Call(format)
	if h == 0 {
		return nil, ErrNoImage
	}
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 {
		return nil, ErrNoImage
	}
	if size > countCap {
		return nil, &TooLargeError{Size: int64(size), Limit: MaxBytes}
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return nil, ErrNoImage
	}
	defer procGlobalUnlock.Call(h)
	out := make([]byte, size)
	copy(out, unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&ptr))), size))
	return out, nil
}

// Image implements Reader: the registered "PNG" format first, then a bitmap converted to PNG.
func (winReader) Image(ctx context.Context) (Image, error) {
	pngName, _ := windows.UTF16PtrFromString("PNG")
	pngFmt, _, _ := procRegisterFormat.Call(uintptr(unsafe.Pointer(pngName)))
	if err := openClipboard(ctx); err != nil {
		return Image{}, err
	}
	defer procCloseClipboard.Call()

	hasPNG := pngFmt != 0 && available(pngFmt)
	hasDIB := available(cfDIBV5) || available(cfDIB)
	if !hasPNG && !hasDIB {
		return Image{}, ErrNoImage
	}
	if available(cfUnicodeText) {
		return Image{}, ErrHasText
	}
	if hasPNG {
		data, err := readHandle(pngFmt)
		if err != nil {
			return Image{}, err
		}
		return Validate(data)
	}
	format := uintptr(cfDIB)
	if available(cfDIBV5) {
		format = cfDIBV5
	}
	dib, err := readHandle(format)
	if err != nil {
		return Image{}, err
	}
	data, err := DIBToPNG(dib)
	if err != nil {
		return Image{}, ErrUnsupportedFormat
	}
	return Validate(data)
}
