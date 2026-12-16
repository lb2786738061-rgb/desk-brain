//go:build windows

package main

import (
	"hash/fnv"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// Bottom Dock: layered window, GDI glass painting, running-app enumeration
// (including UWP ApplicationFrameHost resolution), click activate/minimize.

const (
	dockIcon   = 44
	dockSlot   = 58
	dockPadX   = 16
	dockHeight = 82
	dockMargin = 10 // gap above taskbar/work-area bottom
)

type winEntry struct {
	hwnd       hwnd
	title      string
	exePath    string
	minimized  bool
	foreground bool
}

// Win32 callbacks are created once and reused: syscall.NewCallback slots
// are never released, and enumeration runs every second.
var (
	enumState struct {
		fg      hwnd
		ownPID  uint32
		entries []winEntry
	}
	enumCallback    uintptr
	childState      struct{ exePath, title string }
	childCallback   uintptr
	wndProcCallback uintptr
)

func sharedWndProc() uintptr {
	if wndProcCallback == 0 {
		wndProcCallback = syscall.NewCallback(mainWndProc)
	}
	return wndProcCallback
}

func enumerateWindows() []winEntry {
	enumState.fg, _, _ = procGetForegroundWindow.Call()
	enumState.ownPID = uint32(os.Getpid())
	enumState.entries = nil
	if enumCallback == 0 {
		enumCallback = syscall.NewCallback(enumWindowProc)
	}
	procEnumWindows.Call(enumCallback, 0)
	return enumState.entries
}

func enumWindowProc(h hwnd, _ uintptr) uintptr {
	if windowPID(h) == enumState.ownPID {
		return 1
	}
	owner, _, _ := procGetWindow.Call(h, gwOwner)
	ex := exStyle(h)
	title := windowText(h)
	facts := WindowFacts{
		Visible:    isVisible(h),
		Cloaked:    isCloaked(h),
		ToolWindow: ex&wsExToolWindow != 0,
		AppWindow:  ex&wsExAppWindow != 0,
		HasOwner:   owner != 0,
		Title:      title,
		ClassName:  className(h),
	}
	if !ShouldListWindow(facts) {
		return 1
	}
	exe := processImagePath(windowPID(h))
	if IsUWPFrame(exe) {
		// Real app identity is the CoreWindow child's process.
		if childExe, childTitle := uwpChildInfo(h); childExe != "" {
			exe = childExe
			if strings.TrimSpace(title) == "" {
				title = childTitle
			}
		}
	}
	if exe == "" {
		exe = title // group by title when path is unresolvable
	}
	enumState.entries = append(enumState.entries, winEntry{
		hwnd: h, title: title, exePath: exe,
		minimized: isIconic(h), foreground: h == enumState.fg,
	})
	return 1
}

func uwpChildInfo(frame hwnd) (string, string) {
	childState.exePath, childState.title = "", ""
	if childCallback == 0 {
		childCallback = syscall.NewCallback(func(child hwnd, _ uintptr) uintptr {
			if className(child) == "Windows.UI.Core.CoreWindow" {
				if p := processImagePath(windowPID(child)); p != "" && !IsUWPFrame(p) {
					childState.exePath = p
					childState.title = windowText(child)
					return 0 // stop
				}
			}
			return 1
		})
	}
	procEnumChildWindows.Call(frame, childCallback, 0)
	return childState.exePath, childState.title
}

// refreshDock re-enumerates running apps and repaints. Called every second.
func (a *app) refreshDock() {
	if a.dockWnd == 0 {
		return
	}
	entries := enumerateWindows()
	byKey := map[string]*RunningApp{}
	rep := map[string]hwnd{}
	var order []string
	for _, e := range entries {
		key := appKey(e.exePath)
		r, ok := byKey[key]
		if !ok {
			r = &RunningApp{Key: key, Title: e.title, ExePath: e.exePath}
			byKey[key] = r
			rep[key] = e.hwnd
			order = append(order, key)
		}
		r.WindowCount++
		// Representative window: foreground > non-minimized > first.
		if e.foreground {
			r.Foreground = true
			r.Minimized = e.minimized
			r.Title = e.title
			rep[key] = e.hwnd
		} else if r.Minimized && !e.minimized && !r.Foreground {
			r.Minimized = false
			rep[key] = e.hwnd
		}
		if r.WindowCount == 1 {
			r.Minimized = e.minimized
		}
	}
	running := make([]RunningApp, 0, len(order))
	for _, k := range order {
		running = append(running, *byKey[k])
	}
	a.dockItems = MergeDockItems(a.settings.PinnedApps, running)
	a.dockWindows = rep
	a.paintDock()
}

func (a *app) createDock() {
	// Same WndProc as main; dispatch is by hwnd.
	if !registerClass("DeskBrainDock", sharedWndProc(), 0) {
		// class may already exist on re-entry; continue
	}
	a.dockWnd = createWindow(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
		wsPopup, "DeskBrainDock", "DeskBrain Dock", 0, 0, 200, dockHeight)
	if a.dockWnd != 0 {
		showWindow(a.dockWnd, swShow)
	}
}

func dockWidth(n int) int32 {
	if n < 1 {
		n = 1
	}
	return int32(dockPadX*2 + n*dockSlot)
}

func (a *app) dockItemAt(x int32) int {
	idx := int(x-dockPadX) / dockSlot
	if x < dockPadX || idx < 0 || idx >= len(a.dockItems) {
		return -1
	}
	return idx
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

func rgb(r, g, b byte) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func (a *app) iconFor(exePath string) uintptr {
	if icon, ok := a.iconCache[exePath]; ok {
		return icon
	}
	var large, small uintptr
	procExtractIconExW.Call(uintptr(unsafe.Pointer(utf16(exePath))), 0,
		uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	icon := large
	if icon == 0 {
		icon = small
	} else if small != 0 {
		procDestroyIcon.Call(small)
	}
	a.iconCache[exePath] = icon
	return icon
}

var tilePalette = [][3]byte{
	{88, 101, 242}, {235, 87, 87}, {39, 174, 96}, {242, 153, 74},
	{155, 81, 224}, {45, 156, 219}, {235, 87, 160}, {18, 184, 166},
}

func (a *app) paintDock() {
	if a.dockWnd == 0 {
		return
	}
	n := len(a.dockItems)
	w := dockWidth(n)
	h := int32(dockHeight)
	wa := workArea()
	x := wa.Left + (wa.W()-w)/2
	y := wa.Bottom - h - dockMargin

	screenDC, _, _ := procGetDC.Call(0)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	var bits unsafe.Pointer
	bi := bitmapInfoHeader{
		Width: w, Height: -h, Planes: 1, BitCount: 32,
	}
	bi.Size = uint32(unsafe.Sizeof(bi))
	bmp, _, _ := procCreateDIBSection.Call(screenDC,
		uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		procDeleteDC.Call(memDC)
		procReleaseDC.Call(0, screenDC)
		return
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	pixels := unsafe.Slice((*uint32)(bits), int(w*h))

	// Glass background: rounded rect, then give it translucent alpha.
	bgBrush, _, _ := procCreateSolidBrush.Call(rgb(28, 30, 38))
	borderPen, _, _ := procCreatePen.Call(0, 1, rgb(95, 100, 118))
	oldBrush, _, _ := procSelectObject.Call(memDC, bgBrush)
	oldPen, _, _ := procSelectObject.Call(memDC, borderPen)
	procRoundRect.Call(memDC, 0, 0, uintptr(w), uintptr(h), 22, 22)
	procSelectObject.Call(memDC, oldBrush)
	procSelectObject.Call(memDC, oldPen)
	procDeleteObject.Call(bgBrush)
	procDeleteObject.Call(borderPen)
	for i, p := range pixels {
		if p&0x00FFFFFF != 0 {
			pixels[i] = p | 205<<24
		}
	}

	// Hover label.
	if a.hoverIndex >= 0 && a.hoverIndex < n {
		a.drawText(memDC, a.dockItems[a.hoverIndex].Title,
			rect{8, 2, w - 8, 20}, 12, rgb(235, 238, 245))
	}

	iconY := int32(22)
	for i, item := range a.dockItems {
		slotX := int32(dockPadX + i*dockSlot)
		iconX := slotX + (dockSlot-dockIcon)/2
		if icon := a.iconFor(item.ExePath); icon != 0 {
			procDrawIconEx.Call(memDC, uintptr(iconX), uintptr(iconY), icon,
				dockIcon, dockIcon, 0, 0, 3) // DI_NORMAL
		} else {
			a.drawLetterTile(memDC, item, iconX, iconY)
		}
		if item.Running {
			cx := slotX + dockSlot/2
			dotColor := rgb(200, 205, 215)
			if item.Foreground {
				dotColor = rgb(80, 220, 140)
			}
			brush, _, _ := procCreateSolidBrush.Call(dotColor)
			pen, _, _ := procCreatePen.Call(0, 1, dotColor)
			ob, _, _ := procSelectObject.Call(memDC, brush)
			op, _, _ := procSelectObject.Call(memDC, pen)
			procEllipse.Call(memDC, uintptr(cx-3), uintptr(iconY+dockIcon+4),
				uintptr(cx+3), uintptr(iconY+dockIcon+10))
			procSelectObject.Call(memDC, ob)
			procSelectObject.Call(memDC, op)
			procDeleteObject.Call(brush)
			procDeleteObject.Call(pen)
		}
	}

	// Final alpha fix-up + premultiply for UpdateLayeredWindow.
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

	dst := point{x, y}
	size := point{w, h}
	src := point{0, 0}
	blend := blendFunction{SourceConstantAlpha: 255, AlphaFormat: 1} // AC_SRC_ALPHA
	procUpdateLayeredWindow.Call(a.dockWnd, screenDC,
		uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)),
		memDC, uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), 2) // ULW_ALPHA

	procSelectObject.Call(memDC, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(memDC)
	procReleaseDC.Call(0, screenDC)
}

func (a *app) drawLetterTile(dc hdc, item DockItem, x, y int32) {
	hsh := fnv.New32a()
	_, _ = hsh.Write([]byte(item.Key))
	c := tilePalette[int(hsh.Sum32())%len(tilePalette)]
	brush, _, _ := procCreateSolidBrush.Call(rgb(c[0], c[1], c[2]))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(c[0], c[1], c[2]))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+dockIcon), uintptr(y+dockIcon), 12, 12)
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	letter := "?"
	for _, r := range item.Title {
		letter = strings.ToUpper(string(r))
		break
	}
	a.drawText(dc, letter, rect{x, y, x + dockIcon, y + dockIcon}, 22, rgb(255, 255, 255))
}

