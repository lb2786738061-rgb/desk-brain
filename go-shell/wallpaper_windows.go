//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unsafe"
)

// Built-in wallpapers: generated PNGs cached under
// %APPDATA%/DeskBrain/wallpapers, applied with SPI_SETDESKWALLPAPER.
// The wallpaper that was set before DeskBrain first touched it is
// recorded once so 「恢复原壁纸」 can put it back.

const (
	spiGetDeskWallpaper = 0x0073
	spiSetDeskWallpaper = 0x0014
	spifUpdateIniFile   = 0x0001
	spifSendChange      = 0x0002
)

func currentWallpaperPath() string {
	buf := make([]uint16, 1024)
	r, _, _ := procSystemParametersInfoW.Call(spiGetDeskWallpaper,
		uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), 0)
	if r == 0 {
		return ""
	}
	return fromUTF16(buf)
}

func setWallpaperPath(path string) bool {
	r, _, _ := procSystemParametersInfoW.Call(spiSetDeskWallpaper, 0,
		uintptr(unsafe.Pointer(utf16(path))),
		spifUpdateIniFile|spifSendChange)
	return r != 0
}

func (a *app) wallpaperDir() string {
	return filepath.Join(filepath.Dir(a.settingsPath), "wallpapers")
}

// recordOriginalWallpaper remembers the pre-DeskBrain wallpaper exactly
// once. Called at startup (before we change anything) and again before
// the first change; a wallpaper already pointing into our cache is not
// "original" and is never recorded as such.
func (a *app) recordOriginalWallpaper() {
	if a.settings.OriginalWallpaperSaved {
		return
	}
	cur := currentWallpaperPath()
	if cur != "" && strings.HasPrefix(strings.ToLower(cur),
		strings.ToLower(a.wallpaperDir())) {
		return // ours already; don't overwrite the real original later
	}
	a.settings.OriginalWallpaper = cur
	a.settings.OriginalWallpaperSaved = true
	_ = SaveSettings(a.settingsPath, a.settings)
}

// applyWallpaperStyle renders (or reuses the cached PNG for) a style at
// screen size and sets it as the desktop wallpaper.
func (a *app) applyWallpaperStyle(index int) {
	if index < 0 || index >= len(WallpaperStyles) {
		return
	}
	a.recordOriginalWallpaper()
	sw, sh := screenSize()
	dir := a.wallpaperDir()
	path := filepath.Join(dir, WallpaperFileName(index, int(sw), int(sh)))
	apply := func() {
		if !setWallpaperPath(path) {
			messageBox(a.mainWnd, "设置壁纸失败，Windows 拒绝了这张图片。", "DeskBrain")
			return
		}
		a.settings.WallpaperStyle = WallpaperStyles[index].ID
		_ = SaveSettings(a.settingsPath, a.settings)
	}
	if _, err := os.Stat(path); err == nil {
		apply() // cached: instant
		return
	}
	// First render at full screen size can take a moment; do it off
	// the UI thread so the Dock/tray never freeze. Extra clicks while
	// generating are ignored.
	if !atomic.CompareAndSwapInt32(&a.wallpaperBusy, 0, 1) {
		return
	}
	go func() {
		defer atomic.StoreInt32(&a.wallpaperBusy, 0)
		png, err := GenerateWallpaperPNG(index, int(sw), int(sh))
		if err != nil {
			messageBox(a.mainWnd, "壁纸生成失败："+err.Error(), "DeskBrain")
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			messageBox(a.mainWnd, "壁纸目录创建失败："+err.Error(), "DeskBrain")
			return
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, png, 0o644); err != nil {
			messageBox(a.mainWnd, "壁纸保存失败："+err.Error(), "DeskBrain")
			return
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			messageBox(a.mainWnd, "壁纸保存失败："+err.Error(), "DeskBrain")
			return
		}
		apply()
	}()
}

// nextWallpaper cycles to the next built-in style (Ctrl+Alt+W, tray
// menu, or the Dock wallpaper button).
func (a *app) nextWallpaper() {
	a.applyWallpaperStyle(NextWallpaperIndex(WallpaperIndex(a.settings.WallpaperStyle)))
}

func (a *app) restoreOriginalWallpaper() {
	if !a.settings.OriginalWallpaperSaved {
		messageBox(a.mainWnd, "还没有记录到原来的壁纸。", "DeskBrain")
		return
	}
	if a.settings.OriginalWallpaper == "" {
		// Original was "no wallpaper" (solid colour): clearing the
		// path restores that.
		if !setWallpaperPath("") {
			messageBox(a.mainWnd, "恢复原壁纸失败。", "DeskBrain")
			return
		}
	} else if !setWallpaperPath(a.settings.OriginalWallpaper) {
		messageBox(a.mainWnd,
			"恢复原壁纸失败，原文件可能已被移动：\n"+a.settings.OriginalWallpaper,
			"DeskBrain")
		return
	}
	a.settings.WallpaperStyle = ""
	_ = SaveSettings(a.settingsPath, a.settings)
}
