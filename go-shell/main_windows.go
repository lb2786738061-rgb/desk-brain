//go:build windows

package main

import (
	"fmt"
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
	hotkeyWallpaper = 4 // Ctrl+Alt+W
	hotkeyQuit      = 5 // Ctrl+Alt+Q
	hotkeySettings  = 6 // Ctrl+Alt+S
	timerRefresh    = 1
	timerDock       = 2 // 100ms: Dock auto-hide polling/animation
	timerDisplay    = 3 // one-shot, debounced WM_DISPLAYCHANGE settle

	menuOpenUI           = 1001
	menuRescue           = 1002
	menuAutostart        = 1003
	menuExit             = 1004
	menuOrganizer        = 1005
	menuHideIcons        = 1006
	menuDockAutoHide     = 1007
	menuDockOnly         = 1008
	menuNextWallpaper    = 1009
	menuRestoreWallpaper = 1010
	menuSettings         = 1011
	menuLaunchpad        = 1012
	menuIsland           = 1013
	menuWallpaperBase    = 1100 // + style index
	menuDynWallBase      = 1200 // + scene index
	menuDynWallOff       = 1210
)

type app struct {
	settings     Settings
	settingsPath string
	exePath      string

	mainWnd           hwnd // hidden: tray + hotkeys + timer
	dockWnd           hwnd
	launchWnd         hwnd
	settingsWnd       hwnd
	settingsHover     int
	trayAdded         bool
	trayIcon          uintptr // self-drawn bright icon (stock one was invisible in overflow)
	origAppBar        uintptr // taskbar state before we hid it, restored on exit
	origWorkArea      WorkAreaRect
	recoveryPath      string // crash-recovery record next to settings.json
	taskbarHiddenByUs bool
	taskbarCreatedMsg uint32 // registered "TaskbarCreated" (Explorer restart)
	rescued           bool
	dockSig           string // last painted Dock signature (skip repaint if same)
	settingsSig       string // last settings-window state (skip repaint if same)
	dockEdgeTicks     int    // consecutive 100ms polls at the bottom edge
	dockItems         []DockItem
	dockWindows       map[string]hwnd // item key -> representative window
	iconCache         map[string]uintptr
	hoverIndex        int
	launchShown       bool

	// Dock auto-hide state.
	dockReveal       float64 // 1 = fully shown, 0 = hidden strip only
	dockMouseIn      bool
	dockLastInsideMs int64
	dockRect         rect
	dockStripRect    rect
	menuOpen         bool

	settingsScroll int32  // settings window scroll offset (px)
	activeProfile  string // last applied profile id (this session)
	backupImported bool   // imported backup on disk: don't overwrite on exit

	wallpaperBusy int32 // atomic: a wallpaper PNG is being generated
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
		recoveryPath: filepath.Join(filepath.Dir(settingsPath),
			"taskbar-recovery.json"),
		exePath:     exe,
		dockWindows: map[string]hwnd{},
		iconCache:   map[string]uintptr{},
		hoverIndex:  -1,
		dockReveal:  1, // start visible so it is discoverable, then auto-hide
	}
	theApp = a

	// Crash safety first: if a previous run died with the taskbar
	// hidden, restore taskbar + work area before anything else, then
	// re-apply the current setting below (Dock-only default ON).
	a.recoverTaskbarIfNeeded()
	a.origAppBar = taskbarState()
	a.origWorkArea = getWorkAreaRect()

	wndProc := sharedWndProc()
	if !registerClass("DeskBrainMain", wndProc, 0) {
		return
	}
	a.mainWnd = createWindow(wsExToolWindow, wsPopup, "DeskBrainMain", "DeskBrain",
		0, 0, 0, 0)
	if a.mainWnd == 0 {
		return
	}

	// Remember the pre-DeskBrain wallpaper once, before anything
	// changes it, so 「恢复原壁纸」 always works. We never change the
	// wallpaper at startup ourselves.
	// Explorer restart broadcasts this; it is the ONLY re-apply trigger
	// for Dock-only (no polling — polling fought Explorer and jittered).
	if r, _, _ := procRegisterWindowMessageW.Call(
		uintptr(unsafe.Pointer(utf16("TaskbarCreated")))); r != 0 {
		a.taskbarCreatedMsg = uint32(r)
	}

	a.recordOriginalWallpaper()

	a.addTray()
	a.showTrayHintOnce()
	procRegisterHotKey.Call(a.mainWnd, hotkeyRescue, modControl|modAlt|modNoRepeat, 'T')
	procRegisterHotKey.Call(a.mainWnd, hotkeyLaunchpad, modControl|modAlt|modNoRepeat, 'L')
	procRegisterHotKey.Call(a.mainWnd, hotkeyHideIcons, modControl|modAlt|modNoRepeat, 'H')
	procRegisterHotKey.Call(a.mainWnd, hotkeyWallpaper, modControl|modAlt|modNoRepeat, 'W')
	procRegisterHotKey.Call(a.mainWnd, hotkeyQuit, modControl|modAlt|modNoRepeat, 'Q')
	procRegisterHotKey.Call(a.mainWnd, hotkeySettings, modControl|modAlt|modNoRepeat, 'S')
	procSetTimer.Call(a.mainWnd, timerRefresh, 1000, 0)
	procSetTimer.Call(a.mainWnd, timerDock, 100, 0)
	a.dockLastInsideMs = tickMs()

	// 只留一排：hide the Windows taskbar (default), Dock贴屏幕底部.
	// Rescue is Ctrl+Alt+T; exit and crash recovery restore it.
	a.applyDockOnly()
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

	// Desktop widgets + Dynamic Island, then resume last session's
	// dynamic wallpaper scene if one was left on.
	InitWidgets()
	a.restoreDynWallOnStartup()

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

