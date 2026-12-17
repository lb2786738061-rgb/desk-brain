//go:build windows

package main

import (
	"hash/fnv"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Bottom Dock: layered window, GDI glass painting, running-app enumeration
// (including UWP ApplicationFrameHost resolution), click activate/minimize.

// Compact Dock: 38px icons in a 54px bar that only wraps its icons.
// Dock-only (default):贴屏幕底部，the single bottom row. Dock-only
// off: floats just above the taskbar. The hover name lives in a
// transparent strip above the bar so it costs no permanent space.
const (
	dockIcon   = 38
	dockSlot   = 46
	dockPadX   = 10
	dockHeight = 54
	dockMargin = 6  // gap above taskbar/work-area bottom
	dockLabelH = 20 // transparent hover-label strip above the bar
	dockStripH = 3  // visible sliver left when auto-hidden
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

// refreshDock re-enumerates running apps every second, but repaints
// only when what would be painted actually changed (items or anchor
// geometry). Repainting the layered window every second regardless
// was needless churn next to the work-area broadcast jitter.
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
	wa := workArea()
	sw, sh := screenSize()
	sig := DockItemsSignature(a.dockItems) + "|" +
		strconv.Itoa(int(wa.Left)) + "," + strconv.Itoa(int(wa.Bottom)) + "," +
		strconv.Itoa(int(wa.W())) + "|" + strconv.Itoa(int(sw)) + "x" +
		strconv.Itoa(int(sh))
	if a.settings.DockOnlyEnabled() {
		sig += "|dock-only"
	}
	sig += "|" + CurrentTheme().ID // repaint in new colours on theme change
	if sig == a.dockSig {
		return // nothing visible changed: don't repaint/move the window
	}
	a.dockSig = sig
	a.paintDock()
}

func (a *app) createDock() {
	// Same WndProc as main; dispatch is by hwnd.
	if !registerClass("DeskBrainDock", sharedWndProc(), 0) {
		// class may already exist on re-entry; continue
	}
	a.dockWnd = createWindow(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
		wsPopup, "DeskBrainDock", "DeskBrain Dock", 0, 0, 200, dockLabelH+dockHeight)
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

// Four fixed buttons sit after the app icons so start, recycle bin,
// wallpaper and exit are findable without hunting the tray (the
// taskbar — and its Start button — is hidden in Dock-only mode):
// [apps...] [开始] [回收站] [壁纸] [退出].
const dockExtraButtons = 4

func (a *app) dockSlots() int { return len(a.dockItems) + dockExtraButtons }

// dockItemAt returns a slot index: <len(dockItems) is an app, then
// len(dockItems)+0 开始， +1 回收站， +2 壁纸， +3 退出.
func (a *app) dockItemAt(x int32) int {
	idx := int(x-dockPadX) / dockSlot
	if x < dockPadX || idx < 0 || idx >= a.dockSlots() {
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

// paintLayered renders a w*h per-pixel-alpha bitmap at (x,y) on the dock
// window. draw paints into memDC; alphaScale (0-100) fades the result for
// the auto-hide slide.
func (a *app) paintLayered(w, h, x, y int32, alphaScale int, draw func(memDC hdc, pixels []uint32)) {
	screenDC, _, _ := procGetDC.Call(0)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	var bits unsafe.Pointer
	bi := bitmapInfoHeader{Width: w, Height: -h, Planes: 1, BitCount: 32}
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
	draw(memDC, pixels)

	// Alpha fix-up + premultiply for UpdateLayeredWindow.
	for i, px := range pixels {
		alpha := px >> 24
		if alpha == 0 && px&0x00FFFFFF != 0 {
			alpha = 255
		}
		alpha = alpha * uint32(alphaScale) / 100
		if alpha == 0 {
			pixels[i] = 0
			continue
		}
		r := (px & 0xFF) * alpha / 255
		g := ((px >> 8) & 0xFF) * alpha / 255
		b := ((px >> 16) & 0xFF) * alpha / 255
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

func (a *app) paintDock() {
	if a.dockWnd == 0 {
		return
	}
	n := len(a.dockItems)
	w := dockWidth(a.dockSlots())
	wa := workArea()
	// Anchor: Dock-only贴屏幕底部 (work area already reserves the
	// Dock strip above it); otherwise sit above the taskbar.
	anchorBottom := wa.Bottom
	anchorLeft, anchorW := wa.Left, wa.W()
	if a.settings.DockOnlyEnabled() && a.settings.DockEnabled {
		sw, sh := screenSize()
		anchorBottom = sh
		anchorLeft, anchorW = 0, sw
	}
	x := anchorLeft + (anchorW-w)/2
	visualY := anchorBottom - dockHeight - dockMargin
	a.dockRect = rect{x, visualY, x + w, visualY + dockHeight}
	a.dockStripRect = rect{x, anchorBottom - dockStripH, x + w, anchorBottom}

	if a.dockReveal <= 0 {
		// Auto-hidden: only a 3px sliver at the bottom edge (screen
		// edge in Dock-only, just above the taskbar otherwise).
		// Hovering it / pushing the cursor to the bottom edge brings
		// the Dock back.
		a.paintLayered(w, dockStripH, x, anchorBottom-dockStripH, 100,
			func(memDC hdc, pixels []uint32) {
				brush, _, _ := procCreateSolidBrush.Call(uintptr(CurrentTheme().Accent.ColorRef()))
				r := rect{0, 0, w, dockStripH}
				procFillRect.Call(memDC, uintptr(unsafe.Pointer(&r)), brush)
				procDeleteObject.Call(brush)
				for i, px := range pixels {
					if px&0x00FFFFFF != 0 {
						pixels[i] = px | 140<<24
					}
				}
			})
		return
	}

	h := int32(dockLabelH + dockHeight)
	// Slide: as reveal goes 1->0 the bar sinks below the anchor edge.
	slide := int32((1 - a.dockReveal) * float64(dockHeight+dockMargin))
	y := visualY - dockLabelH + slide
	alphaScale := int(35 + 65*a.dockReveal)
	hover := a.hoverIndex
	a.paintLayered(w, h, x, y, alphaScale, func(memDC hdc, pixels []uint32) {
		// Glass background in the current theme's colours.
		th := CurrentTheme()
		bgBrush, _, _ := procCreateSolidBrush.Call(uintptr(th.DockBackground.ColorRef()))
		borderPen, _, _ := procCreatePen.Call(0, 1, uintptr(th.Border.ColorRef()))
		oldBrush, _, _ := procSelectObject.Call(memDC, bgBrush)
		oldPen, _, _ := procSelectObject.Call(memDC, borderPen)
		procRoundRect.Call(memDC, 0, dockLabelH, uintptr(w), uintptr(h), 16, 16)
		procSelectObject.Call(memDC, oldBrush)
		procSelectObject.Call(memDC, oldPen)
		procDeleteObject.Call(bgBrush)
		procDeleteObject.Call(borderPen)
		for i, px := range pixels {
			if px&0x00FFFFFF != 0 {
				pixels[i] = px | uint32(th.DockBackground.A)<<24
			}
		}

		// Hover name in the transparent strip above the bar.
		if hover >= 0 && hover < a.dockSlots() && a.dockReveal >= 1 {
			label := ""
			switch {
			case hover < n:
				label = a.dockItems[hover].Title
			case hover == n:
				label = "开始"
			case hover == n+1:
				label = "回收站"
			case hover == n+2:
				label = "换一张壁纸"
			default:
				label = "退出 DeskBrain"
			}
			title := []rune(label)
			if len(title) > 28 {
				title = append(title[:28], '…')
			}
			a.drawText(memDC, string(title), rect{4, 1, w - 4, dockLabelH}, 12, uintptr(th.Text.ColorRef()))
		}

		centerY := int32(dockLabelH + 24)
		for i, item := range a.dockItems {
			size := DockIconSize(i, hover)
			slotX := int32(dockPadX + i*dockSlot)
			iconX := slotX + (dockSlot-size)/2
			iconY := centerY - size/2
			if icon := a.iconFor(item.ExePath); icon != 0 {
				procDrawIconEx.Call(memDC, uintptr(iconX), uintptr(iconY), icon,
					uintptr(size), uintptr(size), 0, 0, 3) // DI_NORMAL
			} else {
				a.drawLetterTile(memDC, item, iconX, iconY, size)
			}
			if item.Running {
				cx := slotX + dockSlot/2
				cy := int32(dockLabelH + dockHeight - 6)
				dotColor := uintptr(th.TextDim.ColorRef())
				if item.Foreground {
					dotColor = uintptr(th.Accent.ColorRef())
				}
				brush, _, _ := procCreateSolidBrush.Call(dotColor)
				pen, _, _ := procCreatePen.Call(0, 1, dotColor)
				ob, _, _ := procSelectObject.Call(memDC, brush)
				op, _, _ := procSelectObject.Call(memDC, pen)
				procEllipse.Call(memDC, uintptr(cx-2), uintptr(cy-2),
					uintptr(cx+2), uintptr(cy+2))
				procSelectObject.Call(memDC, ob)
				procSelectObject.Call(memDC, op)
				procDeleteObject.Call(brush)
				procDeleteObject.Call(pen)
			}
		}

		// Separator, then the fixed [开始] [回收站] [壁纸] [退出] buttons.
		sepX := int32(dockPadX + n*dockSlot)
		sepPen, _, _ := procCreatePen.Call(0, 1, uintptr(th.Border.ColorRef()))
		op, _, _ := procSelectObject.Call(memDC, sepPen)
		procMoveToEx.Call(memDC, uintptr(sepX), uintptr(dockLabelH+10), 0)
		procLineTo.Call(memDC, uintptr(sepX), uintptr(dockLabelH+dockHeight-10))
		procSelectObject.Call(memDC, op)
		procDeleteObject.Call(sepPen)
		for b := 0; b < dockExtraButtons; b++ {
			slot := n + b
			size := DockIconSize(slot, hover)
			slotX := int32(dockPadX + slot*dockSlot)
			iconX := slotX + (dockSlot-size)/2
			iconY := centerY - size/2
			switch b {
			case 0:
				a.drawStartButton(memDC, iconX, iconY, size)
			case 1:
				a.drawRecycleButton(memDC, iconX, iconY, size)
			case 2:
				a.drawWallpaperButton(memDC, iconX, iconY, size)
			default:
				a.drawExitButton(memDC, iconX, iconY, size)
			}
		}
	})
}

// drawStartButton: accent rounded tile with a white four-pane
// window glyph (the Windows Start mark, drawn not copied).
func (a *app) drawStartButton(dc hdc, x, y, size int32) {
	accent := uintptr(CurrentTheme().Accent.ColorRef())
	brush, _, _ := procCreateSolidBrush.Call(accent)
	pen, _, _ := procCreatePen.Call(0, 1, accent)
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+size), uintptr(y+size), 10, 10)
	white, _, _ := procCreateSolidBrush.Call(rgb(255, 255, 255))
	procSelectObject.Call(dc, white)
	pane := size / 4
	gap := size / 12
	if gap < 2 {
		gap = 2
	}
	x0 := x + (size-pane*2-gap)/2
	y0 := y + (size-pane*2-gap)/2
	for row := int32(0); row < 2; row++ {
		for col := int32(0); col < 2; col++ {
			px := x0 + col*(pane+gap)
			py := y0 + row*(pane+gap)
			r := rect{px, py, px + pane, py + pane}
			procFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), white)
		}
	}
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(white)
}

// drawRecycleButton: green rounded tile with a white bin glyph
// (lid, tapered body, vertical ribs).
func (a *app) drawRecycleButton(dc hdc, x, y, size int32) {
	brush, _, _ := procCreateSolidBrush.Call(rgb(39, 150, 96))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(39, 150, 96))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+size), uintptr(y+size), 10, 10)
	white, _, _ := procCreateSolidBrush.Call(rgb(255, 255, 255))
	procSelectObject.Call(dc, white)
	// Lid + handle.
	lid := rect{x + size/5, y + size/4, x + size*4/5, y + size/4 + 3}
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&lid)), white)
	handle := rect{x + size*2/5, y + size/6, x + size*3/5, y + size/4}
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&handle)), white)
	// Body outline + ribs.
	ribPen, _, _ := procCreatePen.Call(0, 3, rgb(255, 255, 255))
	procSelectObject.Call(dc, ribPen)
	top := y + size/3
	bottom := y + size*5/6
	procMoveToEx.Call(dc, uintptr(x+size/4), uintptr(top), 0)
	procLineTo.Call(dc, uintptr(x+size/3), uintptr(bottom))
	procLineTo.Call(dc, uintptr(x+size*2/3), uintptr(bottom))
	procLineTo.Call(dc, uintptr(x+size*3/4), uintptr(top))
	procMoveToEx.Call(dc, uintptr(x+size*5/12), uintptr(top+3), 0)
	procLineTo.Call(dc, uintptr(x+size*5/12), uintptr(bottom-3))
	procMoveToEx.Call(dc, uintptr(x+size*7/12), uintptr(top+3), 0)
	procLineTo.Call(dc, uintptr(x+size*7/12), uintptr(bottom-3))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(white)
	procDeleteObject.Call(ribPen)
}

