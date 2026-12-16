//go:build windows

package main

import (
	"os"
	"path/filepath"
	"unsafe"
)

// DeskBrain Go shell: single-exe Windows shell, no installer, no runtime.
// Tray + hotkeys + Dock + taskbar rescue. See README.md in this folder.

const (
	hotkeyRescue    = 1 // Ctrl+Alt+T
	hotkeyLaunchpad = 2 // Ctrl+Alt+L
	timerRefresh    = 1

	menuOpenUI    = 1001
	menuRescue    = 1002
	menuAutostart = 1003
	menuExit      = 1004
)

type app struct {
	settings     Settings
	settingsPath string
	exePath      string

	mainWnd     hwnd // hidden: tray + hotkeys + timer
	dockWnd     hwnd
	launchWnd   hwnd
	trayAdded   bool
	origAppBar  uintptr // taskbar state at startup, restored on exit
	rescued     bool
	dockItems   []DockItem
	dockWindows map[string]hwnd // item key -> representative window
	iconCache   map[string]uintptr
	hoverIndex  int
	launchShown bool
}

var theApp *app

func main() {
	// Single instance.
	mutex, _, _ := procCreateMutexW.Call(0, 1,
		uintptr(unsafe.Pointer(utf16("DeskBrainGoShellMutex"))))
	if mutex != 0 {
		if err, _, _ := procGetLastError.Call(); err == 183 { // ERROR_ALREADY_EXISTS
			return
		}
	}

	// Per-monitor DPI awareness v2, fall back to system DPI aware.
	if r, _, _ := procSetProcessDpiAwarenessCtx.Call(^uintptr(3)); r == 0 { // -4
		procSetProcessDPIAware.Call()
	}

	exe, _ := os.Executable()
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData, _ = os.UserConfigDir()
	}
	settingsPath := filepath.Join(appData, "DeskBrain", "settings.json")

	a := &app{
		settings:     LoadSettings(settingsPath),
		settingsPath: settingsPath,
		exePath:      exe,
		dockWindows:  map[string]hwnd{},
		iconCache:    map[string]uintptr{},
		hoverIndex:   -1,
	}
	theApp = a

	// Taskbar iron rule: ensure visible at startup, remember original
	// appbar state so exit can restore it. Never fully hide it.
	a.origAppBar = taskbarState()
	applyTaskbarDecision(DecideTaskbar(a.settings.Mode(), a.settings.DockEnabled))

	wndProc := sharedWndProc()
	if !registerClass("DeskBrainMain", wndProc, 0) {
		return
	}
	a.mainWnd = createWindow(wsExToolWindow, wsPopup, "DeskBrainMain", "DeskBrain",
		0, 0, 0, 0)
	if a.mainWnd == 0 {
		return
	}

	a.addTray()
	procRegisterHotKey.Call(a.mainWnd, hotkeyRescue, modControl|modAlt|modNoRepeat, 'T')
	procRegisterHotKey.Call(a.mainWnd, hotkeyLaunchpad, modControl|modAlt|modNoRepeat, 'L')
	procSetTimer.Call(a.mainWnd, timerRefresh, 1000, 0)

	if a.settings.DockEnabled {
		a.createDock()
		a.refreshDock()
	}

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	a.shutdown()
}

func (a *app) shutdown() {
	procKillTimer.Call(a.mainWnd, timerRefresh)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyRescue)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyLaunchpad)
	a.removeTray()
	// Restore the taskbar to how we found it (and never leave it hidden).
	setTaskbarState(a.origAppBar)
	ensureTaskbarsVisible()
	_ = SaveSettings(a.settingsPath, a.settings)
}

func mainWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch {
	case h == a.dockWnd:
		return dockWndProc(h, message, wParam, lParam)
	case h == a.launchWnd:
		return launchpadWndProc(h, message, wParam, lParam)
	}
	switch message {
	case wmHotKey:
		switch wParam {
		case hotkeyRescue:
			a.rescueTaskbar()
		case hotkeyLaunchpad:
			a.toggleLaunchpad()
		}
		return 0
	case wmTimer:
		if wParam == timerRefresh && a.settings.DockEnabled {
			a.refreshDock()
		}
		return 0
	case wmTrayCallback:
		if uint32(lParam) == wmRButtonUp || uint32(lParam) == 0x0204 /*WM_RBUTTONDOWN*/ {
			a.showTrayMenu()
		} else if uint32(lParam) == 0x0203 /*WM_LBUTTONDBLCLK*/ {
			a.openUI()
		}
		return 0
	case wmCommand:
		switch uint32(wParam & 0xFFFF) {
		case menuOpenUI:
			a.openUI()
		case menuRescue:
			a.rescueTaskbar()
		case menuAutostart:
			a.toggleAutostart()
		case menuExit:
			procPostQuitMessage.Call(0)
		}
		return 0
	case wmDisplayChg:
		if a.dockWnd != 0 {
			a.refreshDock()
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

func (a *app) rescueTaskbar() {
	applyTaskbarDecision(RescueDecision())
	a.rescued = true
	// Rescue also turns auto-hide off in settings so it stays found.
	a.settings.TaskbarMode = TaskbarAlwaysVisible.String()
	_ = SaveSettings(a.settingsPath, a.settings)
}

func (a *app) openUI() {
	candidates := []string{
		filepath.Join(filepath.Dir(a.exePath), "ui", "index.html"),
		filepath.Join(filepath.Dir(a.exePath), "..", "ui", "index.html"),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "ui", "index.html"))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if shellOpen(c) {
				return
			}
		}
	}
	messageBox(a.mainWnd,
		"没找到 ui/index.html。把 DeskBrain.exe 放到仓库根目录（与 ui 文件夹同级）再试。",
		"DeskBrain")
}

func (a *app) toggleAutostart() {
	a.settings.Autostart = !a.settings.Autostart
	if err := setAutostart(a.exePath, a.settings.Autostart); err != nil {
		a.settings.Autostart = !a.settings.Autostart
		messageBox(a.mainWnd, "开机自启设置失败："+err.Error(), "DeskBrain")
		return
	}
	_ = SaveSettings(a.settingsPath, a.settings)
}

// ---- Tray ----

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type notifyIconData struct {
	Size            uint32
	Hwnd            hwnd
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        guid
	BalloonIcon     uintptr
}

const (
	nimAdd     = 0
	nimDelete  = 2
	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
)

func (a *app) trayData() notifyIconData {
	d := notifyIconData{
		Hwnd:            a.mainWnd,
		ID:              1,
		Flags:           nifMessage | nifIcon | nifTip,
		CallbackMessage: wmTrayCallback,
		Icon:            loadStockIcon(),
	}
	d.Size = uint32(unsafe.Sizeof(d))
	copy(d.Tip[:], utf16Slice("DeskBrain"))
	return d
}

func (a *app) addTray() {
	d := a.trayData()
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
	a.trayAdded = r != 0
}

func (a *app) removeTray() {
	if !a.trayAdded {
		return
	}
	d := a.trayData()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
	a.trayAdded = false
}

const (
	mfString    = 0x0000
	mfSeparator = 0x0800
	mfChecked   = 0x0008
	tpmRightBtn = 0x0002
)

func (a *app) showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendItem := func(flags, id uintptr, text string) {
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16(text))))
	}
	appendItem(mfString, menuOpenUI, "打开 DeskBrain 界面")
	appendItem(mfString, menuRescue, "找回任务栏 (Ctrl+Alt+T)")
	autoFlags := uintptr(mfString)
	if a.settings.Autostart {
		autoFlags |= mfChecked
	}
	appendItem(autoFlags, menuAutostart, "开机自启")
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, menuExit, "退出 DeskBrain")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.mainWnd)
	procTrackPopupMenu.Call(menu, tpmRightBtn, uintptr(pt.X), uintptr(pt.Y),
		0, a.mainWnd, 0)
}