// quit is the one exit path (tray menu, Dock right-click menu, Dock
// power button, Ctrl+Alt+Q): everything restored in shutdown().
func (a *app) quit() {
	procPostQuitMessage.Call(0)
}

func (a *app) shutdown() {
	procKillTimer.Call(a.mainWnd, timerRefresh)
	procKillTimer.Call(a.mainWnd, timerDock)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyRescue)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyLaunchpad)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyHideIcons)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyWallpaper)
	procUnregisterHotKey.Call(a.mainWnd, hotkeyQuit)
	procUnregisterHotKey.Call(a.mainWnd, hotkeySettings)
	// Stop the dynamic wallpaper and widgets before any window is
	// destroyed; the remembered scene survives for next launch.
	a.stopDynWallForShutdown()
	ShutdownWidgets()
	a.destroyFences()
	// Never leave the desktop icons hidden after we exit.
	setDesktopIconsVisible(true)
	// Dock / launchpad windows disappear cleanly.
	if a.dockWnd != 0 {
		procDestroyWindow.Call(a.dockWnd)
		a.dockWnd = 0
	}
	if a.launchWnd != 0 {
		procDestroyWindow.Call(a.launchWnd)
		a.launchWnd = 0
	}
	if a.settingsWnd != 0 {
		procDestroyWindow.Call(a.settingsWnd)
		a.settingsWnd = 0
	}
	a.removeTray()
	if a.trayIcon != 0 {
		procDestroyIcon.Call(a.trayIcon)
		a.trayIcon = 0
	}
	// Restore taskbar + work area to how we found them; never leave
	// the taskbar hidden after we exit.
	a.restoreTaskbar(true, false)
	if !a.backupImported {
		_ = SaveSettings(a.settingsPath, a.settings)
	}
}

func mainWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch {
	case h == a.dockWnd:
		return dockWndProc(h, message, wParam, lParam)
	case h == a.launchWnd:
		return launchpadWndProc(h, message, wParam, lParam)
	case a.settingsWnd != 0 && h == a.settingsWnd:
		return settingsWndProc(h, message, wParam, lParam)
	case a.fenceByWnd[h] != nil:
		return fenceWndProc(h, message, wParam, lParam)
	}
	if a.taskbarCreatedMsg != 0 && message == a.taskbarCreatedMsg {
		// Explorer restarted: tray icon is gone, taskbar is back.
		// Re-add tray and re-apply Dock-only exactly once.
		a.trayAdded = false
		a.addTray()
		a.reapplyDockOnlyOnce()
		a.dockSig = "" // force one Dock repaint at the (possibly new) anchor
		a.refreshDock()
		return 0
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
		case hotkeyWallpaper:
			a.nextWallpaper()
		case hotkeyQuit:
			a.quit()
		case hotkeySettings:
			a.openSettings()
		}
		return 0
	case wmTimer:
		if wParam == timerDock {
			a.updateDockVisibility()
			return 0
		}
		if wParam == timerDisplay {
			// Display change settled (debounced): one guarded re-apply.
			procKillTimer.Call(a.mainWnd, timerDisplay)
			a.reapplyDockOnlyOnce()
			a.dockSig = ""
			if a.settings.DockEnabled {
				a.refreshDock()
			}
			return 0
		}
		if wParam == timerRefresh {
			// NOTE: no taskbar/work-area enforcement here. The old 1s
			// re-hide + SPI_SETWORKAREA broadcast fought Explorer and
			// jittered the whole screen; Dock-only is applied once.
			if a.settings.DockEnabled {
				a.refreshDock() // repaint only if the signature changed
			}
			a.tickCount++
			if a.settingsWnd != 0 && isVisible(a.settingsWnd) {
				if sig := a.settingsSignature(); sig != a.settingsSig {
					a.settingsSig = sig
					a.invalidateSettings() // sync switches, only on change
				}
			}
			if a.tickCount%5 == 0 {
				a.refreshOrganizer() // rebuild only if desktop identity changed
			}
		}
		return 0
	case wmTrayCallback:
		// NOTIFYICON_VERSION_4 packs the mouse message in LOWORD.
		// Left click opens the menu too: brain couldn't find the
		// right-click-only entry, so both buttons now work.
		switch uint32(lParam & 0xFFFF) {
		case wmRButtonUp, wmLButtonUp:
			a.showTrayMenu()
		case wmLButtonDbl:
			a.openSettings()
		}
		return 0
	case wmCommand:
		if id := uint32(wParam & 0xFFFF); id >= menuWallpaperBase &&
			id < menuWallpaperBase+uint32(len(WallpaperStyles)) {
			a.applyWallpaperStyle(int(id - menuWallpaperBase))
			return 0
		}
		if id := uint32(wParam & 0xFFFF); id >= menuDynWallBase &&
			id < menuDynWallBase+uint32(len(DynSceneList())) {
			a.startDynWallScene(DynSceneList()[id-menuDynWallBase].ID)
			return 0
		}
		switch uint32(wParam & 0xFFFF) {
		case menuSettings:
			a.openSettings()
		case menuLaunchpad:
			a.toggleLaunchpad()
		case menuIsland:
			ToggleIsland()
			a.invalidateSettings()
		case menuDynWallOff:
			a.stopDynWall()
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
		case menuDockOnly:
			a.toggleDockOnly()
		case menuNextWallpaper:
			a.nextWallpaper()
		case menuRestoreWallpaper:
			a.restoreOriginalWallpaper()
		case menuAutostart:
			a.toggleAutostart()
		case menuExit:
			a.quit()
		}
		return 0
	case wmDisplayChg:
		// A display change fires a burst of these; settle for 600ms,
		// then re-apply once (guarded no-ops if nothing actually moved).
		procKillTimer.Call(a.mainWnd, timerDisplay)
		procSetTimer.Call(a.mainWnd, timerDisplay, 600, 0)
		return 0
	case wmEndSession:
		// Logging off / shutting down: put the taskbar back now.
		a.restoreTaskbar(true, false)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

// rescueTaskbar (Ctrl+Alt+T / menu / settings): taskbar back at
// once, work area restored, and Dock-only turned off in settings so
// it stays found.
func (a *app) rescueTaskbar() {
	off := false
	a.settings.DockOnly = &off
	a.restoreTaskbar(false, true) // explicit rescue: always act
	a.rescued = true
	_ = SaveSettings(a.settingsPath, a.settings)
	a.dockReveal = 1
	a.dockLastInsideMs = tickMs()
	a.refreshDock()
	a.invalidateSettings()
}

// settingsSignature fingerprints what the settings window paints, so
// the 1s sync tick repaints only when a switch actually changed
// (tray/hotkey) instead of invalidating every second.
func (a *app) settingsSignature() string {
	s := a.settings
	widgets := ""
	for _, id := range DesktopWidgetIDs() {
		if WidgetEnabled(id) {
			widgets += "1"
		} else {
			widgets += "0"
		}
	}
	return fmt.Sprintf("%t|%t|%t|%t|%t|%t|%s|%s|%t|%s|%s|%s",
		s.OrganizerEnabled, s.DesktopIconsHidden,
		s.DockAutoHideEnabled(), s.DockOnlyEnabled(),
		s.Autostart, a.taskbarHiddenByUs, s.WallpaperStyle,
		CurrentTheme().ID, IslandEnabled(), widgets,
		DynWallRunning(), a.activeProfile)
}

