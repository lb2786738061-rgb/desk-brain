//go:build windows

package main

import (
	"unsafe"
)

// Native settings window (tray/Dock menu「设置」, Ctrl+Alt+S, tray
// double-click). This is the real settings page: every switch calls
// the same toggle functions as the tray menu and hotkeys, applies at
// once, and persists to the same settings files — so tray checkmarks
// and this window can never disagree. It does not depend on any ui/
// files; the embedded UI prototype remains available as「界面预览」.
//
// Custom-drawn, grouped, Chinese labels, painted in the current
// theme's colours (CurrentTheme). The content is taller than the
// window, so it scrolls with the mouse wheel (scrollbar indicator
// on the right; PageUp/PageDown/Home/End work too) under a fixed
// header. Single instance: reopening activates the existing window.

const (
	wsCaption  = 0x00C00000
	wsSysMenu  = 0x00080000
	wsMinBox   = 0x00020000
	wmEraseBkg = 0x0014

	settingsClientW = 560
	settingsClientH = 648
	settingsHeaderH = 70 // fixed header; content scrolls below it
)

var (
	procCreateRectRgn = gdi32.NewProc("CreateRectRgn")
	procSelectClipRgn = gdi32.NewProc("SelectClipRgn")
)

// Settings actions (also the hover/hit-test IDs).
const (
	actNone = iota
	actOrganizer
	actHideIcons
	actDockAutoHide
	actDockOnly
	actAutostart
	actNextWallpaper
	actRestoreWallpaper
	actRescue
	actPreview
	actExit
	actIsland
	actDynOff
	actExportBackup
	actImportBackup
	actExportPack
	actImportPack
	actWallpaperBase = 100 // + style index (12)
	actWidgetBase    = 200 // + DesktopWidgetIDs index (8)
	actDynBase       = 300 // + DynSceneList index (6)
	actThemeBase     = 400 // + Themes index (7)
	actProfileBase   = 500 // + Profiles index (4)
)

type settingsItem struct {
	action int
	r      rect // content coordinates (paint/hit-test subtract scroll)
	label  string
	toggle bool // draw a switch on the right
	on     bool
	danger bool // exit button
	chip   bool // selectable chip (wallpaper/dynwall/theme/profile)
}

