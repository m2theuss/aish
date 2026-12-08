package ui

import "gioui.org/layout"

// activeCellW is the terminal cell width of the active tab in pixels, 0 before the first measurement.
func (a *App) activeCellW() int {
	if a.activeTab >= 0 && a.activeTab < len(a.tabs) {
		return a.tabs[a.activeTab].termView.cellW
	}
	return 0
}

// noteWindowWidth remembers the full window width, used by the sidebar decision.
func (a *App) noteWindowWidth(gtx layout.Context) {
	if w := gtx.Constraints.Max.X; w > 0 && gtx.Constraints.Max.Y > 0 {
		a.windowW = w
	}
}

// sidebarVisible reports whether the sidebar is drawn: the user wants it open and either it fits next to the
// minimum terminal or the user reopened it on purpose in a narrow window.
func (a *App) sidebarVisible(gtx layout.Context) bool {
	if !a.sidebarOpen {
		return false
	}
	if sidebarFits(gtx.Metric, a.windowW, a.activeCellW()) {
		a.sidebarForced = false
		return true
	}
	return a.sidebarForced
}

// toggleSidebar handles the sidebar button. When the sidebar was collapsed automatically, a click reopens it
// anyway (the terminal then scrolls horizontally); otherwise it toggles the user choice.
func (a *App) toggleSidebar(gtx layout.Context) {
	if a.sidebarOpen && !a.sidebarVisible(gtx) {
		a.sidebarForced = true
		return
	}
	a.sidebarOpen = !a.sidebarOpen
	a.sidebarForced = false
}
