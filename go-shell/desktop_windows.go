//go:build windows

package main

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Desktop organizer: hide/show the real desktop icons and show Fences-style
// glass boxes grouping desktop items by type. Original icons are only
// hidden (never moved or deleted); exiting always restores them.

// ---- Desktop icon ListView ----

var (
	workerWState    struct{ listView hwnd }
	workerWCallback uintptr
)

// desktopListView finds Progman/WorkerW -> SHELLDLL_DefView -> SysListView32.
func desktopListView() hwnd {
	if progman, _, _ := procFindWindowW.Call(
		uintptr(unsafe.Pointer(utf16("Progman"))), 0); progman != 0 {
		if lv := listViewUnder(progman); lv != 0 {
			return lv
		}
	}
	// Wallpaper slideshow / dynamic wallpaper: icons live under a WorkerW.
	workerWState.listView = 0
	if workerWCallback == 0 {
		workerWCallback = syscall.NewCallback(func(h hwnd, _ uintptr) uintptr {
			if className(h) == "WorkerW" {
				if lv := listViewUnder(h); lv != 0 {
					workerWState.listView = lv
					return 0
				}
			}
			return 1
		})
	}
	procEnumWindows.Call(workerWCallback, 0)
	return workerWState.listView
}

func listViewUnder(parent hwnd) hwnd {
	defView, _, _ := procFindWindowExW.Call(parent, 0,
		uintptr(unsafe.Pointer(utf16("SHELLDLL_DefView"))), 0)
	if defView == 0 {
		return 0
	}
	lv, _, _ := procFindWindowExW.Call(defView, 0,
		uintptr(unsafe.Pointer(utf16("SysListView32"))), 0)
	return lv
}

func setDesktopIconsVisible(visible bool) {
	if lv := desktopListView(); lv != 0 && isVisible(lv) != visible {
		if visible {
			showWindow(lv, swShow)
		} else {
			showWindow(lv, swHide)
		}
	}
}

// applyDesktopVisibility is the single place deciding icon visibility:
// organizer on, or the explicit hide toggle, hides the original icons.
func (a *app) applyDesktopVisibility() {
	hide := a.settings.OrganizerEnabled || a.settings.DesktopIconsHidden
	setDesktopIconsVisible(!hide)
}

func (a *app) toggleDesktopIcons() {
	if a.settings.OrganizerEnabled {
		// Panic-show: turning icons back on also leaves organizer mode.
		a.setOrganizer(false)
		if a.settings.DesktopIconsHidden {
			a.settings.DesktopIconsHidden = false
			a.applyDesktopVisibility()
			_ = SaveSettings(a.settingsPath, a.settings)
		}
		return
	}
	a.settings.DesktopIconsHidden = !a.settings.DesktopIconsHidden
	a.applyDesktopVisibility()
	_ = SaveSettings(a.settingsPath, a.settings)
}

func (a *app) toggleOrganizer() { a.setOrganizer(!a.settings.OrganizerEnabled) }

func (a *app) setOrganizer(on bool) {
	a.settings.OrganizerEnabled = on
	if on {
		a.rebuildFences(true)
	} else {
		a.destroyFences()
	}
	a.applyDesktopVisibility()
	_ = SaveSettings(a.settingsPath, a.settings)
}

// ---- Scanning ----

func desktopDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			return
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			seen[key] = true
			dirs = append(dirs, p)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, "Desktop"))
	}
	if pub := os.Getenv("PUBLIC"); pub != "" {
		add(filepath.Join(pub, "Desktop"))
	}
	if od := os.Getenv("OneDrive"); od != "" {
		add(filepath.Join(od, "Desktop"))
	}
	return dirs
}

func scanDesktop() ([]DesktopEntry, string) {
	var entries []DesktopEntry
	var sig strings.Builder
	for _, dir := range desktopDirs() {
		items, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, it := range items {
			name := it.Name()
			if strings.EqualFold(name, "desktop.ini") {
				continue
			}
			path := filepath.Join(dir, name)
			cat := ClassifyDesktopItem(name, it.IsDir())
			entries = append(entries, DesktopEntry{
				Name: name, Display: DisplayName(name), Path: path,
				IsDir: it.IsDir(), GroupID: FenceGroupFor(cat).ID,
			})
			// Identity only (path + dir flag): including mtime/size
			// rebuilt every fence (destroy+create) whenever a desktop
			// file was being written, flickering the organizer.
			sig.WriteString(path)
			if it.IsDir() {
				sig.WriteByte('/')
			}
			sig.WriteByte('\n')
		}
	}
	return entries, sig.String()
}

