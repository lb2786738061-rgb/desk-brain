//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Integration layer (v1.0.0): wires the launchpad / widgets / island /
// dynamic-wallpaper / theme / pack / backup / profiles modules into
// the shell's settings window, tray menu and Dock. Everything here
// only calls the modules' public entry points and the shell's
// existing toggle/set functions, and only when state actually
// differs — no polling, no repeated taskbar hiding or work-area
// broadcasts (that fought Explorer and jittered the screen).

const appVersion = "1.0.0"

// ---- Dynamic wallpaper ----

// restoreDynWallOnStartup resumes last session's scene, if any.
func (a *app) restoreDynWallOnStartup() {
	if scene := SavedDynWallScene(); scene != "" {
		if err := StartDynWall(scene); err != nil {
			// Non-fatal: the static wallpaper stays; tell the user
			// once instead of failing silently.
			messageBox(a.mainWnd, "动态壁纸恢复失败："+err.Error()+
				"\n可以在设置里重新选一个场景。", "DeskBrain")
		}
	}
}

// stopDynWallForShutdown stops the animation before windows are
// destroyed, but keeps the remembered scene: StopDynWall clears the
// saved choice (it means "user turned it off"), while a clean exit
// should resume the scene next launch.
func (a *app) stopDynWallForShutdown() {
	scene := DynWallRunning()
	StopDynWall()
	if scene != "" {
		saveDynWallScene(scene)
	}
}

// startDynWallScene is the settings/tray entry point: start (or
// switch) a scene, friendly error, settings chips re-sync.
func (a *app) startDynWallScene(id string) {
	if DynWallRunning() == id {
		return
	}
	if err := StartDynWall(id); err != nil {
		messageBox(a.mainWnd, "动态壁纸启动失败："+err.Error(), "DeskBrain")
	}
	a.invalidateSettings()
}

func (a *app) stopDynWall() {
	if DynWallRunning() == "" {
		return
	}
	StopDynWall()
	a.invalidateSettings()
}

// ---- Theme ----

// applyThemeByID switches theme and repaints Dock + settings with
// the new palette at once.
func (a *app) applyThemeByID(id string) {
	if CurrentTheme().ID == id {
		return
	}
	if err := SetTheme(id); err != nil {
		messageBox(a.mainWnd, "主题切换失败："+err.Error(), "DeskBrain")
		return
	}
	a.dockSig = "" // force one Dock repaint in the new colours
	a.paintDock()
	a.invalidateSettings()
}

// ---- Profiles （方案） ----

// applyProfile applies one built-in profile （日常/工作/游戏/极简） in
// one click. Every switch goes through the existing toggle/set
// functions and only when it differs from the target, so applying
// the current state again is a no-op and the taskbar/work area are
// touched at most once. Everything persists through those same
// functions (plus a final SaveSettings).
func (a *app) applyProfile(p Profile) {
	// Desktop icons field first (no apply yet) so the organizer
	// change below decides visibility once, with final values —
	// no icon flash either way.
	iconsChanged := a.settings.DesktopIconsHidden != p.DesktopIconsHidden
	if iconsChanged {
		a.settings.DesktopIconsHidden = p.DesktopIconsHidden
	}
	if a.settings.OrganizerEnabled != p.OrganizerEnabled {
		a.setOrganizer(p.OrganizerEnabled) // applies visibility + saves
	} else if iconsChanged {
		a.applyDesktopVisibility()
		_ = SaveSettings(a.settingsPath, a.settings)
	}
	if a.settings.DockAutoHideEnabled() != p.DockAutoHide {
		a.toggleDockAutoHide()
	}
	if a.settings.DockOnlyEnabled() != p.DockOnly {
		a.toggleDockOnly() // one guarded taskbar/work-area apply
	}
	if IslandEnabled() != p.DynamicIslandEnabled {
		SetIslandEnabled(p.DynamicIslandEnabled)
	}
	for _, id := range DesktopWidgetIDs() {
		if on := p.Widgets[id]; WidgetEnabled(id) != on {
			SetWidgetEnabled(id, on)
		}
	}
	a.applyThemeByID(p.ThemeID)
	if a.settings.WallpaperStyle != p.WallpaperStyleID {
		if idx := WallpaperIndex(p.WallpaperStyleID); idx >= 0 {
			a.applyWallpaperStyle(idx)
		}
	}
	a.activeProfile = p.ID
	_ = SaveSettings(a.settingsPath, a.settings)
	a.invalidateSettings()
}

// ---- Dock start / recycle buttons ----

const vkLWin = 0x5B

// openStartMenu taps the left Win key. Explorer shows the Start menu
// even while the taskbar is hidden (Dock-only), which is exactly
// when this button matters.
func openStartMenu() {
	procKeybdEvent.Call(vkLWin, 0, 0, 0)
	procKeybdEvent.Call(vkLWin, 0, keyEventFKeyUp, 0)
}

func openRecycleBin() {
	shellOpen("shell:RecycleBinFolder")
}

// ---- File dialogs (comdlg32) ----

var (
	comdlg32               = syscall.NewLazyDLL("comdlg32.dll")
	procGetSaveFileNameW   = comdlg32.NewProc("GetSaveFileNameW")
	procGetOpenFileNameW   = comdlg32.NewProc("GetOpenFileNameW")
	procCommDlgExtendedErr = comdlg32.NewProc("CommDlgExtendedError")
)

