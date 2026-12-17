//go:build windows

package main

import (
	"unsafe"
)

// Native settings window (tray/Dock menu「设置」, Ctrl+Alt+S, tray
// double-click). This is the real settings page: every switch calls the
// same toggle functions as the tray menu and hotkeys, applies at once,
// and persists to the same settings.json — so tray checkmarks and this
// window can never disagree. It does not depend on any ui/ files; the
// embedded UI prototype remains available as「界面预览」.
//
// Custom-drawn (dark, grouped, Chinese labels) instead of stock grey
// controls, matching the Dock/fence look. Single instance: reopening
// activates the existing window.

const (
	wsCaption  = 0x00C00000
	wsSysMenu  = 0x00080000
	wsMinBox   = 0x00020000
	wmEraseBkg = 0x0014

	settingsClientW = 560
	settingsClientH = 648
)

// Settings actions (also the hover/hit-test IDs).
const (
	actNone = iota
	actOrganizer
	actHideIcons
	actDockAutoHide
	actTaskbarAutoHide
	actAutostart
	actNextWallpaper
	actRestoreWallpaper
	actRescue
	actPreview
	actExit
	actWallpaperBase = 100 // + style index
)

type settingsItem struct {
	action int
	r      rect
	label  string
	toggle bool // draw a switch on the right
	on     bool
	danger bool // exit button
	chip   bool // wallpaper style chip
}

func (a *app) openSettings() {
	if a.settingsWnd != 0 {
		showWindow(a.settingsWnd, swShow)
		activateWindow(a.settingsWnd)
		a.invalidateSettings()
		return
	}
	registerClass("DeskBrainSettings", sharedWndProc(), 0)
	wa := workArea()
	w, h := int32(settingsClientW+16), int32(settingsClientH+40)
	x := wa.Left + (wa.W()-w)/2
	y := wa.Top + (wa.H()-h)/2
	if y < wa.Top {
		y = wa.Top
	}
	a.settingsWnd = createWindow(wsExAppWindow,
		wsPopup|wsCaption|wsSysMenu|wsMinBox,
		"DeskBrainSettings", "DeskBrain 设置", x, y, w, h)
	if a.settingsWnd == 0 {
		return
	}
	a.settingsHover = actNone
	showWindow(a.settingsWnd, swShow)
	activateWindow(a.settingsWnd)
}

func (a *app) invalidateSettings() {
	if a.settingsWnd != 0 {
		procInvalidateRect.Call(a.settingsWnd, 0, 0)
	}
}

// settingsLayout computes every clickable row/button/chip for a client
// width. Paint and hit-testing share it, so they cannot drift apart.
func (a *app) settingsLayout(cw int32) (items []settingsItem, groupY map[string]int32) {
	groupY = map[string]int32{}
	margin := int32(28)
	rowW := cw - margin*2
	y := int32(70) // below the header

	group := func(name string) {
		groupY[name] = y
		y += 26
	}
	toggleRow := func(action int, label string, on bool) {
		items = append(items, settingsItem{action: action, label: label,
			r: rect{margin, y, margin + rowW, y + 40}, toggle: true, on: on})
		y += 46
	}
	buttonRow := func(specs ...settingsItem) {
		n := int32(len(specs))
		gap := int32(12)
		bw := (rowW - gap*(n-1)) / n
		for i, s := range specs {
			s.r = rect{margin + int32(i)*(bw+gap), y, margin + int32(i)*(bw+gap) + bw, y + 38}
			items = append(items, s)
		}
		y += 48
	}

	group("桌面")
	toggleRow(actOrganizer, "桌面整理（分区）", a.settings.OrganizerEnabled)
	toggleRow(actHideIcons, "隐藏桌面图标 (Ctrl+Alt+H)",
		a.settings.DesktopIconsHidden || a.settings.OrganizerEnabled)

	group("Dock 与任务栏")
	toggleRow(actDockAutoHide, "Dock 自动隐藏（移到底部唤出）", a.settings.DockAutoHideEnabled())
	toggleRow(actTaskbarAutoHide, "任务栏自动隐藏（边缘唤出）",
		a.settings.Mode() == TaskbarAutoHideNative)

	group("壁纸")
	cur := WallpaperIndex(a.settings.WallpaperStyle)
	cols := int32(4)
	gap := int32(10)
	chipW := (rowW - gap*(cols-1)) / cols
	for i, s := range WallpaperStyles {
		cx := margin + int32(i)%cols*(chipW+gap)
		cy := y + int32(i)/cols*42
		items = append(items, settingsItem{action: actWallpaperBase + i,
			label: s.Name, chip: true, on: i == cur,
			r: rect{cx, cy, cx + chipW, cy + 34}})
	}
	y += 3*42 + 6
	buttonRow(
		settingsItem{action: actNextWallpaper, label: "换一张壁纸"},
		settingsItem{action: actRestoreWallpaper, label: "恢复原壁纸"},
	)

	group("系统")
	toggleRow(actAutostart, "开机自启", a.settings.Autostart)
	buttonRow(
		settingsItem{action: actRescue, label: "找回任务栏"},
		settingsItem{action: actPreview, label: "界面预览"},
		settingsItem{action: actExit, label: "退出 DeskBrain", danger: true},
	)
	return items, groupY
}