// ---- Fence windows ----

const (
	fenceWidth  = 340
	fenceTitleH = 34
	fenceCellW  = 80
	fenceCellH  = 86
	fenceIcon   = 40
	fencePad    = 10
	fenceMaxH   = 430
)

type fence struct {
	group     FenceGroup
	items     []DesktopEntry
	wnd       hwnd
	x, y      int32
	h         int32
	collapsed bool
	scroll    int // first visible row
	hover     int
	dragging  bool
	dragDX    int32
	dragDY    int32
}

func (f *fence) cols() int {
	c := int(fenceWidth-fencePad*2) / fenceCellW
	if c < 1 {
		c = 1
	}
	return c
}

func (f *fence) rows() int {
	return (len(f.items) + f.cols() - 1) / f.cols()
}

func (f *fence) contentHeight() int32 {
	if f.collapsed {
		return fenceTitleH
	}
	h := int32(fenceTitleH + f.rows()*fenceCellH + fencePad)
	if h > fenceMaxH {
		h = fenceMaxH
	}
	return h
}

func (f *fence) visibleRows() int {
	return int(f.h-fenceTitleH-fencePad) / fenceCellH
}

func (a *app) rebuildFences(force bool) {
	entries, sig := scanDesktop()
	if !force && sig == a.desktopSig && len(a.fences) > 0 {
		return
	}
	a.desktopSig = sig
	a.destroyFences()

	wa := workArea()
	x := wa.Left + 24
	y := wa.Top + 24
	for _, g := range GroupDesktopEntries(entries) {
		f := &fence{
			group: g.Group, items: g.Items, hover: -1,
			collapsed: a.settings.FenceCollapsed[g.Group.ID],
		}
		f.h = f.contentHeight()
		if pos, ok := a.settings.FencePositions[g.Group.ID]; ok {
			f.x, f.y = pos.X, pos.Y
		} else {
			if y+f.h > wa.Bottom-110 {
				x += fenceWidth + 16
				y = wa.Top + 24
			}
			f.x, f.y = x, y
			y += f.h + 16
		}
		a.createFenceWindow(f)
		a.fences = append(a.fences, f)
	}
}

func (a *app) createFenceWindow(f *fence) {
	registerClassStyle("DeskBrainFence", sharedWndProc(), 0, csDblClks)
	f.wnd = createWindow(
		wsExLayered|wsExToolWindow|wsExNoActivate,
		wsPopup, "DeskBrainFence", "DeskBrain "+f.group.Title,
		f.x, f.y, fenceWidth, f.h)
	if f.wnd == 0 {
		return
	}
	if a.fenceByWnd == nil {
		a.fenceByWnd = map[hwnd]*fence{}
	}
	a.fenceByWnd[f.wnd] = f
	a.paintFence(f)
	showWindow(f.wnd, swShow)
	// Sit above the wallpaper, below normal windows.
	procSetWindowPos.Call(f.wnd, hwndBottom, uintptr(f.x), uintptr(f.y),
		fenceWidth, uintptr(f.h), swpNoActivate)
}

func (a *app) destroyFences() {
	for _, f := range a.fences {
		if f.wnd != 0 {
			procDestroyWindow.Call(f.wnd)
			delete(a.fenceByWnd, f.wnd)
		}
	}
	a.fences = nil
}

// refreshOrganizer rescans periodically so new desktop files appear.
func (a *app) refreshOrganizer() {
	if a.settings.OrganizerEnabled {
		a.rebuildFences(false)
	}
}

type shFileInfo struct {
	Icon        uintptr
	IconIndex   int32
	Attributes  uint32
	DisplayName [260]uint16
	TypeName    [80]uint16
}

func (a *app) fileIcon(path string) uintptr {
	if icon, ok := a.fileIconCache[path]; ok {
		return icon
	}
	var info shFileInfo
	const shgfiIcon = 0x100
	const shgfiLargeIcon = 0x0
	procSHGetFileInfoW.Call(uintptr(unsafe.Pointer(utf16(path))), 0,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info),
		shgfiIcon|shgfiLargeIcon)
	if a.fileIconCache == nil {
		a.fileIconCache = map[string]uintptr{}
	}
	a.fileIconCache[path] = info.Icon
	return info.Icon
}

