package driver

import (
	"context"
	"syscall"
	"unsafe"
)

func desktopUnlocked(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	pid, _, _ := kernel.NewProc("GetCurrentProcessId").Call()
	var session uint32
	ok, _, _ := kernel.NewProc("ProcessIdToSessionId").Call(pid, uintptr(unsafe.Pointer(&session)))
	if ok == 0 || session == 0 {
		return false
	}
	wts := syscall.NewLazyDLL("wtsapi32.dll")
	var state *uint32
	var size uint32
	ok, _, _ = wts.NewProc("WTSQuerySessionInformationW").Call(0, uintptr(session), 8, uintptr(unsafe.Pointer(&state)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || state == nil {
		return false
	}
	defer wts.NewProc("WTSFreeMemory").Call(uintptr(unsafe.Pointer(state)))
	if size != 4 || *state != 0 {
		return false
	}
	// A secure or disconnected desktop must not be opened for GUI automation.
	dll := syscall.NewLazyDLL("user32.dll")
	handle, _, _ := dll.NewProc("OpenInputDesktop").Call(0, 0, 1)
	if handle == 0 {
		return false
	}
	defer dll.NewProc("CloseDesktop").Call(handle)
	var name [128]uint16
	var needed uint32
	ok, _, _ = dll.NewProc("GetUserObjectInformationW").Call(handle, 2, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Sizeof(name)), uintptr(unsafe.Pointer(&needed)))
	return ok != 0 && syscall.UTF16ToString(name[:]) == "Default"
}
