//go:build linux

package clipimage

// Default returns the clipboard reader of this platform: wl-paste or xclip.
func Default() Reader { return toolReader{} }
