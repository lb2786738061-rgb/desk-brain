//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Taskbar handling for 「只留 Dock（隐藏任务栏）」: hide primary +
// secondary taskbars, reserve Dock space in the work area, and always
// be able to put everything back (Ctrl+Alt+T rescue, exit, and the
// crash-recovery record restored on next start).

const (
	abmGetState = 0x00000004
	abmSetState = 0x0000000A

	absAutoHide    = 0x1
	absAlwaysOnTop = 0x2

	spiSetWorkArea = 0x002F
	dockReservePx  = dockHeight + dockMargin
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

func secondaryTaskbars() []hwnd {
	var out []hwnd
	class := utf16("Shell_SecondaryTrayWnd")
	var prev hwnd
	for {
		h, _, _ := procFindWindowExW.Call(0, prev,
			uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			break
		}
		out = append(out, h)
		prev = h
	}
	return out
}

func taskbarState() uintptr {
	bar := appBarData{Hwnd: taskbarHwnd()}
	bar.Size = uint32(unsafe.Sizeof(bar))
	r, _, _ := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&bar)))
	return r
}

func setTaskbarState(state uintptr) {
	if taskbarState() == state {
		return // no change: don't poke Explorer for nothing
	}
	bar := appBarData{Hwnd: taskbarHwnd(), LParam: state}
	bar.Size = uint32(unsafe.Sizeof(bar))
	procSHAppBarMessage.Call(abmSetState, uintptr(unsafe.Pointer(&bar)))
}

func ensureTaskbarsVisible() {
	if h := taskbarHwnd(); h != 0 && !isVisible(h) {
		showWindow(h, swShow)
	}
	for _, h := range secondaryTaskbars() {
		if !isVisible(h) {
			showWindow(h, swShow)
		}
	}
}

func hideTaskbars() {
	if h := taskbarHwnd(); h != 0 && isVisible(h) {
		showWindow(h, swHide)
	}
	for _, h := range secondaryTaskbars() {
		if isVisible(h) {
			showWindow(h, swHide)
		}
	}
}

func taskbarVisible() bool {
	h := taskbarHwnd()
	return h != 0 && isVisible(h)
}

func taskbarHeight() int32 {
	h := taskbarHwnd()
	if h == 0 {
		return 48
	}
	var r rect
	procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if r.H() <= 0 {
		return 48
	}
	return r.H()
}

func getWorkAreaRect() WorkAreaRect {
	r := workArea()
	return WorkAreaRect{r.Left, r.Top, r.Right, r.Bottom}
}

func setWorkAreaRect(w WorkAreaRect) {
	if getWorkAreaRect().Equal(w) {
		return // already there: SPI_SETWORKAREA broadcasts WM_SETTINGCHANGE
		// and every maximized window re-layouts; repeating it = screen jitter
	}
	r := rect{w.Left, w.Top, w.Right, w.Bottom}
	procSystemParametersInfoW.Call(spiSetWorkArea, 0,
		uintptr(unsafe.Pointer(&r)), spifSendChange) // broadcast only, not persisted
}

// restoreWorkArea puts back the work area captured before we hid the
// taskbar. If that area was the full screen (taskbar was auto-hiding)
// but the taskbar is now shown for good, reserve its height instead,
// so maximized windows don't slide underneath it.
func restoreWorkArea(orig WorkAreaRect, taskbarShown bool) {
	sw, sh := screenSize()
	if orig.Right <= orig.Left || orig.Bottom <= orig.Top {
		orig = WorkAreaRect{0, 0, sw, sh}
	}
	if taskbarShown && orig.Left <= 0 && orig.Top <= 0 &&
		orig.Right >= sw && orig.Bottom >= sh {
		orig.Bottom = sh - taskbarHeight()
	}
	setWorkAreaRect(orig)
}

func applyTaskbarDecision(d TaskbarDecision) {
	// Clear native auto-hide first: a hidden taskbar that also
	// auto-hides can pop back on edge hover and fight the Dock.
	if d.ClearAutoHide {
		setTaskbarState((taskbarState() &^ absAutoHide) | absAlwaysOnTop)
	}
	if d.HideTaskbar {
		hideTaskbars()
	}
	if d.EnsureVisible {
		ensureTaskbarsVisible()
	}
}