// drawWallpaperButton: teal rounded tile, sun + mountain glyph.
func (a *app) drawWallpaperButton(dc hdc, x, y, size int32) {
	brush, _, _ := procCreateSolidBrush.Call(rgb(18, 140, 160))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(18, 140, 160))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+size), uintptr(y+size), 10, 10)
	// Sun.
	sunBrush, _, _ := procCreateSolidBrush.Call(rgb(255, 214, 90))
	procSelectObject.Call(dc, sunBrush)
	sun := size / 5
	procEllipse.Call(dc, uintptr(x+size*3/5), uintptr(y+size/6),
		uintptr(x+size*3/5+sun), uintptr(y+size/6+sun))
	procDeleteObject.Call(sunBrush)
	// Mountain ridge.
	mtnPen, _, _ := procCreatePen.Call(0, 3, rgb(255, 255, 255))
	procSelectObject.Call(dc, mtnPen)
	procMoveToEx.Call(dc, uintptr(x+4), uintptr(y+size-7), 0)
	procLineTo.Call(dc, uintptr(x+size*2/5), uintptr(y+size*2/5))
	procLineTo.Call(dc, uintptr(x+size*3/5), uintptr(y+size*3/5))
	procLineTo.Call(dc, uintptr(x+size-4), uintptr(y+size-7))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(mtnPen)
}

