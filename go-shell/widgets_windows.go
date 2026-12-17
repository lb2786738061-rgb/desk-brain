//go:build windows

package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Desktop widget windows: semi-transparent glass, layered, parked at
// HWND_BOTTOM just above the wallpaper like the organizer fences,
// draggable by their title bar. Each widget is its own window with
// its own 1s timer that repaints only itself and only when its
// content signature changed — no taskbar/work-area polling anywhere
// near this code.
//
// Unlike fences these windows are activatable (no WS_EX_NOACTIVATE)
// because todo/notes/countdown need keyboard input; after every
// interaction they are sent back to HWND_BOTTOM so they never sit
// over the user's apps, while keyboard focus stays for typing.

var (
	procGetSystemTimes        = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx  = kernel32.NewProc("GlobalMemoryStatusEx")
	procMessageBeep           = user32.NewProc("MessageBeep")
	procSetFocus              = user32.NewProc("SetFocus")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
)

const (
	wmChar          = 0x0102
	wmKillFocus     = 0x0008
	wmWidgetRepaint = wmApp + 41
	widgetTimerID   = 41
	widgetTitleH    = 34

	dtLeft        = 0x0000
	dtCenter      = 0x0001
	dtRight       = 0x0002
	dtVCenter     = 0x0004
	dtWordBreak   = 0x0010
	dtSingleLine  = 0x0020
	dtNoPrefix    = 0x0800
	dtEndEllipsis = 0x8000
)

// Glass palette, matching the fences/Dock.
var (
	widgetBgColor     = rgb(26, 28, 36)
	widgetBorderColor = rgb(100, 106, 124)
	widgetTextColor   = rgb(240, 243, 250)
	widgetDimColor    = rgb(160, 166, 182)
	widgetAccentColor = rgb(96, 165, 250)
	widgetGreenColor  = rgb(80, 220, 140)
	widgetWarnColor   = rgb(235, 87, 87)
	widgetInputColor  = rgb(40, 44, 58)
	widgetHoverColor  = rgb(62, 68, 86)
)

func init() {
	widgetPlatformInit = func() { syncWidgetWindows(); syncIslandWindow() }
	widgetPlatformApply = func() { syncWidgetWindows(); syncIslandWindow() }
	widgetPlatformShutdown = func() { destroyAllWidgetWindows(); destroyIslandWindow() }
	widgetPlatformRepaint = repaintWidgetWindow
}

// repaintWidgetWindow is thread-safe: it only posts a message, the
// actual painting happens on the UI thread in the window proc.
func repaintWidgetWindow(name string) {
	// Snapshot handles under the lock: the weather fetch goroutine
	// calls this while the UI thread may create/destroy windows.
	widgetWinMu.Lock()
	var targets []hwnd
	island := hwnd(0)
	if islandWin != nil {
		island = islandWin.wnd
	}
	switch name {
	case "island":
	case "":
		for _, win := range widgetWindows {
			targets = append(targets, win.wnd)
		}
	default:
		if win := widgetWindows[name]; win != nil {
			targets = append(targets, win.wnd)
		}
	}
	widgetWinMu.Unlock()
	for _, h := range targets {
		if h != 0 {
			procPostMessageW.Call(h, wmWidgetRepaint, 0, 0)
		}
	}
	if (name == "island" || name == "") && island != 0 {
		procPostMessageW.Call(island, wmIslandRepaint, 0, 0)
	}
}

type widgetWindow struct {
	name string
	wnd  hwnd
	x, y int32
	w, h int32
	sig  string

	dragging   bool
	dragDX     int32
	dragDY     int32
	hoverClose bool

	editing          bool
	editField        int // countdown: 0 = title, 1 = date; todo: 0 = input
	editBuf          string
	editError        bool
	pendingSurrogate rune

	scroll int // todo: first visible row

	// sysmon samples
	havePrev                       bool
	prevIdle, prevKernel, prevUser uint64
	cpuOK                          bool
	cpuPct                         float64
	memUsed, memTotal              uint64
	memPct                         float64
}

var (
	// widgetWinMu guards widgetWindows and islandWin: window
	// creation/destruction happens on the UI thread, but repaint
	// requests arrive from the weather goroutine.
	widgetWinMu     sync.Mutex
	widgetWindows   = map[string]*widgetWindow{}
	widgetByWnd     = map[hwnd]*widgetWindow{}
	widgetWndProcCb uintptr
)

func lookupWidgetWindow(name string) *widgetWindow {
	widgetWinMu.Lock()
	defer widgetWinMu.Unlock()
	return widgetWindows[name]
}

func widgetSize(name string) (int32, int32) {
	switch name {
	case WidgetClock:
		return 280, 152
	case WidgetCalendar:
		return 308, 352
	case WidgetTodo:
		return 308, 356
	case WidgetNotes:
		return 308, 280
	case WidgetPomodoro:
		return 280, 214
	case WidgetSysmon:
		return 300, 196
	case WidgetCountdown:
		return 300, 224
	case WidgetWeather:
		return 300, 196
	}
	return 280, 180
}

// syncWidgetWindows creates/destroys widget windows to match the
// persisted switches. Called on InitWidgets and every toggle.
func syncWidgetWindows() {
	for _, name := range DesktopWidgetIDs() {
		win := lookupWidgetWindow(name)
		switch {
		case WidgetEnabled(name) && win == nil:
			createWidgetWindow(name)
		case !WidgetEnabled(name) && win != nil:
			destroyWidgetWindow(win)
		}
	}
}