func (a *app) paintFence(f *fence) {
	if f.wnd == 0 {
		return
	}
	f.h = f.contentHeight()
	w := int32(fenceWidth)
	h := f.h

	screenDC, _, _ := procGetDC.Call(0)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	var bits unsafe.Pointer
	bi := bitmapInfoHeader{Width: w, Height: -h, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	bmp, _, _ := procCreateDIBSection.Call(screenDC,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		procDeleteDC.Call(memDC)
		procReleaseDC.Call(0, screenDC)
		return
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	pixels := unsafe.Slice((*uint32)(bits), int(w*h))

	// Glass background.
	bgBrush, _, _ := procCreateSolidBrush.Call(rgb(26, 28, 36))
	borderPen, _, _ := procCreatePen.Call(0, 1, rgb(100, 106, 124))
	ob, _, _ := procSelectObject.Call(memDC, bgBrush)
	op, _, _ := procSelectObject.Call(memDC, borderPen)
	procRoundRect.Call(memDC, 0, 0, uintptr(w), uintptr(h), 18, 18)
	procSelectObject.Call(memDC, ob)
	procSelectObject.Call(memDC, op)
	procDeleteObject.Call(bgBrush)
	procDeleteObject.Call(borderPen)
	for i, p := range pixels {
		if p&0x00FFFFFF != 0 {
			pixels[i] = p | 190<<24
		}
	}

	// Title: group name + count + collapse hint.
	title := f.group.Title + "  ·  " + strconv.Itoa(len(f.items))
	a.drawTextFlags(memDC, title, rect{14, 0, w - 40, fenceTitleH}, 14,
		rgb(240, 243, 250), 0x0|0x4|0x20|0x8000)
	arrow := "▾"
	if f.collapsed {
		arrow = "▸"
	}
	a.drawTextFlags(memDC, arrow, rect{w - 36, 0, w - 8, fenceTitleH}, 14,
		rgb(190, 196, 210), 0x1|0x4|0x20)

	if !f.collapsed {
		cols := f.cols()
		maxScroll := f.rows() - f.visibleRows()
		if f.scroll > maxScroll {
			f.scroll = maxScroll
		}
		if f.scroll < 0 {
			f.scroll = 0
		}
		for i, item := range f.items {
			row := i/cols - f.scroll
			if row < 0 || row >= f.visibleRows() {
				continue
			}
			col := i % cols
			cellX := int32(fencePad + col*fenceCellW)
			cellY := int32(fenceTitleH + row*fenceCellH)
			if i == f.hover {
				hl, _, _ := procCreateSolidBrush.Call(rgb(62, 68, 86))
				pen, _, _ := procCreatePen.Call(0, 1, rgb(62, 68, 86))
				ob2, _, _ := procSelectObject.Call(memDC, hl)
				op2, _, _ := procSelectObject.Call(memDC, pen)
				procRoundRect.Call(memDC, uintptr(cellX+2), uintptr(cellY+2),
					uintptr(cellX+fenceCellW-2), uintptr(cellY+fenceCellH-2), 12, 12)
				procSelectObject.Call(memDC, ob2)
				procSelectObject.Call(memDC, op2)
				procDeleteObject.Call(hl)
				procDeleteObject.Call(pen)
			}
			iconX := cellX + (fenceCellW-fenceIcon)/2
			if icon := a.fileIcon(item.Path); icon != 0 {
				procDrawIconEx.Call(memDC, uintptr(iconX), uintptr(cellY+6), icon,
					fenceIcon, fenceIcon, 0, 0, 3)
			} else {
				a.drawFenceLetterTile(memDC, item, iconX, cellY+6)
			}
			a.drawTextFlags(memDC, item.Display,
				rect{cellX + 2, cellY + 48, cellX + fenceCellW - 2, cellY + fenceCellH - 2},
				12, rgb(232, 236, 245), 0x1|0x10|0x8000) // center, wordbreak, ellipsis
		}
		if maxScroll > 0 {
			a.drawTextFlags(memDC, "滚轮查看更多", rect{0, h - 18, w, h - 2}, 11,
				rgb(160, 166, 182), 0x1|0x4|0x20)
		}
	}

	// Alpha fix-up + premultiply (same as Dock).
	for i, p := range pixels {
		alpha := p >> 24
		if alpha == 0 && p&0x00FFFFFF != 0 {
			alpha = 255
		}
		if alpha == 0 || alpha == 255 {
			pixels[i] = alpha<<24 | (p & 0x00FFFFFF)
			continue
		}
		r := (p & 0xFF) * alpha / 255
		g := ((p >> 8) & 0xFF) * alpha / 255
		b := ((p >> 16) & 0xFF) * alpha / 255
		pixels[i] = alpha<<24 | b<<16 | g<<8 | r
	}

	dst := point{f.x, f.y}
	size := point{w, h}
	src := point{0, 0}
	blend := blendFunction{SourceConstantAlpha: 255, AlphaFormat: 1}
	procUpdateLayeredWindow.Call(f.wnd, screenDC,
		uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)),
		memDC, uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), 2)

	procSelectObject.Call(memDC, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(memDC)
	procReleaseDC.Call(0, screenDC)
}