func (a *app) openUI() {
	// The UI is embedded in the exe; release it next to the settings file
	// (%APPDATA%/DeskBrain/ui) and open it in the default browser. The exe
	// works standalone wherever it sits — never ask the user to move files.
	destDir := filepath.Join(filepath.Dir(a.settingsPath), "ui")
	index, err := extractEmbeddedUI(destDir)
	if err == nil && shellOpen(index) {
		return
	}
	messageBox(a.mainWnd,
		"界面没能打开，但 Dock 和托盘不受影响，可以稍后再试一次。",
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
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifInfo       = 0x10
	niifInfo      = 0x01
)

type iconInfo struct {
	IsIcon   int32
	XHotspot uint32
	YHotspot uint32
	MaskBmp  uintptr
	ColorBmp uintptr
}

// makeTrayIcon draws a bright 32x32 DeskBrain icon (teal->purple
// gradient disc, white "D"). The previous stock IDI_APPLICATION icon
// was indistinguishable in the tray overflow, which is why the exit
// entry couldn't be found.
func makeTrayIcon() uintptr {
	const n = 32
	screenDC, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screenDC)
	var bits unsafe.Pointer
	bi := bitmapInfoHeader{Width: n, Height: -n, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	colorBmp, _, _ := procCreateDIBSection.Call(screenDC,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if colorBmp == 0 {
		return 0
	}
	pixels := unsafe.Slice((*uint32)(bits), n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)/n, float64(y)/n
			dx, dy := fx-0.5, fy-0.5
			if dx*dx+dy*dy > 0.24 { // outside the disc: transparent
				continue
			}
			// Diagonal gradient teal -> purple (BGRA in memory).
			t := (fx + fy) / 2
			r := uint32(20 + 130*t)
			g := uint32(200 - 110*t)
			b := uint32(190 + 60*t)
			// White "D": vertical bar + bowl.
			inBar := fx > 0.36 && fx < 0.46 && fy > 0.28 && fy < 0.72
			bowl := fx >= 0.46 && fx < 0.68 && fy > 0.28 && fy < 0.72 &&
				(fy < 0.38 || fy > 0.62 || fx > 0.58)
			if inBar || bowl {
				r, g, b = 255, 255, 255
			}
			pixels[y*n+x] = 255<<24 | r<<16 | g<<8 | b
		}
	}
	maskBmp, _, _ := procCreateBitmap.Call(n, n, 1, 1, 0)
	info := iconInfo{IsIcon: 1, MaskBmp: maskBmp, ColorBmp: colorBmp}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	procDeleteObject.Call(colorBmp)
	procDeleteObject.Call(maskBmp)
	return icon
}

func (a *app) trayData() notifyIconData {
	if a.trayIcon == 0 {
		a.trayIcon = makeTrayIcon()
	}
	icon := a.trayIcon
	if icon == 0 {
		icon = loadStockIcon()
	}
	d := notifyIconData{
		Hwnd:            a.mainWnd,
		ID:              1,
		Flags:           nifMessage | nifIcon | nifTip,
		CallbackMessage: wmTrayCallback,
		Icon:            icon,
	}
	d.Size = uint32(unsafe.Sizeof(d))
	copy(d.Tip[:], utf16Slice("DeskBrain v"+appVersion+"（双击：设置）"))
	return d
}

func (a *app) addTray() {
	d := a.trayData()
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
	a.trayAdded = r != 0
	if a.trayAdded {
		d.Version = 4 // NOTIFYICON_VERSION_4
		procShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&d)))
	}
}

