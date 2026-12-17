//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Minimal Win32 bindings via syscall. Zero third-party dependencies: the
// whole shell is stdlib + documented Win32 APIs, so it cross-compiles from
// Linux to a single .exe with CGO_ENABLED=0.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
)

var (
	procRegisterClassExW          = user32.NewProc("RegisterClassExW")
	procCreateWindowExW           = user32.NewProc("CreateWindowExW")
	procDefWindowProcW            = user32.NewProc("DefWindowProcW")
	procGetMessageW               = user32.NewProc("GetMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessageW          = user32.NewProc("DispatchMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procShowWindow                = user32.NewProc("ShowWindow")
	procSetWindowPos              = user32.NewProc("SetWindowPos")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procEnumWindows               = user32.NewProc("EnumWindows")
	procEnumChildWindows          = user32.NewProc("EnumChildWindows")
	procIsWindowVisible           = user32.NewProc("IsWindowVisible")
	procIsIconic                  = user32.NewProc("IsIconic")
	procGetWindowTextW            = user32.NewProc("GetWindowTextW")
	procGetClassNameW             = user32.NewProc("GetClassNameW")
	procGetWindowLongPtrW         = user32.NewProc("GetWindowLongPtrW")
	procGetWindow                 = user32.NewProc("GetWindow")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop          = user32.NewProc("BringWindowToTop")
	procAttachThreadInput         = user32.NewProc("AttachThreadInput")
	procGetCurrentThreadId        = kernel32.NewProc("GetCurrentThreadId")
	procFindWindowW               = user32.NewProc("FindWindowW")
	procFindWindowExW             = user32.NewProc("FindWindowExW")
	procRegisterHotKey            = user32.NewProc("RegisterHotKey")
	procRegisterWindowMessageW    = user32.NewProc("RegisterWindowMessageW")
	procUnregisterHotKey          = user32.NewProc("UnregisterHotKey")
	procSetTimer                  = user32.NewProc("SetTimer")
	procKillTimer                 = user32.NewProc("KillTimer")
	procLoadIconW                 = user32.NewProc("LoadIconW")
	procLoadCursorW               = user32.NewProc("LoadCursorW")
	procCreatePopupMenu           = user32.NewProc("CreatePopupMenu")
	procAppendMenuW               = user32.NewProc("AppendMenuW")
	procTrackPopupMenu            = user32.NewProc("TrackPopupMenu")
	procDestroyMenu               = user32.NewProc("DestroyMenu")
	procGetCursorPos              = user32.NewProc("GetCursorPos")
	procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	procGetWindowRect             = user32.NewProc("GetWindowRect")
	procSetCapture                = user32.NewProc("SetCapture")
	procReleaseCapture            = user32.NewProc("ReleaseCapture")
	procMessageBoxW               = user32.NewProc("MessageBoxW")
	procSystemParametersInfoW     = user32.NewProc("SystemParametersInfoW")
	procGetDC                     = user32.NewProc("GetDC")
	procReleaseDC                 = user32.NewProc("ReleaseDC")
	procBeginPaint                = user32.NewProc("BeginPaint")
	procEndPaint                  = user32.NewProc("EndPaint")
	procFillRect                  = user32.NewProc("FillRect")
	procDrawTextW                 = user32.NewProc("DrawTextW")
	procDrawIconEx                = user32.NewProc("DrawIconEx")
	procUpdateLayeredWindow       = user32.NewProc("UpdateLayeredWindow")
	procTrackMouseEvent           = user32.NewProc("TrackMouseEvent")
	procSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware        = user32.NewProc("SetProcessDPIAware")

	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procCreateBitmap           = gdi32.NewProc("CreateBitmap")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procEllipse                = gdi32.NewProc("Ellipse")
	procMoveToEx               = gdi32.NewProc("MoveToEx")
	procLineTo                 = gdi32.NewProc("LineTo")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")

	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW      = shell32.NewProc("ShellExecuteW")
	procExtractIconExW     = shell32.NewProc("ExtractIconExW")
	procSHGetFileInfoW     = shell32.NewProc("SHGetFileInfoW")
	procSHAppBarMessage    = shell32.NewProc("SHAppBarMessage")
	procDestroyIcon        = user32.NewProc("DestroyIcon")
	procCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	procPostMessageW       = user32.NewProc("PostMessageW")

	procCreateMutexW              = kernel32.NewProc("CreateMutexW")
	procGetLastError              = kernel32.NewProc("GetLastError")
	procOpenProcess               = kernel32.NewProc("OpenProcess")
	procCloseHandle               = kernel32.NewProc("CloseHandle")
	procQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	procGetTickCount64            = kernel32.NewProc("GetTickCount64")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

type hwnd = uintptr
type hdc = uintptr

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) W() int32 { return r.Right - r.Left }
func (r rect) H() int32 { return r.Bottom - r.Top }

type msg struct {
	Hwnd    hwnd
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type paintStruct struct {
	Hdc         hdc
	Erase       int32
	RcPaint     rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExAppWindow  = 0x00040000
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000

	swHide     = 0
	swShow     = 5
	swMinimize = 6
	swRestore  = 9

	wmDestroy         = 0x0002
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmKeyDown         = 0x0100
	wmTimer           = 0x0113
	wmHotKey          = 0x0312
	wmMouseMove       = 0x0200
	wmLButtonDown     = 0x0201
	wmLButtonUp       = 0x0202
	wmLButtonDbl      = 0x0203
	wmRButtonUp       = 0x0205
	wmMouseWheel      = 0x020A
	csDblClks         = 0x0008
	wmMouseLeave      = 0x02A3
	wmCommand         = 0x0111
	wmDisplayChg      = 0x007E
	wmApp             = 0x8000
	wmTrayCallback    = wmApp + 1

	gwlExStyle = -20
	gwOwner    = 4

	vkEscape = 0x1B

	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000

	idiApplication = 32512
	idcArrow       = 32512

	spiGetWorkArea = 0x0030

	dwmwaCloaked = 14

	processQueryLimited = 0x1000

	hwndTopmost   = ^uintptr(0) // -1
	hwndBottom    = 1
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
)

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func utf16Slice(s string) []uint16 {
	v, _ := syscall.UTF16FromString(s)
	return v
}

func fromUTF16(buf []uint16) string {
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(buf[:n])
}

func moduleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

func registerClass(name string, wndProc uintptr, bgBrush uintptr) bool {
	return registerClassStyle(name, wndProc, bgBrush, 0)
}

func registerClassStyle(name string, wndProc uintptr, bgBrush uintptr, style uint32) bool {
	cls := wndClassEx{
		Style:      style,
		WndProc:    wndProc,
		Instance:   moduleHandle(),
		Cursor:     loadCursor(idcArrow),
		Background: bgBrush,
		ClassName:  utf16(name),
	}
	cls.Size = uint32(unsafe.Sizeof(cls))
	r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&cls)))
	return r != 0
}