func (a *app) drawFenceLetterTile(dc hdc, item DesktopEntry, x, y int32) {
	hsh := fnv.New32a()
	_, _ = hsh.Write([]byte(item.Path))
	c := tilePalette[int(hsh.Sum32())%len(tilePalette)]
	brush, _, _ := procCreateSolidBrush.Call(rgb(c[0], c[1], c[2]))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(c[0], c[1], c[2]))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+fenceIcon), uintptr(y+fenceIcon), 10, 10)
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
	letter := "?"
	for _, r := range item.Display {
		letter = strings.ToUpper(string(r))
		break
	}
	a.drawText(dc, letter, rect{x, y, x + fenceIcon, y + fenceIcon}, 20, rgb(255, 255, 255))
}

func (f *fence) itemAt(x, y int32) int {
	if f.collapsed || y < fenceTitleH {
		return -1
	}
	col := int(x-fencePad) / fenceCellW
	row := int(y-fenceTitleH)/fenceCellH + f.scroll
	if x < fencePad || col < 0 || col >= f.cols() || row < 0 {
		return -1
	}
	idx := row*f.cols() + col
	if idx >= len(f.items) {
		return -1
	}
	return idx
}

func fenceWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	f := a.fenceByWnd[h]
	if f == nil {
		r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
		return r
	}
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	switch message {
	case wmLButtonDown:
		if y < fenceTitleH {
			f.dragging = true
			f.dragDX, f.dragDY = x, y
			procSetCapture.Call(h)
		}
		return 0
	case wmMouseMove:
		if f.dragging {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			f.x, f.y = pt.X-f.dragDX, pt.Y-f.dragDY
			procSetWindowPos.Call(h, hwndBottom, uintptr(f.x), uintptr(f.y),
				0, 0, swpNoSize|swpNoActivate)
			return 0
		}
		if idx := f.itemAt(x, y); idx != f.hover {
			f.hover = idx
			a.paintFence(f)
		}
		tme := trackMouseEvent{Flags: 0x2, HwndTrack: h}
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmLButtonUp:
		if f.dragging {
			f.dragging = false
			procReleaseCapture.Call()
			if a.settings.FencePositions == nil {
				a.settings.FencePositions = map[string]FencePos{}
			}
			a.settings.FencePositions[f.group.ID] = FencePos{X: f.x, Y: f.y}
			_ = SaveSettings(a.settingsPath, a.settings)
			a.paintFence(f)
		}
		return 0
	case wmLButtonDbl:
		if y < fenceTitleH {
			f.dragging = false
			f.collapsed = !f.collapsed
			if a.settings.FenceCollapsed == nil {
				a.settings.FenceCollapsed = map[string]bool{}
			}
			a.settings.FenceCollapsed[f.group.ID] = f.collapsed
			_ = SaveSettings(a.settingsPath, a.settings)
			a.paintFence(f)
		} else if idx := f.itemAt(x, y); idx >= 0 {
			shellOpen(f.items[idx].Path)
		}
		return 0
	case wmMouseWheel:
		delta := int32(int16((wParam >> 16) & 0xFFFF))
		before := f.scroll
		maxScroll := f.rows() - f.visibleRows()
		if maxScroll < 0 {
			maxScroll = 0
		}
		if delta < 0 && f.scroll < maxScroll {
			f.scroll++
		} else if delta > 0 && f.scroll > 0 {
			f.scroll--
		}
		if f.scroll != before {
			a.paintFence(f)
		}
		return 0
	case wmMouseLeave:
		if f.hover != -1 {
			f.hover = -1
			a.paintFence(f)
		}
		return 0
	case wmRButtonUp:
		a.showTrayMenu()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}
