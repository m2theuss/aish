package pty

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Local patch: lets the caller route the pseudoconsole calls to a side-by-side conpty.dll (the one Windows
// Terminal ships, which starts its own OpenConsole.exe) instead of the inbox kernel32 implementation.
var (
	pcCreate, pcResize, pcClose *windows.LazyProc
)

// UseConPtyDLL switches the pseudoconsole implementation to the conpty.dll at path.
// OpenConsole.exe must sit next to it.
func UseConPtyDLL(path string) error {
	dll := windows.NewLazyDLL(path)
	if err := dll.Load(); err != nil {
		return err
	}
	pcCreate = dll.NewProc("ConptyCreatePseudoConsole")
	pcResize = dll.NewProc("ConptyResizePseudoConsole")
	pcClose = dll.NewProc("ConptyClosePseudoConsole")
	for _, p := range []*windows.LazyProc{pcCreate, pcResize, pcClose} {
		if err := p.Find(); err != nil {
			pcCreate, pcResize, pcClose = nil, nil, nil
			return err
		}
	}
	return nil
}

func coordToUint32(c windows.Coord) uintptr {
	return uintptr(uint32(uint16(c.X)) | uint32(uint16(c.Y))<<16)
}

func createPseudoConsole(size windows.Coord, in, out windows.Handle, flags uint32, hpc *windows.Handle) error {
	if pcCreate == nil {
		return windows.CreatePseudoConsole(size, in, out, flags, hpc)
	}
	r, _, _ := pcCreate.Call(coordToUint32(size), uintptr(in), uintptr(out), uintptr(flags), uintptr(unsafe.Pointer(hpc)))
	if r != 0 {
		return windows.Errno(uint32(r) & 0xFFFF)
	}
	return nil
}

func resizePseudoConsole(hpc windows.Handle, size windows.Coord) error {
	if pcResize == nil {
		return windows.ResizePseudoConsole(hpc, size)
	}
	r, _, _ := pcResize.Call(uintptr(hpc), coordToUint32(size))
	if r != 0 {
		return windows.Errno(uint32(r) & 0xFFFF)
	}
	return nil
}

func closePseudoConsole(hpc windows.Handle) {
	if pcClose == nil {
		windows.ClosePseudoConsole(hpc)
		return
	}
	pcClose.Call(uintptr(hpc))
}

// ConPtyDLLInUse reports whether UseConPtyDLL succeeded.
func ConPtyDLLInUse() bool { return pcCreate != nil }