func destroyAllWidgetWindows() {
	widgetWinMu.Lock()
	wins := make([]*widgetWindow, 0, len(widgetWindows))
	for _, win := range widgetWindows {
		wins = append(wins, win)
	}
	widgetWinMu.Unlock()
	for _, win := range wins {
		destroyWidgetWindow(win)
	}
}

func destroyWidgetWindow(win *widgetWindow) {
	if win.wnd != 0 {
		procKillTimer.Call(win.wnd, widgetTimerID)
		procDestroyWindow.Call(win.wnd)
		delete(widgetByWnd, win.wnd)
		win.wnd = 0
	}
	widgetWinMu.Lock()
	delete(widgetWindows, win.name)
	widgetWinMu.Unlock()
}

func createWidgetWindow(name string) {
	if widgetWndProcCb == 0 {
		widgetWndProcCb = syscall.NewCallback(widgetWndProc)
	}
	registerClassStyle("DeskBrainWidget", widgetWndProcCb, 0, csDblClks)
	w, h := widgetSize(name)
	x, y, saved := WidgetPosition(name)
	if !saved {
		x, y = defaultWidgetPos(w, h)
	}
	x, y = clampWidgetPos(x, y, w, h)
	win := &widgetWindow{name: name, x: x, y: y, w: w, h: h}
	win.wnd = createWindow(wsExLayered|wsExToolWindow, wsPopup,
		"DeskBrainWidget", "DeskBrain "+WidgetTitle(name), x, y, w, h)
	if win.wnd == 0 {
		return
	}
	widgetWinMu.Lock()
	widgetWindows[name] = win
	widgetWinMu.Unlock()
	widgetByWnd[win.wnd] = win
	if name == WidgetSysmon {
		sampleSysmon(win) // prime the CPU delta
	}
	paintWidget(win, true)
	showWindow(win.wnd, swShow)
	sendWidgetToBottom(win)
	procSetTimer.Call(win.wnd, widgetTimerID, 1000, 0)
	if name == WidgetWeather {
		maybeRequestWeather(false)
	}
}

// defaultWidgetPos stacks new widgets down the right edge of the
// work area, spilling into a second column when full.
func defaultWidgetPos(w, h int32) (int32, int32) {
	wa := workArea()
	x := wa.Right - w - 24
	y := wa.Top + 24
	widgetWinMu.Lock()
	for _, other := range widgetWindows {
		if other.x > wa.Right-420 && other.y+other.h+16 > y {
			y = other.y + other.h + 16
		}
	}
	widgetWinMu.Unlock()
	if y+h > wa.Bottom-24 {
		x -= w + 16
		y = wa.Top + 24
	}
	return x, y
}

func clampWidgetPos(x, y, w, h int32) (int32, int32) {
	wa := workArea()
	if x < wa.Left {
		x = wa.Left
	}
	if y < wa.Top {
		y = wa.Top
	}
	if x+w > wa.Right {
		x = wa.Right - w
	}
	if y+h > wa.Bottom {
		y = wa.Bottom - h
	}
	if x < wa.Left {
		x = wa.Left
	}
	if y < wa.Top {
		y = wa.Top
	}
	return x, y
}

// sendWidgetToBottom parks the widget above the wallpaper, below
// normal windows, without stealing activation.
func sendWidgetToBottom(win *widgetWindow) {
	procSetWindowPos.Call(win.wnd, hwndBottom,
		uintptr(win.x), uintptr(win.y), uintptr(win.w), uintptr(win.h),
		swpNoActivate)
}

// ---- Layered painting (shared with the island) ----

// paintLayeredWindow renders a w*h per-pixel-alpha bitmap at (x,y).
// draw paints into the memory DC; the alpha fix-up/premultiply is
// the same as the Dock/fences.
func paintLayeredWindow(wnd hwnd, x, y, w, h int32, draw func(dc hdc, pixels []uint32)) {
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
	draw(memDC, pixels)
	for i, px := range pixels {
		alpha := px >> 24
		if alpha == 0 && px&0x00FFFFFF != 0 {
			alpha = 255
		}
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
	blend := blendFunction{SourceConstantAlpha: 255, AlphaFormat: 1}
	procUpdateLayeredWindow.Call(wnd, screenDC,
		uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)),
		memDC, uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), 2) // ULW_ALPHA
	procSelectObject.Call(memDC, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(memDC)
	procReleaseDC.Call(0, screenDC)
}

// drawGlass fills the rounded glass background and stamps its alpha
// (190 for widgets like the fences, higher for the island).
func drawGlass(dc hdc, pixels []uint32, w, h, radius int32, alpha uint32, border uintptr) {
	roundRectFill(dc, rect{0, 0, w, h}, radius, widgetBgColor, border)
	for i, px := range pixels {
		if px&0x00FFFFFF != 0 {
			pixels[i] = px | alpha<<24
		}
	}
}

func widgetFont(size int32) uintptr {
	font, _, _ := procCreateFontW.Call(
		uintptr(-size), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	return font
}

func widgetDrawText(dc hdc, text string, r rect, size int32, color uintptr, flags uintptr) {
	font := widgetFont(size)
	old, _, _ := procSelectObject.Call(dc, font)
	procSetBkMode.Call(dc, 1) // TRANSPARENT
	procSetTextColor.Call(dc, color)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r)), flags|dtNoPrefix)
	procSelectObject.Call(dc, old)
	procDeleteObject.Call(font)
}