func (a *app) settingsAction(action int) {
	switch {
	case action >= actWallpaperBase && action < actWallpaperBase+len(WallpaperStyles):
		a.applyWallpaperStyle(action - actWallpaperBase)
	case action == actOrganizer:
		a.toggleOrganizer()
	case action == actHideIcons:
		a.toggleDesktopIcons()
	case action == actDockAutoHide:
		a.toggleDockAutoHide()
	case action == actTaskbarAutoHide:
		a.toggleTaskbarAutoHide()
	case action == actAutostart:
		a.toggleAutostart()
	case action == actNextWallpaper:
		a.nextWallpaper()
	case action == actRestoreWallpaper:
		a.restoreOriginalWallpaper()
	case action == actRescue:
		a.rescueTaskbar()
	case action == actPreview:
		a.openUI()
	case action == actExit:
		a.quit()
	}
	a.invalidateSettings()
}

func settingsWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch message {
	case wmEraseBkg:
		return 1 // we paint the whole client area; no white flash
	case wmPaint:
		a.paintSettings(h)
		return 0
	case wmMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if id := a.settingsItemAt(x, y); id != a.settingsHover {
			a.settingsHover = id
			a.invalidateSettings()
		}
		tme := trackMouseEvent{Flags: 0x2, HwndTrack: h} // TME_LEAVE
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		a.settingsHover = actNone
		a.invalidateSettings()
		return 0
	case wmLButtonUp:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if id := a.settingsItemAt(x, y); id != actNone {
			a.settingsAction(id)
		}
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			showWindow(h, swHide)
		}
		return 0
	case wmClose:
		// Close button hides; DeskBrain keeps running in the tray.
		showWindow(h, swHide)
		return 0
	case wmDestroy:
		a.settingsWnd = 0
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

func (a *app) settingsItemAt(x, y int32) int {
	var cr rect
	procGetClientRect.Call(a.settingsWnd, uintptr(unsafe.Pointer(&cr)))
	items, _ := a.settingsLayout(cr.W())
	for _, it := range items {
		if x >= it.r.Left && x < it.r.Right && y >= it.r.Top && y < it.r.Bottom {
			return it.action
		}
	}
	return actNone
}

func fillRectColor(dc hdc, r rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	procDeleteObject.Call(brush)
}

func roundRectFill(dc hdc, r rect, radius int32, fill, border uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(fill)
	pen, _, _ := procCreatePen.Call(0, 1, border)
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right), uintptr(r.Bottom), uintptr(radius), uintptr(radius))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

func (a *app) paintSettings(h hwnd) {
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))

	var cr rect
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&cr)))
	cw, ch := cr.W(), cr.H()

	// Double-buffer to avoid flicker on hover repaints.
	memDC, _, _ := procCreateCompatibleDC.Call(dc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(dc, uintptr(cw), uintptr(ch))
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	defer func() {
		procBitBlt.Call(dc, 0, 0, uintptr(cw), uintptr(ch), memDC, 0, 0, 0x00CC0020) // SRCCOPY
		procSelectObject.Call(memDC, oldBmp)
		procDeleteObject.Call(bmp)
		procDeleteDC.Call(memDC)
	}()

	bg := rgb(24, 26, 34)
	card := rgb(34, 37, 48)
	cardHover := rgb(44, 48, 62)
	textMain := rgb(238, 240, 246)
	textDim := rgb(150, 156, 172)
	accent := rgb(64, 170, 220)
	accentText := rgb(120, 205, 245)

	fillRectColor(memDC, cr, bg)
	a.drawTextFlags(memDC, "DeskBrain 设置", rect{28, 16, cw - 28, 48}, 22,
		textMain, 0x0|0x4|0x20|0x8000) // left, vcenter, single line, no prefix
	a.drawTextFlags(memDC, "改动立即生效并自动保存", rect{28, 46, cw - 28, 68}, 12,
		textDim, 0x0|0x4|0x20|0x8000)

	items, groupY := a.settingsLayout(cw)
	for _, name := range []string{"桌面", "Dock 与任务栏", "壁纸", "系统"} {
		gy := groupY[name]
		a.drawTextFlags(memDC, name, rect{28, gy, cw - 28, gy + 26}, 13,
			accentText, 0x0|0x4|0x20|0x8000)
	}

	for _, it := range items {
		hover := it.action == a.settingsHover
		fill := card
		if hover {
			fill = cardHover
		}
		border := rgb(52, 56, 70)
		if it.chip && it.on {
			fill = rgb(28, 74, 96)
			border = accent
		}
		if it.danger {
			fill = rgb(96, 36, 42)
			border = rgb(150, 60, 68)
			if hover {
				fill = rgb(120, 44, 52)
			}
		}
		roundRectFill(memDC, it.r, 12, fill, border)

		if it.toggle {
			a.drawTextFlags(memDC, it.label,
				rect{it.r.Left + 16, it.r.Top, it.r.Right - 76, it.r.Bottom},
				14, textMain, 0x0|0x4|0x20|0x8000)
			// Switch pill on the right.
			sw := rect{it.r.Right - 62, it.r.Top + 9, it.r.Right - 16, it.r.Bottom - 9}
			pill := rgb(70, 74, 88)
			if it.on {
				pill = accent
			}
			roundRectFill(memDC, sw, 22, pill, pill)
			knobX := sw.Left + 3
			if it.on {
				knobX = sw.Right - 19
			}
			knob := rect{knobX, sw.Top + 3, knobX + 16, sw.Bottom - 3}
			roundRectFill(memDC, knob, 16, rgb(245, 247, 250), rgb(245, 247, 250))
		} else {
			labelColor := textMain
			if it.chip && it.on {
				labelColor = rgb(190, 230, 250)
			}
			a.drawText(memDC, it.label, it.r, 13, labelColor)
		}
	}
}