// drawExitButton: dark-red disc with a white power glyph.
func (a *app) drawExitButton(dc hdc, x, y, size int32) {
	brush, _, _ := procCreateSolidBrush.Call(rgb(176, 48, 56))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(176, 48, 56))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procEllipse.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+size), uintptr(y+size))
	// Power ring (open at top) approximated with an ellipse outline
	// plus a vertical bar through the gap.
	nullBrush, _, _ := procCreateSolidBrush.Call(rgb(176, 48, 56))
	procSelectObject.Call(dc, nullBrush)
	ringPen, _, _ := procCreatePen.Call(0, 3, rgb(255, 255, 255))
	procSelectObject.Call(dc, ringPen)
	inset := size / 4
	procEllipse.Call(dc, uintptr(x+inset), uintptr(y+inset),
		uintptr(x+size-inset), uintptr(y+size-inset))
	procMoveToEx.Call(dc, uintptr(x+size/2), uintptr(y+size/5), 0)
	procLineTo.Call(dc, uintptr(x+size/2), uintptr(y+size/2))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(nullBrush)
	procDeleteObject.Call(ringPen)
}

func (a *app) drawLetterTile(dc hdc, item DockItem, x, y, size int32) {
	hsh := fnv.New32a()
	_, _ = hsh.Write([]byte(item.Key))
	c := tilePalette[int(hsh.Sum32())%len(tilePalette)]
	brush, _, _ := procCreateSolidBrush.Call(rgb(c[0], c[1], c[2]))
	pen, _, _ := procCreatePen.Call(0, 1, rgb(c[0], c[1], c[2]))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(x), uintptr(y),
		uintptr(x+size), uintptr(y+size), 10, 10)
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	letter := "?"
	for _, r := range item.Title {
		letter = strings.ToUpper(string(r))
		break
	}
	a.drawText(dc, letter, rect{x, y, x + size, y + size}, 19, rgb(255, 255, 255))
}