type settingsGroup struct {
	name string
	y    int32 // content coordinates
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
	if h > wa.H() {
		h = wa.H()
	}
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

// settingsLayout computes every clickable row/button/chip for a
// client width, in content coordinates. Paint and hit-testing share
// it (both subtract the scroll offset), so they cannot drift apart.
// contentH is the full scrollable height.
func (a *app) settingsLayout(cw int32) (items []settingsItem, groups []settingsGroup, contentH int32) {
	margin := int32(28)
	rowW := cw - margin*2
	y := int32(settingsHeaderH)

	group := func(name string) {
		groups = append(groups, settingsGroup{name, y})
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
	// chips lays specs out in cols columns of selectable chips.
	chips := func(cols int32, specs []settingsItem) {
		gap := int32(10)
		chipW := (rowW - gap*(cols-1)) / cols
		for i, s := range specs {
			cx := margin + int32(i)%cols*(chipW+gap)
			cy := y + int32(i)/cols*42
			s.chip = true
			s.r = rect{cx, cy, cx + chipW, cy + 34}
			items = append(items, s)
		}
		rows := (int32(len(specs)) + cols - 1) / cols
		y += rows*42 + 6
	}

	group("桌面")
	toggleRow(actOrganizer, "桌面整理（分区）", a.settings.OrganizerEnabled)
	toggleRow(actHideIcons, "隐藏桌面图标 (Ctrl+Alt+H)",
		a.settings.DesktopIconsHidden || a.settings.OrganizerEnabled)

	group("Dock 与任务栏")
	toggleRow(actDockAutoHide, "Dock 自动隐藏（移到底部唤出）", a.settings.DockAutoHideEnabled())
	toggleRow(actDockOnly, "只留 Dock（隐藏任务栏）",
		a.settings.DockOnlyEnabled())

	group("组件")
	// Eight desktop widgets as two columns of small switch rows,
	// then the Dynamic Island as a full-width switch.
	ids := DesktopWidgetIDs()
	gap := int32(12)
	halfW := (rowW - gap) / 2
	for i, id := range ids {
		cx := margin + int32(i)%2*(halfW+gap)
		cy := y + int32(i)/2*46
		items = append(items, settingsItem{action: actWidgetBase + i,
			label: WidgetTitle(id), toggle: true, on: WidgetEnabled(id),
			r: rect{cx, cy, cx + halfW, cy + 40}})
	}
	y += 4 * 46
	toggleRow(actIsland, "灵动岛（时间/媒体/电量）", IslandEnabled())

	group("动态壁纸")
	running := DynWallRunning()
	dynSpecs := make([]settingsItem, 0, 7)
	for i, sc := range DynSceneList() {
		dynSpecs = append(dynSpecs, settingsItem{action: actDynBase + i,
			label: sc.Name, on: sc.ID == running})
	}
	dynSpecs = append(dynSpecs, settingsItem{action: actDynOff,
		label: "关闭", on: running == ""})
	chips(4, dynSpecs)

	group("壁纸")
	cur := WallpaperIndex(a.settings.WallpaperStyle)
	wpSpecs := make([]settingsItem, 0, len(WallpaperStyles))
	for i, s := range WallpaperStyles {
		wpSpecs = append(wpSpecs, settingsItem{action: actWallpaperBase + i,
			label: s.Name, on: i == cur})
	}
	chips(4, wpSpecs)
	buttonRow(
		settingsItem{action: actNextWallpaper, label: "换一张壁纸"},
		settingsItem{action: actRestoreWallpaper, label: "恢复原壁纸"},
	)

	group("主题")
	thSpecs := make([]settingsItem, 0, len(Themes))
	for i, t := range Themes {
		thSpecs = append(thSpecs, settingsItem{action: actThemeBase + i,
			label: t.Name, on: t.ID == CurrentTheme().ID})
	}
	chips(4, thSpecs)

	group("方案（一键应用）")
	pfSpecs := make([]settingsItem, 0, 4)
	for i, p := range Profiles() {
		pfSpecs = append(pfSpecs, settingsItem{action: actProfileBase + i,
			label: p.Name, on: p.ID == a.activeProfile})
	}
	chips(4, pfSpecs)

	group("备份与资源包")
	buttonRow(
		settingsItem{action: actExportBackup, label: "导出备份"},
		settingsItem{action: actImportBackup, label: "导入备份"},
	)
	buttonRow(
		settingsItem{action: actExportPack, label: "导出资源包"},
		settingsItem{action: actImportPack, label: "导入资源包"},
	)

	group("系统")
	toggleRow(actAutostart, "开机自启", a.settings.Autostart)
	buttonRow(
		settingsItem{action: actRescue, label: "找回任务栏"},
		settingsItem{action: actPreview, label: "界面预览"},
		settingsItem{action: actExit, label: "退出 DeskBrain", danger: true},
	)
	return items, groups, y + 16
}

// clampSettingsScroll keeps the offset inside [0, contentH-clientH]
// and returns the maximum offset (0 when everything fits).
func (a *app) clampSettingsScroll(clientH, contentH int32) int32 {
	maxScroll := contentH - clientH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if a.settingsScroll > maxScroll {
		a.settingsScroll = maxScroll
	}
	if a.settingsScroll < 0 {
		a.settingsScroll = 0
	}
	return maxScroll
}

func (a *app) settingsAction(action int) {
	switch {
	case action >= actWallpaperBase && action < actWallpaperBase+len(WallpaperStyles):
		a.applyWallpaperStyle(action - actWallpaperBase)
	case action >= actWidgetBase && action < actWidgetBase+len(DesktopWidgetIDs()):
		ToggleWidget(DesktopWidgetIDs()[action-actWidgetBase])
	case action >= actDynBase && action < actDynBase+len(DynSceneList()):
		a.startDynWallScene(DynSceneList()[action-actDynBase].ID)
	case action >= actThemeBase && action < actThemeBase+len(Themes):
		a.applyThemeByID(Themes[action-actThemeBase].ID)
	case action >= actProfileBase && action < actProfileBase+len(Profiles()):
		a.applyProfile(Profiles()[action-actProfileBase])
	case action == actOrganizer:
		a.toggleOrganizer()
	case action == actHideIcons:
		a.toggleDesktopIcons()
	case action == actDockAutoHide:
		a.toggleDockAutoHide()
	case action == actDockOnly:
		a.toggleDockOnly()
	case action == actIsland:
		ToggleIsland()
	case action == actDynOff:
		a.stopDynWall()
	case action == actExportBackup:
		a.exportBackupDialog()
	case action == actImportBackup:
		a.importBackupDialog()
	case action == actExportPack:
		a.exportPackDialog()
	case action == actImportPack:
		a.importPackDialog()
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
	case wmMouseWheel:
		// HIWORD(wParam) is the signed wheel delta (120 per notch).
		delta := int32(int16((wParam >> 16) & 0xFFFF))
		var cr rect
		procGetClientRect.Call(h, uintptr(unsafe.Pointer(&cr)))
		_, _, contentH := a.settingsLayout(cr.W())
		before := a.settingsScroll
		a.settingsScroll -= delta * 54 / 120
		a.clampSettingsScroll(cr.H(), contentH)
		if a.settingsScroll != before {
			a.settingsHover = actNone
			a.invalidateSettings()
		}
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
		var cr rect
		procGetClientRect.Call(h, uintptr(unsafe.Pointer(&cr)))
		_, _, contentH := a.settingsLayout(cr.W())
		page := cr.H() - settingsHeaderH - 40
		switch wParam {
		case vkEscape:
			showWindow(h, swHide)
			return 0
		case 0x22: // VK_NEXT (PageDown)
			a.settingsScroll += page
		case 0x21: // VK_PRIOR (PageUp)
			a.settingsScroll -= page
		case 0x24: // VK_HOME
			a.settingsScroll = 0
		case 0x23: // VK_END
			a.settingsScroll = contentH
		default:
			r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
			return r
		}
		a.clampSettingsScroll(cr.H(), contentH)
		a.invalidateSettings()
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

// settingsItemAt hit-tests client coordinates: below the fixed
// header, translated into content coordinates by the scroll offset.
func (a *app) settingsItemAt(x, y int32) int {
	if y < settingsHeaderH {
		return actNone
	}
	var cr rect
	procGetClientRect.Call(a.settingsWnd, uintptr(unsafe.Pointer(&cr)))
	items, _, contentH := a.settingsLayout(cr.W())
	a.clampSettingsScroll(cr.H(), contentH)
	cy := y + a.settingsScroll
	for _, it := range items {
		if x >= it.r.Left && x < it.r.Right && cy >= it.r.Top && cy < it.r.Bottom {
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

// blendColor mixes two theme colours (t=0 -> a, t=1 -> b) as a
// COLORREF, for hover/selected shades derived from the theme.
func blendColor(a, b RGBA, t float64) uintptr {
	mix := func(x, y uint8) byte {
		return byte(float64(x) + (float64(y)-float64(x))*t)
	}
	return rgb(mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B))
}

func (a *app) paintSettings(h hwnd) {
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))

	var cr rect
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&cr)))
	cw, ch := cr.W(), cr.H()

	// Double-buffer to avoid flicker on hover/scroll repaints.
	memDC, _, _ := procCreateCompatibleDC.Call(dc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(dc, uintptr(cw), uintptr(ch))
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	defer func() {
		procBitBlt.Call(dc, 0, 0, uintptr(cw), uintptr(ch), memDC, 0, 0, 0x00CC0020) // SRCCOPY
		procSelectObject.Call(memDC, oldBmp)
		procDeleteObject.Call(bmp)
		procDeleteDC.Call(memDC)
	}()

	// Current theme palette: background / card / accent / text.
	th := CurrentTheme()
	bg := uintptr(th.DockBackground.ColorRef())
	card := uintptr(th.WidgetBackground.ColorRef())
	cardHover := blendColor(th.WidgetBackground, th.Accent, 0.18)
	textMain := uintptr(th.Text.ColorRef())
	textDim := uintptr(th.TextDim.ColorRef())
	accent := uintptr(th.Accent.ColorRef())
	border := uintptr(th.Border.ColorRef())

	fillRectColor(memDC, cr, bg)

	items, groups, contentH := a.settingsLayout(cw)
	maxScroll := a.clampSettingsScroll(ch, contentH)
	scroll := a.settingsScroll

	// Scrollable content, clipped below the fixed header.
	if rgn, _, _ := procCreateRectRgn.Call(0, settingsHeaderH,
		uintptr(cw), uintptr(ch)); rgn != 0 {
		procSelectClipRgn.Call(memDC, rgn)
		procDeleteObject.Call(rgn)
	}
	for _, g := range groups {
		gy := g.y - scroll
		if gy+26 < settingsHeaderH || gy > ch {
			continue
		}
		a.drawTextFlags(memDC, g.name, rect{28, gy, cw - 28, gy + 26}, 13,
			accent, 0x0|0x4|0x20|0x8000)
	}
	for _, it := range items {
		r := rect{it.r.Left, it.r.Top - scroll, it.r.Right, it.r.Bottom - scroll}
		if r.Bottom < settingsHeaderH || r.Top > ch {
			continue
		}
		hover := it.action == a.settingsHover
		fill := card
		if hover {
			fill = cardHover
		}
		itemBorder := border
		if it.chip && it.on {
			fill = blendColor(th.WidgetBackground, th.Accent, 0.38)
			itemBorder = accent
		}
		if it.danger {
			fill = rgb(96, 36, 42)
			itemBorder = rgb(150, 60, 68)
			if hover {
				fill = rgb(120, 44, 52)
			}
		}
		roundRectFill(memDC, r, 12, fill, itemBorder)

		if it.toggle {
			fontSize := int32(14)
			if r.W() < 300 { // two-column widget rows
				fontSize = 13
			}
			labelColor := textMain
			a.drawTextFlags(memDC, it.label,
				rect{r.Left + 16, r.Top, r.Right - 76, r.Bottom},
				fontSize, labelColor, 0x0|0x4|0x20|0x8000)
			// Switch pill on the right.
			sw := rect{r.Right - 62, r.Top + 9, r.Right - 16, r.Bottom - 9}
			pill := blendColor(th.WidgetBackground, th.TextDim, 0.45)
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
				labelColor = textMain
			}
			if it.danger {
				labelColor = rgb(255, 235, 235)
			}
			a.drawText(memDC, it.label, r, 13, labelColor)
		}
	}
	procSelectClipRgn.Call(memDC, 0)

	// Fixed header.
	fillRectColor(memDC, rect{0, 0, cw, settingsHeaderH}, bg)
	a.drawTextFlags(memDC, "DeskBrain 设置", rect{28, 16, cw - 28, 48}, 22,
		textMain, 0x0|0x4|0x20|0x8000) // left, vcenter, single line, no prefix
	a.drawTextFlags(memDC, "v"+appVersion+" · 改动立即生效并自动保存 · 滚轮滚动",
		rect{28, 46, cw - 28, 68}, 12, textDim, 0x0|0x4|0x20|0x8000)

	// Scrollbar indicator (only when content overflows).
	if maxScroll > 0 {
		track := rect{cw - 12, settingsHeaderH + 6, cw - 6, ch - 8}
		roundRectFill(memDC, track, 6, blendColor(th.DockBackground, th.Border, 0.6),
			blendColor(th.DockBackground, th.Border, 0.6))
		trackH := track.H()
		thumbH := trackH * ch / contentH
		if thumbH < 36 {
			thumbH = 36
		}
		thumbY := track.Top + (trackH-thumbH)*scroll/maxScroll
		thumb := rect{track.Left, thumbY, track.Right, thumbY + thumbH}
		roundRectFill(memDC, thumb, 6, accent, accent)
	}
}
