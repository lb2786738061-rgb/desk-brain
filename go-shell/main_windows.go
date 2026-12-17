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
	hotkeyHideIcons = 3 // Ctrl+Alt+H
	timerRefresh    = 1
	timerDock       = 2 // 100ms: Dock auto-hide polling/animation

	menuOpenUI          = 1001
	menuRescue          = 1002
	menuAutostart       = 1003
	menuExit            = 1004
	menuOrganizer       = 1005
	menuHideIcons       = 1006
	menuDockAutoHide    = 1007
	menuTaskbarAutoHide = 1008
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

	// Dock auto-hide state.
	dockReveal       float64 // 1 = fully shown, 0 = hidden strip only
	dockMouseIn      bool
	dockLastInsideMs int64
	dockRect         rect
	dockStripRect    rect
	menuOpen         bool

	fences        []*fence
	fenceByWnd    map[hwnd]*fence
	fileIconCache map[string]uintptr
	desktopSig    string
	tickCount     int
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
		dockReveal:   1, // start visible so it is discoverable, then auto-hide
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
	procRegisterHotKey.Call(a.mainWnd, hotkeyHideIcons, modControl|modAlt|modNoRepeat, 'H')
	procSetTimer.Call(a.mainWnd, timerRefresh, 1000, 0)
	procSetTimer.Call(a.mainWnd, timerDock, 100, 0)
	a.dockLastInsideMs = tickMs()

	if a.settings.DockEnabled {
		a.createDock()
		a.refreshDock()
	}
	// Restore last desktop state. Defaults are off, so a first run never
	// hides the user's icons unasked.
	if a.settings.OrganizerEnabled {
		a.rebuildFences(true)
	}
	a.applyDesktopVisibility()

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
	procKillTimer.Call(a.mainWnd, timerDock)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyRescue)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyLaunchpad)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyHideIcons)
	a.destroyFences()
	// Never leave the desktop icons hidden after we exit.
	setDesktopIconsVisible(true)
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
	case a.fenceByWnd[h] != nil:
		return fenceWndProc(h, message, wParam, lParam)
	}
	switch message {
	case wmHotKey:
		switch wParam {
		case hotkeyRescue:
			a.rescueTaskbar()
		case hotkeyLaunchpad:
			a.toggleLaunchpad()
		case hotkeyHideIcons:
			a.toggleDesktopIcons()
		}
		return 0
	case wmTimer:
		if wParam == timerDock {
			a.updateDockVisibility()
			return 0
		}
		if wParam == timerRefresh {
			if a.settings.DockEnabled {
				a.refreshDock()
			}
			a.tickCount++
			if a.tickCount%5 == 0 {
				a.refreshOrganizer()
			}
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
		case menuOrganizer:
			a.toggleOrganizer()
		case menuHideIcons:
			a.toggleDesktopIcons()
		case menuDockAutoHide:
			a.toggleDockAutoHide()
		case menuTaskbarAutoHide:
			a.toggleTaskbarAutoHide()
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
	orgFlags := uintptr(mfString)
	if a.settings.OrganizerEnabled {
		orgFlags |= mfChecked
	}
	appendItem(orgFlags, menuOrganizer, "桌面整理（分区）")
	hideFlags := uintptr(mfString)
	if a.settings.DesktopIconsHidden || a.settings.OrganizerEnabled {
		hideFlags |= mfChecked
	}
	appendItem(hideFlags, menuHideIcons, "隐藏桌面图标 (Ctrl+Alt+H)")
	dockHideFlags := uintptr(mfString)
	if a.settings.DockAutoHideEnabled() {
		dockHideFlags |= mfChecked
	}
	appendItem(dockHideFlags, menuDockAutoHide, "Dock 自动隐藏（移到底部唤出）")
	tbHideFlags := uintptr(mfString)
	if a.settings.Mode() == TaskbarAutoHideNative {
		tbHideFlags |= mfChecked
	}
	appendItem(tbHideFlags, menuTaskbarAutoHide, "任务栏自动隐藏（边缘唤出）")
	autoFlags := uintptr(mfString)
	if a.settings.Autostart {
		autoFlags |= mfChecked
	}
	appendItem(autoFlags, menuAutostart, "开机自启")
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, menuExit, "退出 DeskBrain")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	a.menuOpen = true
	defer func() { a.menuOpen = false }()
	procSetForegroundWindow.Call(a.mainWnd)
	procTrackPopupMenu.Call(menu, tpmRightBtn, uintptr(pt.X), uintptr(pt.Y),
		0, a.mainWnd, 0)
}

