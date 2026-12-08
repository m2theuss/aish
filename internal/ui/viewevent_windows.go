//go:build windows

package ui

import "gioui.org/app"

// handleViewEvent applies the dark title bar once the native Win32 window exists.
func handleViewEvent(e app.ViewEvent) {
	if ve, ok := e.(app.Win32ViewEvent); ok && ve.Valid() {
		applyDarkTitleBar(ve.HWND)
	}
}