// ---- App-level Dock-only orchestration ----

// recoverTaskbarIfNeeded runs first at startup: if a previous run
// crashed/killed while the taskbar was hidden, restore taskbar and
// work area from the recovery record before applying settings again.
func (a *app) recoverTaskbarIfNeeded() {
	rec, ok := LoadTaskbarRecovery(a.recoveryPath)
	if !ok {
		return
	}
	ensureTaskbarsVisible()
	setTaskbarState(rec.OrigAppBar)
	restoreWorkArea(rec.WorkArea, rec.OrigAppBar&absAutoHide == 0)
	ClearTaskbarRecovery(a.recoveryPath)
}

// applyDockOnly applies the current DockOnly setting ONCE (startup or
// the user flipping the option). It is idempotent: calling it while
// already applied does nothing. There is deliberately NO periodic
// re-enforcement — the old 1s enforce loop fought Explorer over the
// work area (Explorer resets it when the taskbar is hidden, we set it
// back with a WM_SETTINGCHANGE broadcast, maximized windows resized,
// repeat) and the whole screen jittered. Stability wins: if the
// system resurrects the taskbar (Win key, notification), we leave it
// alone; only an Explorer restart (TaskbarCreated) reapplies, once.
func (a *app) applyDockOnly() {
	if a.settings.DockOnlyEnabled() && a.settings.DockEnabled {
		if a.taskbarHiddenByUs {
			return // already applied: no re-hide, no re-broadcast
		}
		a.origAppBar = taskbarState()
		a.origWorkArea = getWorkAreaRect()
		_ = SaveTaskbarRecovery(a.recoveryPath, TaskbarRecovery{
			Active: true, OrigAppBar: a.origAppBar,
			WorkArea: a.origWorkArea,
		})
		applyTaskbarDecision(DecideTaskbar(TaskbarDockOnly, true))
		sw, sh := screenSize()
		setWorkAreaRect(DockWorkArea(sw, sh, dockReservePx))
		a.taskbarHiddenByUs = true
		return
	}
	a.restoreTaskbar(false, false)
}

// reapplyDockOnlyOnce handles an Explorer restart (TaskbarCreated):
// the new taskbar window is visible again and the work area may have
// been reset, so hide + reserve exactly once. setWorkAreaRect and
// hideTaskbars are both no-ops when already in the desired state, so
// this can never turn into a broadcast loop.
func (a *app) reapplyDockOnlyOnce() {
	if !a.taskbarHiddenByUs || !a.settings.DockOnlyEnabled() ||
		!a.settings.DockEnabled {
		return
	}
	applyTaskbarDecision(DecideTaskbar(TaskbarDockOnly, true))
	sw, sh := screenSize()
	setWorkAreaRect(DockWorkArea(sw, sh, dockReservePx))
}

// restoreTaskbar shows the taskbar and restores the work area,
// clearing the recovery record. With restoreOrigAppBar (exit), the
// exact pre-DeskBrain appbar state goes back; without it (rescue /
// toggle off) native auto-hide is cleared so both rows really show.
// Unless force (explicit rescue), it is a no-op when we never hid
// anything, so startup/exit never poke Explorer unnecessarily.
func (a *app) restoreTaskbar(restoreOrigAppBar, force bool) {
	wasHidden := a.taskbarHiddenByUs
	if !wasHidden && !force {
		return
	}
	ensureTaskbarsVisible()
	if restoreOrigAppBar {
		setTaskbarState(a.origAppBar)
	} else {
		setTaskbarState((taskbarState() &^ absAutoHide) | absAlwaysOnTop)
	}
	if wasHidden {
		shown := !restoreOrigAppBar || a.origAppBar&absAutoHide == 0
		restoreWorkArea(a.origWorkArea, shown)
	}
	a.taskbarHiddenByUs = false
	ClearTaskbarRecovery(a.recoveryPath)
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