func widgetTextWidth(dc hdc, text string, size int32) int32 {
	font := widgetFont(size)
	old, _, _ := procSelectObject.Call(dc, font)
	var sz point
	units := utf16Slice(text)
	if len(units) > 1 {
		procGetTextExtentPoint32W.Call(dc,
			uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)-1),
			uintptr(unsafe.Pointer(&sz)))
	}
	procSelectObject.Call(dc, old)
	procDeleteObject.Call(font)
	return sz.X
}

func drawWidgetButton(dc hdc, r rect, label string, accent bool) {
	fill := widgetInputColor
	if accent {
		fill = widgetAccentColor
	}
	roundRectFill(dc, r, 10, fill, fill)
	color := widgetTextColor
	if accent {
		color = rgb(255, 255, 255)
	}
	widgetDrawText(dc, label, r, 14, color,
		dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
}

// drawProgressBar draws a rounded track + filled portion (0..1).
func drawProgressBar(dc hdc, r rect, frac float64, color uintptr) {
	roundRectFill(dc, r, (r.Bottom-r.Top)/2, widgetInputColor, widgetInputColor)
	if frac <= 0 {
		return
	}
	if frac > 1 {
		frac = 1
	}
	fw := int32(float64(r.W()) * frac)
	if fw < r.H() {
		fw = r.H()
	}
	roundRectFill(dc, rect{r.Left, r.Top, r.Left + fw, r.Bottom},
		(r.Bottom-r.Top)/2, color, color)
}

func pointInRect(x, y int32, r rect) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

// ---- Signatures: repaint only when visible content changes ----

func widgetSignature(win *widgetWindow, now time.Time) string {
	var b strings.Builder
	b.WriteString(win.name)
	if win.hoverClose {
		b.WriteString("|hoverClose")
	}
	if win.editing {
		// Cursor blink: one repaint per second while editing.
		fmt.Fprintf(&b, "|edit%d:%s:%d", win.editField, win.editBuf, now.Second()%2)
	}
	switch win.name {
	case WidgetClock:
		b.WriteString(now.Format("|2006-01-02 15:04:05"))
	case WidgetCalendar:
		b.WriteString(now.Format("|2006-01-02"))
	case WidgetTodo:
		fmt.Fprintf(&b, "|scroll%d", win.scroll)
		for _, it := range Todos() {
			fmt.Fprintf(&b, "|%d:%t:%s", it.ID, it.Done, it.Text)
		}
	case WidgetNotes:
		b.WriteString("|" + Notes())
	case WidgetPomodoro:
		p := PomodoroState()
		fmt.Fprintf(&b, "|%d:%t:%s:%d", p.Phase, p.Running, p.RemainingText(), p.Completed)
		if pomodoroFlashing(now) {
			fmt.Fprintf(&b, "|flash%d", now.Second()%2)
		}
	case WidgetSysmon:
		fmt.Fprintf(&b, "|cpu%.0f:%t|mem%.0f:%d/%d",
			win.cpuPct, win.cpuOK, win.memPct, win.memUsed, win.memTotal)
	case WidgetCountdown:
		title, target := Countdown()
		fmt.Fprintf(&b, "|%s|%s|%s|err%t", title, target,
			CountdownText(title, target, now), win.editError)
	case WidgetWeather:
		info, failed := Weather()
		fmt.Fprintf(&b, "|%t:%t:%s:%.1f:%d:%s", info.OK, failed,
			info.City, info.TempC, info.Code, info.FetchedAt.Format("15:04"))
	}
	return b.String()
}

func paintWidget(win *widgetWindow, force bool) {
	if win.wnd == 0 {
		return
	}
	now := time.Now()
	sig := widgetSignature(win, now)
	if !force && sig == win.sig {
		return
	}
	win.sig = sig
	w, h := win.w, win.h
	border := widgetBorderColor
	if win.name == WidgetPomodoro && pomodoroFlashing(now) && now.Second()%2 == 0 {
		border = widgetWarnColor
	}
	paintLayeredWindow(win.wnd, win.x, win.y, w, h,
		func(dc hdc, pixels []uint32) {
			drawGlass(dc, pixels, w, h, 18, 190, border)
			// Title bar: name left, close × right (click = switch off).
			widgetDrawText(dc, WidgetTitle(win.name),
				rect{14, 0, w - 44, widgetTitleH}, 14, widgetTextColor,
				dtLeft|dtVCenter|dtSingleLine)
			closeR := widgetCloseRect(w)
			if win.hoverClose {
				roundRectFill(dc, closeR, 8, widgetWarnColor, widgetWarnColor)
			}
			widgetDrawText(dc, "×", closeR, 16, widgetTextColor,
				dtCenter|dtVCenter|dtSingleLine)
			switch win.name {
			case WidgetClock:
				paintClockWidget(dc, win, now)
			case WidgetCalendar:
				paintCalendarWidget(dc, win, now)
			case WidgetTodo:
				paintTodoWidget(dc, win, now)
			case WidgetNotes:
				paintNotesWidget(dc, win, now)
			case WidgetPomodoro:
				paintPomodoroWidget(dc, win)
			case WidgetSysmon:
				paintSysmonWidget(dc, win)
			case WidgetCountdown:
				paintCountdownWidget(dc, win, now)
			case WidgetWeather:
				paintWeatherWidget(dc, win)
			}
		})
}

func widgetCloseRect(w int32) rect { return rect{w - 38, 4, w - 8, 30} }

func paintClockWidget(dc hdc, win *widgetWindow, now time.Time) {
	widgetDrawText(dc, now.Format("15:04:05"),
		rect{0, widgetTitleH + 2, win.w, widgetTitleH + 62}, 46, widgetTextColor,
		dtCenter|dtVCenter|dtSingleLine)
	date := fmt.Sprintf("%d年%d月%d日 %s",
		now.Year(), int(now.Month()), now.Day(), WeekdayCN(now))
	widgetDrawText(dc, date,
		rect{0, widgetTitleH + 64, win.w, widgetTitleH + 90}, 15, widgetDimColor,
		dtCenter|dtVCenter|dtSingleLine)
	if lunar := LunarDateText(now); lunar != "" {
		widgetDrawText(dc, "农历"+lunar,
			rect{0, widgetTitleH + 90, win.w, win.h - 6}, 14, widgetDimColor,
			dtCenter|dtVCenter|dtSingleLine)
	}
}

func paintCalendarWidget(dc hdc, win *widgetWindow, now time.Time) {
	year, month, today := now.Year(), now.Month(), now.Day()
	widgetDrawText(dc, fmt.Sprintf("%d年%d月", year, int(month)),
		rect{0, widgetTitleH, win.w, widgetTitleH + 30}, 18, widgetTextColor,
		dtCenter|dtVCenter|dtSingleLine)
	const pad = 12
	cellW := (win.w - pad*2) / 7
	headY := int32(widgetTitleH + 32)
	for i, name := range []string{"一", "二", "三", "四", "五", "六", "日"} {
		color := widgetDimColor
		if i >= 5 {
			color = rgb(235, 160, 120)
		}
		widgetDrawText(dc, name,
			rect{pad + int32(i)*cellW, headY, pad + int32(i+1)*cellW, headY + 22},
			13, color, dtCenter|dtVCenter|dtSingleLine)
	}
	gridY := headY + 24
	const cellH = 38
	for row, week := range MonthCalendarGrid(year, month) {
		for col, day := range week {
			if day == 0 {
				continue
			}
			cx := pad + int32(col)*cellW
			cy := gridY + int32(row)*cellH
			cell := rect{cx, cy, cx + cellW, cy + cellH}
			numColor := widgetTextColor
			lunarColor := widgetDimColor
			if day == today {
				roundRectFill(dc, rect{cx + 3, cy + 1, cx + cellW - 3, cy + cellH - 3},
					10, widgetAccentColor, widgetAccentColor)
				numColor = rgb(255, 255, 255)
				lunarColor = rgb(220, 232, 255)
			} else if col >= 5 {
				numColor = rgb(235, 160, 120)
			}
			widgetDrawText(dc, strconv.Itoa(day),
				rect{cell.Left, cy, cell.Right, cy + 22}, 15, numColor,
				dtCenter|dtVCenter|dtSingleLine)
			lunar := LunarCellText(time.Date(year, month, day, 0, 0, 0, 0, time.Local))
			widgetDrawText(dc, lunar,
				rect{cell.Left, cy + 21, cell.Right, cy + cellH}, 10, lunarColor,
				dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
		}
	}
	footer := fmt.Sprintf("今天 %d月%d日 %s", int(month), today, WeekdayCN(now))
	if lunar := LunarDateText(now); lunar != "" {
		footer += " · 农历" + lunar
	}
	widgetDrawText(dc, footer, rect{0, win.h - 30, win.w, win.h - 4}, 13,
		widgetDimColor, dtCenter|dtVCenter|dtSingleLine)
}

// ---- Todo layout (shared by paint + hit testing) ----

const (
	todoRowH    = 36
	todoVisible = 7
)

func todoRowRect(win *widgetWindow, visibleIdx int) rect {
	y := int32(widgetTitleH + 6 + visibleIdx*todoRowH)
	return rect{10, y, win.w - 10, y + todoRowH}
}

func todoInputRect(win *widgetWindow) rect {
	return rect{12, win.h - 52, win.w - 12, win.h - 12}
}

func paintTodoWidget(dc hdc, win *widgetWindow, now time.Time) {
	items := Todos()
	if win.scroll > len(items)-todoVisible {
		win.scroll = len(items) - todoVisible
	}
	if win.scroll < 0 {
		win.scroll = 0
	}
	if len(items) == 0 {
		widgetDrawText(dc, "暂无待办，在下方添加",
			rect{0, widgetTitleH + 30, win.w, widgetTitleH + 60}, 14,
			widgetDimColor, dtCenter|dtVCenter|dtSingleLine)
	}
	for vi := 0; vi < todoVisible && win.scroll+vi < len(items); vi++ {
		it := items[win.scroll+vi]
		row := todoRowRect(win, vi)
		// Checkbox.
		box := rect{row.Left + 4, row.Top + 8, row.Left + 24, row.Top + 28}
		if it.Done {
			roundRectFill(dc, box, 6, widgetGreenColor, widgetGreenColor)
			widgetDrawText(dc, "✓", box, 14, rgb(255, 255, 255),
				dtCenter|dtVCenter|dtSingleLine)
		} else {
			roundRectFill(dc, box, 6, widgetInputColor, widgetBorderColor)
		}
		textColor := widgetTextColor
		if it.Done {
			textColor = widgetDimColor
		}
		textR := rect{row.Left + 32, row.Top, row.Right - 30, row.Bottom}
		widgetDrawText(dc, it.Text, textR, 15, textColor,
			dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		if it.Done {
			pen, _, _ := procCreatePen.Call(0, 1, widgetDimColor)
			op, _, _ := procSelectObject.Call(dc, pen)
			midY := (row.Top + row.Bottom) / 2
			procMoveToEx.Call(dc, uintptr(textR.Left), uintptr(midY), 0)
			procLineTo.Call(dc, uintptr(textR.Left+widgetTextWidth(dc, it.Text, 15)),
				uintptr(midY))
			procSelectObject.Call(dc, op)
			procDeleteObject.Call(pen)
		}
		widgetDrawText(dc, "×",
			rect{row.Right - 30, row.Top, row.Right, row.Bottom}, 15,
			widgetDimColor, dtCenter|dtVCenter|dtSingleLine)
	}
	if len(items) > todoVisible {
		widgetDrawText(dc, fmt.Sprintf("滚轮查看更多（共 %d 项）", len(items)),
			rect{0, win.h - 74, win.w, win.h - 54}, 11, widgetDimColor,
			dtCenter|dtVCenter|dtSingleLine)
	}
	// Input box.
	inputR := todoInputRect(win)
	border := widgetBorderColor
	if win.editing {
		border = widgetAccentColor
	}
	roundRectFill(dc, inputR, 10, widgetInputColor, border)
	text, color := win.editBuf, widgetTextColor
	if text == "" && !win.editing {
		text, color = "输入待办，回车添加", widgetDimColor
	}
	if win.editing && now.Second()%2 == 0 {
		text += "|"
	}
	widgetDrawText(dc, text,
		rect{inputR.Left + 12, inputR.Top, inputR.Right - 8, inputR.Bottom},
		14, color, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
}

// ---- Notes ----

func notesTextRect(win *widgetWindow) rect {
	return rect{14, widgetTitleH + 8, win.w - 14, win.h - 12}
}

// wrapNotesText wraps by measured pixel width so Chinese and Latin
// text both fit the box.
func wrapNotesText(dc hdc, text string, maxW int32, size int32) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		line := ""
		for _, r := range para {
			if line != "" && widgetTextWidth(dc, line+string(r), size) > maxW {
				lines = append(lines, line)
				line = string(r)
			} else {
				line += string(r)
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func paintNotesWidget(dc hdc, win *widgetWindow, now time.Time) {
	r := notesTextRect(win)
	text := Notes()
	if text == "" && !win.editing {
		widgetDrawText(dc, "点击这里写便签…", r, 14, widgetDimColor,
			dtLeft|dtSingleLine)
		return
	}
	if win.editing && now.Second()%2 == 0 {
		text += "|"
	}
	const lineH = 21
	lines := wrapNotesText(dc, text, r.W(), 14)
	maxLines := int(r.H()) / lineH
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:] // tail: where typing happens
	}
	for i, line := range lines {
		y := r.Top + int32(i*lineH)
		widgetDrawText(dc, line, rect{r.Left, y, r.Right, y + lineH}, 14,
			widgetTextColor, dtLeft|dtVCenter|dtSingleLine)
	}
}

// ---- Pomodoro ----

func pomodoroButtonRects(win *widgetWindow) (toggle, reset rect) {
	y := win.h - 92
	return rect{16, y, win.w/2 - 6, y + 40},
		rect{win.w/2 + 6, y, win.w - 16, y + 40}
}

func paintPomodoroWidget(dc hdc, win *widgetWindow) {
	p := PomodoroState()
	status := "未开始"
	switch {
	case p.Phase == PomodoroFocus && p.Running:
		status = "专注中"
	case p.Phase == PomodoroFocus:
		status = "专注已暂停"
	case p.Phase == PomodoroBreak && p.Running:
		status = "休息中"
	case p.Phase == PomodoroBreak:
		status = "休息已暂停"
	}
	widgetDrawText(dc, status, rect{0, widgetTitleH + 2, win.w, widgetTitleH + 26},
		14, widgetDimColor, dtCenter|dtVCenter|dtSingleLine)
	widgetDrawText(dc, p.RemainingText(),
		rect{0, widgetTitleH + 24, win.w, widgetTitleH + 78}, 44, widgetTextColor,
		dtCenter|dtVCenter|dtSingleLine)
	barColor := widgetAccentColor
	if p.Phase == PomodoroBreak {
		barColor = widgetGreenColor
	}
	drawProgressBar(dc, rect{16, win.h - 108, win.w - 16, win.h - 100},
		p.Progress(), barColor)
	toggleR, resetR := pomodoroButtonRects(win)
	label := "开始"
	if p.Running {
		label = "暂停"
	} else if p.Active() {
		label = "继续"
	}
	drawWidgetButton(dc, toggleR, label, true)
	drawWidgetButton(dc, resetR, "重置", false)
	widgetDrawText(dc, fmt.Sprintf("已完成 %d 个番茄", p.Completed),
		rect{0, win.h - 44, win.w, win.h - 14}, 13, widgetDimColor,
		dtCenter|dtVCenter|dtSingleLine)
}

// ---- System monitor ----

type sysmonFileTime struct{ Low, High uint32 }

func (f sysmonFileTime) u64() uint64 { return uint64(f.High)<<32 | uint64(f.Low) }

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// sampleSysmon reads real CPU times and physical memory. CPU% is
// the busy fraction since the previous sample (GetSystemTimes
// delta), never an invented number.
func sampleSysmon(win *widgetWindow) {
	var idle, kernel, user sysmonFileTime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)))
	if r != 0 {
		if win.havePrev {
			win.cpuPct, win.cpuOK = CPUPercent(
				win.prevIdle, win.prevKernel, win.prevUser,
				idle.u64(), kernel.u64(), user.u64())
		}
		win.prevIdle, win.prevKernel, win.prevUser =
			idle.u64(), kernel.u64(), user.u64()
		win.havePrev = true
	}
	var mem memoryStatusEx
	mem.Length = uint32(unsafe.Sizeof(mem))
	if r, _, _ := procGlobalMemoryStatusEx.Call(
		uintptr(unsafe.Pointer(&mem))); r != 0 && mem.TotalPhys > 0 {
		win.memTotal = mem.TotalPhys
		win.memUsed = mem.TotalPhys - mem.AvailPhys
		win.memPct = MemoryPercent(win.memUsed, win.memTotal)
	}
}

func paintSysmonWidget(dc hdc, win *widgetWindow) {
	y := int32(widgetTitleH + 10)
	cpuText := "采样中…"
	if win.cpuOK {
		cpuText = fmt.Sprintf("%.0f%%", win.cpuPct)
	}
	widgetDrawText(dc, "CPU", rect{16, y, 120, y + 26}, 15, widgetDimColor,
		dtLeft|dtVCenter|dtSingleLine)
	widgetDrawText(dc, cpuText, rect{win.w - 116, y, win.w - 16, y + 26}, 17,
		widgetTextColor, dtRight|dtVCenter|dtSingleLine)
	drawProgressBar(dc, rect{16, y + 30, win.w - 16, y + 40},
		win.cpuPct/100, widgetAccentColor)

	y += 56
	widgetDrawText(dc, "内存", rect{16, y, 120, y + 26}, 15, widgetDimColor,
		dtLeft|dtVCenter|dtSingleLine)
	widgetDrawText(dc, fmt.Sprintf("%.0f%%", win.memPct),
		rect{win.w - 116, y, win.w - 16, y + 26}, 17, widgetTextColor,
		dtRight|dtVCenter|dtSingleLine)
	drawProgressBar(dc, rect{16, y + 30, win.w - 16, y + 40},
		win.memPct/100, widgetGreenColor)

	detail := ""
	if win.memTotal > 0 {
		detail = fmt.Sprintf("已用 %s / 共 %s",
			FormatBytes(win.memUsed), FormatBytes(win.memTotal))
	}
	widgetDrawText(dc, detail, rect{16, win.h - 36, win.w - 16, win.h - 10},
		13, widgetDimColor, dtLeft|dtVCenter|dtSingleLine)
}

// ---- Countdown ----

func countdownTitleRect(win *widgetWindow) rect {
	return rect{12, widgetTitleH + 64, win.w - 12, widgetTitleH + 92}
}

func countdownInputRect(win *widgetWindow) rect {
	return rect{12, win.h - 96, win.w - 92, win.h - 58}
}

func countdownSetRect(win *widgetWindow) rect {
	return rect{win.w - 84, win.h - 96, win.w - 12, win.h - 58}
}

func paintCountdownWidget(dc hdc, win *widgetWindow, now time.Time) {
	title, target := Countdown()
	big := "未设置"
	if t, err := ParseCountdownDate(target); err == nil {
		d := CountdownDays(t, now)
		switch {
		case d > 0:
			big = fmt.Sprintf("%d 天", d)
		case d == 0:
			big = "就是今天"
		default:
			big = fmt.Sprintf("已过 %d 天", -d)
		}
	}
	widgetDrawText(dc, big, rect{0, widgetTitleH + 4, win.w, widgetTitleH + 62},
		40, widgetTextColor, dtCenter|dtVCenter|dtSingleLine)

	// Title line: click to rename.
	titleR := countdownTitleRect(win)
	if win.editing && win.editField == 0 {
		roundRectFill(dc, titleR, 8, widgetInputColor, widgetAccentColor)
		text := win.editBuf
		if now.Second()%2 == 0 {
			text += "|"
		}
		widgetDrawText(dc, text,
			rect{titleR.Left + 10, titleR.Top, titleR.Right - 6, titleR.Bottom},
			15, widgetTextColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	} else {
		widgetDrawText(dc, CountdownText(title, target, now), titleR, 15,
			widgetDimColor, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
	}

	// Date input + set button.
	inputR := countdownInputRect(win)
	border := widgetBorderColor
	if win.editing && win.editField == 1 {
		border = widgetAccentColor
	}
	roundRectFill(dc, inputR, 10, widgetInputColor, border)
	text, color := target, widgetTextColor
	if win.editing && win.editField == 1 {
		text = win.editBuf
		if now.Second()%2 == 0 {
			text += "|"
		}
	} else if text == "" {
		text, color = "2027-01-01", widgetDimColor
	}
	widgetDrawText(dc, text,
		rect{inputR.Left + 12, inputR.Top, inputR.Right - 6, inputR.Bottom},
		14, color, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	drawWidgetButton(dc, countdownSetRect(win), "设置", true)

	hint := "输入目标日期后点设置；点击上方文字可改名"
	hintColor := widgetDimColor
	if win.editError {
		hint, hintColor = "日期格式不对，要像 2027-01-01", widgetWarnColor
	}
	widgetDrawText(dc, hint, rect{0, win.h - 50, win.w, win.h - 16}, 12,
		hintColor, dtCenter|dtVCenter|dtSingleLine)
}

// ---- Weather ----

func weatherRefreshRect(win *widgetWindow) rect {
	return rect{win.w - 84, win.h - 52, win.w - 16, win.h - 16}
}

func paintWeatherWidget(dc hdc, win *widgetWindow) {
	info, failed := Weather()
	city, _, _ := WeatherLocation()
	if !info.OK {
		msg := "正在获取天气…"
		if failed {
			msg = "天气不可用（无网络）"
		}
		widgetDrawText(dc, city, rect{16, widgetTitleH + 8, win.w - 16, widgetTitleH + 36},
			16, widgetDimColor, dtLeft|dtVCenter|dtSingleLine)
		widgetDrawText(dc, msg, rect{16, widgetTitleH + 40, win.w - 16, widgetTitleH + 76},
			19, widgetTextColor, dtLeft|dtVCenter|dtSingleLine)
	} else {
		widgetDrawText(dc, info.City,
			rect{16, widgetTitleH + 6, win.w - 16, widgetTitleH + 34}, 16,
			widgetDimColor, dtLeft|dtVCenter|dtSingleLine)
		widgetDrawText(dc, fmt.Sprintf("%.1f°C", info.TempC),
			rect{16, widgetTitleH + 32, 180, widgetTitleH + 88}, 40,
			widgetTextColor, dtLeft|dtVCenter|dtSingleLine)
		widgetDrawText(dc, WeatherCodeText(info.Code),
			rect{176, widgetTitleH + 44, win.w - 12, widgetTitleH + 80}, 19,
			widgetTextColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		updated := "更新于 " + info.FetchedAt.Format("15:04")
		if failed {
			updated += "（网络中断，显示上次数据）"
		}
		widgetDrawText(dc, updated, rect{16, win.h - 48, win.w - 92, win.h - 16},
			12, widgetDimColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	drawWidgetButton(dc, weatherRefreshRect(win), "刷新", false)
}

// ---- Window proc / interaction ----

func beepPomodoroDone() {
	procMessageBeep.Call(0x40) // MB_ICONASTERISK
}

// tickWidget runs on the widget's own 1s timer: advance shared
// state, sample real data, repaint only if the signature changed.
func tickWidget(win *widgetWindow) {
	now := time.Now()
	if win.name == WidgetPomodoro {
		if ev := advancePomodoro(now); ev != PomodoroNoEvent {
			beepPomodoroDone()
			repaintWidgetWindow("island")
		}
	}
	if win.name == WidgetSysmon {
		sampleSysmon(win)
	}
	if win.name == WidgetWeather {
		maybeRequestWeather(false) // cache/retry gated inside
	}
	// Resolution changed under us: pull the widget back on screen.
	if cx, cy := clampWidgetPos(win.x, win.y, win.w, win.h); cx != win.x || cy != win.y {
		win.x, win.y = cx, cy
		sendWidgetToBottom(win)
		SetWidgetPosition(win.name, win.x, win.y)
		win.sig = "" // position changed: force one repaint at the new spot
	}
	paintWidget(win, false)
}

func widgetWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	win := widgetByWnd[h]
	if win == nil {
		r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
		return r
	}
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	switch message {
	case wmTimer:
		if wParam == widgetTimerID {
			tickWidget(win)
		}
		return 0
	case wmWidgetRepaint:
		paintWidget(win, false)
		return 0
	case wmClose:
		ToggleWidget(win.name) // destroys this window via sync
		return 0
	case wmDestroy:
		procKillTimer.Call(h, widgetTimerID)
		delete(widgetByWnd, h)
		widgetWinMu.Lock()
		if widgetWindows[win.name] == win {
			delete(widgetWindows, win.name)
		}
		widgetWinMu.Unlock()
		return 0
	case wmLButtonDown:
		widgetMouseDown(win, x, y)
		return 0
	case wmMouseMove:
		if win.dragging {
			pt := cursorPos()
			win.x, win.y = pt.X-win.dragDX, pt.Y-win.dragDY
			procSetWindowPos.Call(h, hwndBottom,
				uintptr(win.x), uintptr(win.y), 0, 0, swpNoSize|swpNoActivate)
			return 0
		}
		if hover := pointInRect(x, y, widgetCloseRect(win.w)); hover != win.hoverClose {
			win.hoverClose = hover
			paintWidget(win, false)
		}
		tme := trackMouseEvent{Flags: 0x2, HwndTrack: h} // TME_LEAVE
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		if win.hoverClose {
			win.hoverClose = false
			paintWidget(win, false)
		}
		return 0
	case wmLButtonUp:
		if win.dragging {
			win.dragging = false
			procReleaseCapture.Call()
			win.x, win.y = clampWidgetPos(win.x, win.y, win.w, win.h)
			SetWidgetPosition(win.name, win.x, win.y)
			sendWidgetToBottom(win)
			win.sig = ""
			paintWidget(win, false)
		}
		return 0
	case wmMouseWheel:
		if win.name == WidgetTodo {
			delta := int32(int16((wParam >> 16) & 0xFFFF))
			if delta < 0 {
				win.scroll++
			} else if delta > 0 && win.scroll > 0 {
				win.scroll--
			}
			paintWidget(win, false)
		}
		return 0
	case wmChar:
		widgetChar(win, rune(wParam))
		return 0
	case wmKeyDown:
		if wParam == vkEscape && win.editing {
			win.editing = false
			win.editError = false
			paintWidget(win, false)
		}
		return 0
	case wmKillFocus:
		if win.editing {
			win.editing = false
			win.editError = false
			paintWidget(win, false)
		}
		return 0
	case wmRButtonUp:
		if theApp != nil {
			theApp.showTrayMenu()
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

func widgetStartEdit(win *widgetWindow, field int, buf string) {
	win.editing = true
	win.editField = field
	win.editBuf = buf
	win.editError = false
	procSetFocus.Call(win.wnd)
	sendWidgetToBottom(win) // stay on the desktop layer while typing
	paintWidget(win, false)
}

func widgetMouseDown(win *widgetWindow, x, y int32) {
	if pointInRect(x, y, widgetCloseRect(win.w)) {
		procPostMessageW.Call(win.wnd, wmClose, 0, 0)
		return
	}
	if y < widgetTitleH {
		win.dragging = true
		win.dragDX, win.dragDY = x, y
		procSetCapture.Call(win.wnd)
		return
	}
	switch win.name {
	case WidgetTodo:
		items := Todos()
		for vi := 0; vi < todoVisible && win.scroll+vi < len(items); vi++ {
			row := todoRowRect(win, vi)
			if !pointInRect(x, y, row) {
				continue
			}
			if x >= row.Right-30 {
				DeleteTodo(items[win.scroll+vi].ID)
			} else {
				ToggleTodo(items[win.scroll+vi].ID)
			}
			paintWidget(win, false)
			sendWidgetToBottom(win)
			return
		}
		if pointInRect(x, y, todoInputRect(win)) {
			widgetStartEdit(win, 0, win.editBuf)
			return
		}
	case WidgetNotes:
		if pointInRect(x, y, notesTextRect(win)) {
			widgetStartEdit(win, 0, "")
			return
		}
	case WidgetPomodoro:
		toggleR, resetR := pomodoroButtonRects(win)
		if pointInRect(x, y, toggleR) {
			PomodoroToggle()
		} else if pointInRect(x, y, resetR) {
			PomodoroReset()
		} else {
			break
		}
		paintWidget(win, false)
		sendWidgetToBottom(win)
		return
	case WidgetCountdown:
		title, target := Countdown()
		switch {
		case pointInRect(x, y, countdownTitleRect(win)):
			widgetStartEdit(win, 0, title)
			return
		case pointInRect(x, y, countdownInputRect(win)):
			widgetStartEdit(win, 1, target)
			return
		case pointInRect(x, y, countdownSetRect(win)):
			commitCountdown(win)
			sendWidgetToBottom(win)
			return
		}
	case WidgetWeather:
		if pointInRect(x, y, weatherRefreshRect(win)) {
			RefreshWeather()
			sendWidgetToBottom(win)
			return
		}
	}
	// Clicked elsewhere on the widget: end editing, stay at bottom.
	if win.editing {
		win.editing = false
		win.editError = false
		paintWidget(win, false)
	}
	sendWidgetToBottom(win)
}

// commitCountdown applies the date input (or the stored target when
// the user just clicked 设置）.
func commitCountdown(win *widgetWindow) {
	title, target := Countdown()
	if win.editing && win.editField == 1 {
		target = win.editBuf
	}
	if SetCountdown(title, target) {
		win.editing = false
		win.editError = false
	} else {
		win.editing = true
		win.editField = 1
		win.editBuf = target
		win.editError = true
		procSetFocus.Call(win.wnd)
	}
	paintWidget(win, false)
}

func dropLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}

// widgetChar handles WM_CHAR for the editable widgets. Notes edit
// the persisted text directly (cursor at the end); todo/countdown
// edit a buffer committed with Enter.
func widgetChar(win *widgetWindow, ch rune) {
	if !win.editing {
		return
	}
	// Combine UTF-16 surrogate pairs (emoji etc.).
	if ch >= 0xD800 && ch <= 0xDBFF {
		win.pendingSurrogate = ch
		return
	}
	if ch >= 0xDC00 && ch <= 0xDFFF && win.pendingSurrogate != 0 {
		ch = 0x10000 + (win.pendingSurrogate-0xD800)<<10 + (ch - 0xDC00)
		win.pendingSurrogate = 0
	} else {
		win.pendingSurrogate = 0
	}

	switch win.name {
	case WidgetNotes:
		text := Notes()
		switch {
		case ch == '\r':
			text += "\n"
		case ch == '\b':
			text = dropLastRune(text)
		case ch == '\t':
			text += "  "
		case ch >= ' ' && len([]rune(text)) < 4000:
			text += string(ch)
		default:
			return
		}
		SetNotes(text) // persists + posts repaint
		paintWidget(win, false)
	case WidgetTodo:
		switch {
		case ch == '\r':
			if AddTodo(win.editBuf) {
				win.editBuf = ""
				// Jump to the end so the new item is visible.
				if n := len(Todos()); n > todoVisible {
					win.scroll = n - todoVisible
				}
			}
		case ch == '\b':
			win.editBuf = dropLastRune(win.editBuf)
		case ch >= ' ' && len([]rune(win.editBuf)) < 200:
			win.editBuf += string(ch)
		default:
			return
		}
		paintWidget(win, false)
	case WidgetCountdown:
		switch {
		case ch == '\r':
			if win.editField == 0 {
				_, target := Countdown()
				if target == "" {
					target = time.Now().Format("2006-01-02")
				}
				SetCountdown(win.editBuf, target)
				win.editing = false
			} else {
				commitCountdown(win)
				return
			}
		case ch == '\b':
			win.editBuf = dropLastRune(win.editBuf)
			win.editError = false
		case ch >= ' ' && len([]rune(win.editBuf)) < 64:
			win.editBuf += string(ch)
			win.editError = false
		default:
			return
		}
		paintWidget(win, false)
	}
}
