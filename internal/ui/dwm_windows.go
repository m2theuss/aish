//go:build windows

package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	dwmwaUseImmersiveDarkModeOld = 19
	dwmwaUseImmersiveDarkMode    = 20
	dwmwaCaptionColor            = 35
	dwmwaTextColor               = 36
)

var (
	modDwmapi               = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttrib  = modDwmapi.NewProc("DwmSetWindowAttribute")
)

func applyDarkTitleBar(hwnd uintptr) {
	if hwnd == 0 || procDwmSetWindowAttrib.Find() != nil {
		return
	}
	dark := int32(1)
	r1, _, _ := procDwmSetWindowAttrib.Call(
		hwnd,
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)),
		unsafe.Sizeof(dark),
	)
	if r1 != 0 {
		_, _, _ = procDwmSetWindowAttrib.Call(
			hwnd,
			dwmwaUseImmersiveDarkModeOld,
			uintptr(unsafe.Pointer(&dark)),
			unsafe.Sizeof(dark),
		)
	}

	// COLORREF is 0x00BBGGRR: #161B22 -> 0x00221B16, #E6EDF3 -> 0x00F3EDE6
	captionCol := uint32(0x00221B16)
	_, _, _ = procDwmSetWindowAttrib.Call(
		hwnd,
		dwmwaCaptionColor,
		uintptr(unsafe.Pointer(&captionCol)),
		unsafe.Sizeof(captionCol),
	)

	textCol := uint32(0x00F3EDE6)
	_, _, _ = procDwmSetWindowAttrib.Call(
		hwnd,
		dwmwaTextColor,
		uintptr(unsafe.Pointer(&textCol)),
		unsafe.Sizeof(textCol),
	)
}
