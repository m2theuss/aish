//go:build linux && cgo

package ui

import "gioui.org/app"

// handleViewEvent is a no-op outside Windows.
func handleViewEvent(app.ViewEvent) {}