func (a *app) drawText(dc hdc, text string, r rect, size int32, color uintptr) {
	a.drawTextFlags(dc, text, r, size, color, 0x1|0x4|0x20|0x8000)
}

func (a *app) drawTextFlags(dc hdc, text string, r rect, size int32, color uintptr, flags uintptr) {
	font, _, _ := procCreateFontW.Call(
		uintptr(-size), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	old, _, _ := procSelectObject.Call(dc, font)
	procSetBkMode.Call(dc, 1) // TRANSPARENT
	procSetTextColor.Call(dc, color)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r)), flags)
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
		a.dockMouseIn = true
		a.dockLastInsideMs = tickMs()
		if a.dockReveal < 1 {
			a.dockReveal = 1 // hovering the strip/edge: come back now
			a.paintDock()
		}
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
		a.dockMouseIn = false
		a.dockLastInsideMs = tickMs()
		if a.hoverIndex != -1 {
			a.hoverIndex = -1
			a.paintDock()
		}
		return 0
	case wmLButtonUp:
		if a.dockReveal < 1 {
			a.dockReveal = 1
			a.dockLastInsideMs = tickMs()
			a.paintDock()
			return 0 // first click on the strip only reveals
		}
		x := int32(int16(lParam & 0xFFFF))
		idx := a.dockItemAt(x)
		switch idx {
		case len(a.dockItems):
			openStartMenu() // Dock start button (Win key)
			return 0
		case len(a.dockItems) + 1:
			openRecycleBin()
			return 0
		case len(a.dockItems) + 2:
			a.nextWallpaper() // Dock wallpaper button
			return 0
		case len(a.dockItems) + 3:
			a.quit() // Dock power button
			return 0
		}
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