// showTrayHintOnce pops a one-time balloon so the tray icon (which may
// sit in the overflow area) is discoverable: it names the two things
// brain was looking for — wallpaper and exit.
func (a *app) showTrayHintOnce() {
	if !a.trayAdded || a.settings.TrayHintShown {
		return
	}
	d := a.trayData()
	d.Flags |= nifInfo
	d.InfoFlags = niifInfo
	copy(d.InfoTitle[:], utf16Slice("DeskBrain 已启动"))
	copy(d.Info[:], utf16Slice(
		"只留 Dock 一排，任务栏已隐藏。Dock 右键：设置、换壁纸、退出。\n"+
			"Ctrl+Alt+T 找回任务栏，Ctrl+Alt+S 设置，Ctrl+Alt+Q 退出。"))
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
	a.settings.TrayHintShown = true
	_ = SaveSettings(a.settingsPath, a.settings)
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
	mfPopup     = 0x0010
	mfDefault   = 0x1000 // bold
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
	appendItem(mfString|mfDefault, menuSettings, "设置 (Ctrl+Alt+S)")
	appendItem(mfString, menuLaunchpad, "启动台 (Ctrl+Alt+L)")
	islandFlags := uintptr(mfString)
	if IslandEnabled() {
		islandFlags |= mfChecked
	}
	appendItem(islandFlags, menuIsland, "灵动岛")
	appendItem(mfString, menuOpenUI, "界面预览")
	appendItem(mfString, menuNextWallpaper, "换一张壁纸 (Ctrl+Alt+W)")
	// Wallpaper style submenu; current style is check-marked.
	if sub, _, _ := procCreatePopupMenu.Call(); sub != 0 {
		cur := WallpaperIndex(a.settings.WallpaperStyle)
		for i, s := range WallpaperStyles {
			flags := uintptr(mfString)
			if i == cur {
				flags |= mfChecked
			}
			procAppendMenuW.Call(sub, flags, uintptr(menuWallpaperBase+i),
				uintptr(unsafe.Pointer(utf16(s.Name))))
		}
		procAppendMenuW.Call(sub, mfSeparator, 0, 0)
		procAppendMenuW.Call(sub, mfString, menuRestoreWallpaper,
			uintptr(unsafe.Pointer(utf16("恢复原壁纸"))))
		appendItem(mfPopup, sub, "壁纸风格")
		// Submenu ownership passes to the parent menu on destroy.
	}
	// Dynamic wallpaper submenu; running scene (or 关闭） checked.
	if sub, _, _ := procCreatePopupMenu.Call(); sub != 0 {
		running := DynWallRunning()
		for i, sc := range DynSceneList() {
			flags := uintptr(mfString)
			if sc.ID == running {
				flags |= mfChecked
			}
			procAppendMenuW.Call(sub, flags, uintptr(menuDynWallBase+i),
				uintptr(unsafe.Pointer(utf16(sc.Name))))
		}
		procAppendMenuW.Call(sub, mfSeparator, 0, 0)
		offFlags := uintptr(mfString)
		if running == "" {
			offFlags |= mfChecked
		}
		procAppendMenuW.Call(sub, offFlags, menuDynWallOff,
			uintptr(unsafe.Pointer(utf16("关闭"))))
		appendItem(mfPopup, sub, "动态壁纸")
	}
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
	dockOnlyFlags := uintptr(mfString)
	if a.settings.DockOnlyEnabled() {
		dockOnlyFlags |= mfChecked
	}
	appendItem(dockOnlyFlags, menuDockOnly, "只留 Dock（隐藏任务栏）")
	autoFlags := uintptr(mfString)
	if a.settings.Autostart {
		autoFlags |= mfChecked
	}
	appendItem(autoFlags, menuAutostart, "开机自启")
	appendItem(mfSeparator, 0, "")
	// Exit is bold and last, in both the tray menu and the Dock
	// right-click menu (same menu), plus Ctrl+Alt+Q and the Dock
	// power button.
	appendItem(mfString|mfDefault, menuExit, "退出 DeskBrain (Ctrl+Alt+Q)")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	a.menuOpen = true
	defer func() { a.menuOpen = false }()
	procSetForegroundWindow.Call(a.mainWnd)
	procTrackPopupMenu.Call(menu, tpmRightBtn, uintptr(pt.X), uintptr(pt.Y),
		0, a.mainWnd, 0)
	// Known tray-menu quirk: without a following WM_NULL the menu can
	// refuse to dismiss / swallow the next click.
	procPostMessageW.Call(a.mainWnd, 0, 0, 0)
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
	// Debounce the bottom-edge reveal: require the cursor to sit on
	// the edge for two consecutive 100ms polls before it counts, so a
	// cursor skimming/jittering along the edge can't flap the Dock
	// in and out. Hovering the Dock/strip itself stays instant.
	if atEdge && !mouseIn {
		a.dockEdgeTicks++
		if a.dockEdgeTicks < 2 {
			atEdge = false
		}
	} else {
		a.dockEdgeTicks = 0
	}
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

// toggleDockOnly flips 「只留 Dock（隐藏任务栏）」. On (the default):
// taskbar hidden, work area reserves the Dock strip, Dock贴底.
// Off: taskbar and work area restored, both rows show. Ctrl+Alt+T
// rescue forces it off. The old native taskbar auto-hide option is
// merged into this one so the two can't fight.
func (a *app) toggleDockOnly() {
	v := !a.settings.DockOnlyEnabled()
	a.settings.DockOnly = &v
	_ = SaveSettings(a.settingsPath, a.settings)
	a.applyDockOnly()
	a.dockLastInsideMs = tickMs()
	a.dockReveal = 1
	a.refreshDock() // anchor changed: bottom edge vs above taskbar
	a.invalidateSettings()
}