// ---- Dock auto-hide ----

func pointIn(pt point, r rect, grow int32) bool {
	return pt.X >= r.Left-grow && pt.X <= r.Right+grow &&
		pt.Y >= r.Top-grow && pt.Y <= r.Bottom+grow
}

// isFullscreenForeground: foreground window covers the whole primary
// screen (games/video). Maximized windows only cover the work area and
// the desktop/shell windows are excluded, so neither counts.
func (a *app) isFullscreenForeground() bool {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 || fg == a.dockWnd || fg == a.mainWnd || isIconic(fg) {
		return false
	}
	switch className(fg) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}
	var r rect
	procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&r)))
	sw, sh := screenSize()
	return r.Left <= 0 && r.Top <= 0 && r.Right >= sw && r.Bottom >= sh
}

// updateDockVisibility runs every 100ms: decides shown/hidden from the
// cursor position and animates the slide. The Dock floats above the
// taskbar (work-area bottom), never overlapping it; revealing happens
// at the bottom screen edge or by hovering the hidden strip.
func (a *app) updateDockVisibility() {
	if a.dockWnd == 0 || !a.settings.DockEnabled {
		return
	}
	pt := cursorPos()
	wa := workArea()
	_, sh := screenSize()
	mouseIn := pointIn(pt, a.dockRect, 8) || pointIn(pt, a.dockStripRect, 6)
	atEdge := pt.Y >= sh-2 ||
		(pt.Y >= wa.Bottom-2 && pt.X >= a.dockRect.Left-24 && pt.X <= a.dockRect.Right+24)
	now := tickMs()
	if mouseIn || atEdge {
		a.dockLastInsideMs = now
	}
	show := DockShouldShow(DockVisibilityInput{
		AutoHideEnabled:   a.settings.DockAutoHideEnabled(),
		MouseInDock:       mouseIn,
		MouseAtBottomEdge: atEdge,
		Fullscreen:        a.isFullscreenForeground(),
		MenuOpen:          a.menuOpen,
		MsSinceMouseLeft:  now - a.dockLastInsideMs,
	})
	target := 0.0
	if show {
		target = 1
	}
	if a.dockReveal == target {
		return
	}
	step := 0.34 // ~300ms slide
	if target > a.dockReveal {
		a.dockReveal += step
		if a.dockReveal > 1 {
			a.dockReveal = 1
		}
	} else {
		a.dockReveal -= step
		if a.dockReveal < 0 {
			a.dockReveal = 0
			a.hoverIndex = -1
		}
	}
	a.paintDock()
}

func (a *app) toggleDockAutoHide() {
	v := !a.settings.DockAutoHideEnabled()
	a.settings.DockAutoHide = &v
	if !v {
		a.dockReveal = 1 // turning auto-hide off brings it back at once
	}
	a.dockLastInsideMs = tickMs()
	_ = SaveSettings(a.settingsPath, a.settings)
	a.paintDock()
}

// toggleTaskbarAutoHide flips the native Windows taskbar auto-hide
// (ABS_AUTOHIDE, edge reveal). It is never fully hidden, and
// Ctrl+Alt+T rescue still turns it back off. Off by default: only
// brain's explicit menu choice enables it.
func (a *app) toggleTaskbarAutoHide() {
	if a.settings.Mode() == TaskbarAutoHideNative {
		a.settings.TaskbarMode = TaskbarAlwaysVisible.String()
	} else {
		a.settings.TaskbarMode = TaskbarAutoHideNative.String()
	}
	applyTaskbarDecision(DecideTaskbar(a.settings.Mode(), a.settings.DockEnabled))
	_ = SaveSettings(a.settingsPath, a.settings)
	a.dockLastInsideMs = tickMs()
	a.dockReveal = 1
	a.refreshDock() // work area changed: reposition above/at the edge
}