const (
	ofnOverwritePrompt = 0x00000002
	ofnHideReadOnly    = 0x00000004
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnExplorer        = 0x00080000
)

// openFileName mirrors OPENFILENAMEW (64-bit layout; Go inserts the
// same alignment padding as C).
type openFileName struct {
	StructSize    uint32
	Owner         hwnd
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

// utf16Filter encodes a dialog filter ("说明 (*.zip)\x00*.zip\x00…")
// which contains embedded NULs syscall.UTF16FromString rejects.
func utf16Filter(s string) []uint16 {
	out := make([]uint16, 0, len(s)+2)
	for _, r := range s {
		out = append(out, uint16(r))
	}
	return append(out, 0, 0)
}

func (a *app) dialogOwner() hwnd {
	if a.settingsWnd != 0 {
		return a.settingsWnd
	}
	return a.mainWnd
}

// pickSaveFile shows the save dialog; ok=false means the user
// cancelled (not an error worth a message box).
func (a *app) pickSaveFile(title, filter, defName, defExt string) (string, bool) {
	buf := make([]uint16, 1024)
	copy(buf, utf16Slice(defName))
	f := utf16Filter(filter)
	ofn := openFileName{
		Owner:       a.dialogOwner(),
		Filter:      &f[0],
		FilterIndex: 1,
		File:        &buf[0],
		MaxFile:     uint32(len(buf)),
		Title:       utf16(title),
		Flags:       ofnExplorer | ofnOverwritePrompt | ofnHideReadOnly | ofnNoChangeDir | ofnPathMustExist,
		DefExt:      utf16(defExt),
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return fromUTF16(buf), true
}

func (a *app) pickOpenFile(title, filter string) (string, bool) {
	buf := make([]uint16, 1024)
	f := utf16Filter(filter)
	ofn := openFileName{
		Owner:       a.dialogOwner(),
		Filter:      &f[0],
		FilterIndex: 1,
		File:        &buf[0],
		MaxFile:     uint32(len(buf)),
		Title:       utf16(title),
		Flags:       ofnExplorer | ofnHideReadOnly | ofnNoChangeDir | ofnPathMustExist | ofnFileMustExist,
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return fromUTF16(buf), true
}

const (
	backupFilter = "DeskBrain 备份 (*.zip)\x00*.zip\x00所有文件 (*.*)\x00*.*\x00"
	packFilter   = "DeskBrain 资源包 (*.dbpack)\x00*.dbpack\x00所有文件 (*.*)\x00*.*\x00"
)

// ---- Backup / pack actions (settings buttons) ----

func (a *app) exportBackupDialog() {
	name := fmt.Sprintf("DeskBrain-backup-%s.zip", time.Now().Format("20060102"))
	path, ok := a.pickSaveFile("导出备份", backupFilter, name, "zip")
	if !ok {
		return
	}
	path = ensureExt(path, "zip")
	if err := ExportBackup(path); err != nil {
		messageBox(a.dialogOwner(), "备份导出失败："+err.Error(), "DeskBrain")
		return
	}
	messageBox(a.dialogOwner(), "备份已导出到：\n"+path, "DeskBrain")
}

func (a *app) importBackupDialog() {
	path, ok := a.pickOpenFile("导入备份", backupFilter)
	if !ok {
		return
	}
	if err := ImportBackup(path); err != nil {
		messageBox(a.dialogOwner(), "备份导入失败："+err.Error()+
			"\n当前设置没有被改动。", "DeskBrain")
		return
	}
	// The imported files replace settings/widgets/theme on disk.
	// Restart applies them cleanly; flag it so shutdown does not
	// overwrite the imported settings.json with the in-memory copy.
	a.backupImported = true
	messageBox(a.dialogOwner(),
		"备份已导入。\n请退出 DeskBrain 后重新打开，导入的设置就会生效。",
		"DeskBrain")
}

func (a *app) exportPackDialog() {
	name := "DeskBrain-" + CurrentTheme().ID + ".dbpack"
	path, ok := a.pickSaveFile("导出资源包", packFilter, name, "dbpack")
	if !ok {
		return
	}
	path = ensureExt(path, "dbpack")
	if err := ExportPack(path); err != nil {
		messageBox(a.dialogOwner(), "资源包导出失败："+err.Error(), "DeskBrain")
		return
	}
	messageBox(a.dialogOwner(), "资源包已导出到：\n"+path+
		"\n里面是当前主题和壁纸设置，可以发给别人导入。", "DeskBrain")
}

func (a *app) importPackDialog() {
	path, ok := a.pickOpenFile("导入资源包", packFilter)
	if !ok {
		return
	}
	if err := ImportPack(path); err != nil {
		messageBox(a.dialogOwner(), "资源包导入失败："+err.Error()+
			"\n当前主题没有被改动。", "DeskBrain")
		return
	}
	// ImportPack already applied the pack's theme; repaint Dock and
	// settings in the new colours right away.
	a.dockSig = ""
	a.paintDock()
	a.invalidateSettings()
	th := CurrentTheme()
	messageBox(a.dialogOwner(), "资源包已导入，主题「"+th.Name+
		"」已生效。", "DeskBrain")
}

// ensureExt is a small guard for dialogs on systems that ignore
// DefExt: append the extension when the chosen name has none.
func ensureExt(path, ext string) string {
	if path == "" || strings.Contains(path[strings.LastIndexAny(path, `\/`)+1:], ".") {
		return path
	}
	return path + "." + ext
}