func (a *app) drawText(dc hdc, text string, r rect, size int32, color uintptr) {
	font, _, _ := procCreateFontW.Call(
		uintptr(-size), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	old, _, _ := procSelectObject.Call(dc, font)
	procSetBkMode.Call(dc, 1) // TRANSPARENT
	procSetTextColor.Call(dc, color)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20|0x8000)
	procSelectObject.Call(dc, old)
	procDeleteObject.Call(font)
}

type trackMouseEvent struct {
	Size      uint32
	Flags     uint32
	HwndTrack hwnd
	HoverTime uint32
}

func dockWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch message {
	case wmMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		idx := a.dockItemAt(x)
		if idx != a.hoverIndex {
			a.hoverIndex = idx
			a.paintDock()
		}
		tme := trackMouseEvent{Flags: 0x2, HwndTrack: h} // TME_LEAVE
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		if a.hoverIndex != -1 {
			a.hoverIndex = -1
			a.paintDock()
		}
		return 0
	case wmLButtonUp:
		x := int32(int16(lParam & 0xFFFF))
		idx := a.dockItemAt(x)
		if idx >= 0 && idx < len(a.dockItems) {
			item := a.dockItems[idx]
			if target, ok := a.dockWindows[item.Key]; ok && item.Running {
				if DecideClick(item) == ClickMinimize {
					showWindow(target, swMinimize)
				} else {
					activateWindow(target)
				}
			} else if item.ExePath != "" {
				shellOpen(item.ExePath) // pinned but not running: launch
			}
			a.refreshDock()
		}
		return 0
	case wmRButtonUp:
		a.showTrayMenu()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}
