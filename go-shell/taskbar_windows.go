//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Taskbar handling: ensure visible, native auto-hide only, never SW_HIDE.

const (
	abmGetState = 0x00000004
	abmSetState = 0x0000000A

	absAutoHide    = 0x1
	absAlwaysOnTop = 0x2
)

type appBarData struct {
	Size            uint32
	Hwnd            hwnd
	CallbackMessage uint32
	Edge            uint32
	Rc              rect
	LParam          uintptr
}

func taskbarHwnd() hwnd {
	h, _, _ := procFindWindowW.Call(
		uintptr(unsafe.Pointer(utf16("Shell_TrayWnd"))), 0)
	return h
}

func taskbarState() uintptr {
	bar := appBarData{Hwnd: taskbarHwnd()}
	bar.Size = uint32(unsafe.Sizeof(bar))
	r, _, _ := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&bar)))
	return r
}

func setTaskbarState(state uintptr) {
	bar := appBarData{Hwnd: taskbarHwnd(), LParam: state}
	bar.Size = uint32(unsafe.Sizeof(bar))
	procSHAppBarMessage.Call(abmSetState, uintptr(unsafe.Pointer(&bar)))
}

// ensureTaskbarsVisible shows primary + secondary taskbars. This is the
// only visibility operation DeskBrain ever performs on the taskbar.
func ensureTaskbarsVisible() {
	if h := taskbarHwnd(); h != 0 && !isVisible(h) {
		showWindow(h, swShow)
	}
	class := utf16("Shell_SecondaryTrayWnd")
	var prev hwnd
	for {
		h, _, _ := procFindWindowExW.Call(0, prev,
			uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			break
		}
		if !isVisible(h) {
			showWindow(h, swShow)
		}
		prev = h
	}
}

func applyTaskbarDecision(d TaskbarDecision) {
	if d.EnsureVisible {
		ensureTaskbarsVisible()
	}
	state := taskbarState()
	if d.SetAutoHide {
		setTaskbarState(state | absAutoHide | absAlwaysOnTop)
	} else if d.ClearAutoHide {
		setTaskbarState((state &^ absAutoHide) | absAlwaysOnTop)
	}
}

// ---- Autostart (HKCU Run key) ----

const (
	hkeyCurrentUser = 0x80000001
	keySetValue     = 0x0002
	regSZ           = 1
)

func setAutostart(exePath string, enable bool) error {
	var key uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16(`Software\Microsoft\Windows\CurrentVersion\Run`))),
		0, keySetValue, uintptr(unsafe.Pointer(&key)))
	if r != 0 {
		return fmt.Errorf("RegOpenKeyEx 失败 (%d)", r)
	}
	defer procRegCloseKey.Call(key)

	name := utf16("DeskBrain")
	if !enable {
		procRegDeleteValueW.Call(key, uintptr(unsafe.Pointer(name)))
		return nil
	}
	value := utf16Slice(fmt.Sprintf("%q", exePath))
	r, _, _ = procRegSetValueExW.Call(key, uintptr(unsafe.Pointer(name)), 0, regSZ,
		uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
	if r != 0 {
		return fmt.Errorf("RegSetValueEx 失败 (%d)", r)
	}
	_ = syscall.Errno(0)
	return nil
}