func loadCursor(id uintptr) uintptr {
	c, _, _ := procLoadCursorW.Call(0, id)
	return c
}

func loadStockIcon() uintptr {
	i, _, _ := procLoadIconW.Call(0, idiApplication)
	return i
}

func createWindow(exStyle, style uint32, class, title string, x, y, w, h int32) hwnd {
	r, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle), uintptr(unsafe.Pointer(utf16(class))),
		uintptr(unsafe.Pointer(utf16(title))), uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, moduleHandle(), 0)
	return r
}

func showWindow(h hwnd, cmd int32) {
	procShowWindow.Call(h, uintptr(cmd))
}

func windowText(h hwnd) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return fromUTF16(buf[:n])
}

func className(h hwnd) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return fromUTF16(buf[:n])
}

func exStyle(h hwnd) uint32 {
	idx := int32(gwlExStyle)
	r, _, _ := procGetWindowLongPtrW.Call(h, uintptr(idx))
	return uint32(r)
}

func isVisible(h hwnd) bool {
	r, _, _ := procIsWindowVisible.Call(h)
	return r != 0
}

func isIconic(h hwnd) bool {
	r, _, _ := procIsIconic.Call(h)
	return r != 0
}

func isCloaked(h hwnd) bool {
	var cloaked uint32
	r, _, _ := procDwmGetWindowAttribute.Call(h, dwmwaCloaked,
		uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return r == 0 && cloaked != 0
}

func windowPID(h hwnd) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func processImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	proc, _, _ := procOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if proc == 0 {
		return ""
	}
	defer procCloseHandle.Call(proc)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageName.Call(proc, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	return fromUTF16(buf[:size])
}

func workArea() rect {
	var r rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if r.W() <= 0 || r.H() <= 0 {
		return rect{0, 0, 1920, 1040}
	}
	return r
}

func messageBox(owner hwnd, text, title string) {
	procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(utf16(text))),
		uintptr(unsafe.Pointer(utf16(title))), 0x40) // MB_ICONINFORMATION
}

func shellOpen(path string) bool {
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16("open"))),
		uintptr(unsafe.Pointer(utf16(path))), 0, 0, swShow)
	return r > 32
}

// activateWindow restores and foregrounds a window, using the
// AttachThreadInput trick so SetForegroundWindow is not refused.
func activateWindow(h hwnd) {
	if isIconic(h) {
		showWindow(h, swRestore)
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != 0 && fg != h {
		fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
		myThread, _, _ := procGetCurrentThreadId.Call()
		if fgThread != 0 && fgThread != myThread {
			procAttachThreadInput.Call(myThread, fgThread, 1)
			procSetForegroundWindow.Call(h)
			procBringWindowToTop.Call(h)
			procAttachThreadInput.Call(myThread, fgThread, 0)
			return
		}
	}
	procSetForegroundWindow.Call(h)
	procBringWindowToTop.Call(h)
}

// screenSize is the primary display size in physical pixels.
func screenSize() (int32, int32) {
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if w == 0 || h == 0 {
		return 1920, 1080
	}
	return int32(w), int32(h)
}

func tickMs() int64 {
	r, _, _ := procGetTickCount64.Call()
	return int64(r)
}

func cursorPos() point {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt
}
