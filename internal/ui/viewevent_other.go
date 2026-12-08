//go:build linux && cgo

package ui

/*
#cgo linux pkg-config: x11
#include <stdlib.h>
#include <stdint.h>
#include <X11/Xlib.h>
#include <X11/Xatom.h>

static void aish_set_net_wm_icon(void *dpy_ptr, unsigned long win, const uint32_t *argb, size_t count) {
	if (dpy_ptr == NULL || win == 0 || argb == NULL || count == 0) {
		return;
	}
	Display *dpy = (Display *)dpy_ptr;
	Atom net_wm_icon = XInternAtom(dpy, "_NET_WM_ICON", False);
	if (net_wm_icon == None) {
		return;
	}
	unsigned long *buf = (unsigned long *)malloc(count * sizeof(unsigned long));
	if (buf == NULL) {
		return;
	}
	for (size_t i = 0; i < count; i++) {
		buf[i] = (unsigned long)argb[i];
	}
	XChangeProperty(dpy, (Window)win, net_wm_icon, XA_CARDINAL, 32, PropModeReplace, (const unsigned char *)buf, (int)count);
	XFlush(dpy);
	free(buf);
}
*/
import "C"

import (
	"unsafe"

	"gioui.org/app"
)

// handleViewEvent sets _NET_WM_ICON on X11 windows so portable Linux launches show the project icon
// in window switchers and taskbars even before .desktop cache lookup completes.
func handleViewEvent(e app.ViewEvent) {
	ve, ok := e.(app.X11ViewEvent)
	if !ok || !ve.Valid() || ve.Display == nil || ve.Window == 0 {
		return
	}
	payload := defaultNetWMIconPayload()
	if len(payload) == 0 {
		return
	}
	C.aish_set_net_wm_icon(ve.Display, C.ulong(ve.Window), (*C.uint32_t)(unsafe.Pointer(&payload[0])), C.size_t(len(payload)))
}
