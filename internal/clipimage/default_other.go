//go:build !linux && !windows

package clipimage

import "context"

type unsupportedReader struct{}

func (unsupportedReader) Image(context.Context) (Image, error) { return Image{}, ErrNoTool }

// Default returns a reader that reports no tool: image paste is available on Linux and Windows only.
func Default() Reader { return unsupportedReader{} }
