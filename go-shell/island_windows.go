//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Dynamic Island: a top-center capsule, always on top, never
// activating (media/volume buttons inject global keys, so focus
// must stay with the user's app). Collapsed it shows the time,
// pomodoro state while a session is active, and media/volume
// buttons; hovering expands it with date + lunar, pending todos,
// battery, network and weather. Its 1s timer repaints only itself
// and only when the content signature changed.

var (
	procGetSystemPowerStatus      = kernel32.NewProc("GetSystemPowerStatus")
	wininet                       = syscall.NewLazyDLL("wininet.dll")
	procInternetGetConnectedState = wininet.NewProc("InternetGetConnectedState")
)

const (
	wmIslandRepaint = wmApp + 42
	islandTimerID   = 42

	islandCollapsedW = 404
	islandCollapsedH = 46
	islandExpandedW  = 464
	islandExpandedH  = 138
	islandTopY       = 8
	islandBtnW       = 38
)

// Island buttons, left to right.
const (
	islandBtnPrev = iota
	islandBtnPlayPause
	islandBtnNext
	islandBtnVolDown
	islandBtnVolUp
	islandBtnCount
)

type islandWindow struct {
	wnd      hwnd
	x, y     int32
	w, h     int32
	expanded bool
	hoverBtn int
	sig      string

	batteryText string
	networkText string
}

var (
	islandWin       *islandWindow
	islandWndProcCb uintptr
)

func syncIslandWindow() {
	widgetWinMu.Lock()
	exists := islandWin != nil
	widgetWinMu.Unlock()
	switch {
	case IslandEnabled() && !exists:
		createIslandWindow()
	case !IslandEnabled() && exists:
		destroyIslandWindow()
	}
}

func createIslandWindow() {
	if islandWndProcCb == 0 {
		islandWndProcCb = syscall.NewCallback(islandWndProc)
	}
	registerClassStyle("DeskBrainIsland", islandWndProcCb, 0, csDblClks)
	win := &islandWindow{hoverBtn: -1, w: islandCollapsedW, h: islandCollapsedH}
	win.wnd = createWindow(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
		wsPopup, "DeskBrainIsland", "DeskBrain 灵动岛", 0, islandTopY, win.w, win.h)
	if win.wnd == 0 {
		return
	}
	widgetWinMu.Lock()
	islandWin = win
	widgetWinMu.Unlock()
	sampleIslandStatus(win)
	layoutIsland(win)
	paintIsland(win, true)
	showWindow(win.wnd, swShow)
	procSetWindowPos.Call(win.wnd, hwndTopmost,
		uintptr(win.x), uintptr(win.y), uintptr(win.w), uintptr(win.h),
		swpNoActivate)
	procSetTimer.Call(win.wnd, islandTimerID, 1000, 0)
}

func destroyIslandWindow() {
	widgetWinMu.Lock()
	win := islandWin
	islandWin = nil
	widgetWinMu.Unlock()
	if win == nil {
		return
	}
	if win.wnd != 0 {
		procKillTimer.Call(win.wnd, islandTimerID)
		procDestroyWindow.Call(win.wnd)
	}
}

// layoutIsland sizes/centers the capsule for its expanded state.
func layoutIsland(win *islandWindow) {
	if win.expanded {
		win.w, win.h = islandExpandedW, islandExpandedH
	} else {
		win.w, win.h = islandCollapsedW, islandCollapsedH
	}
	sw, _ := screenSize()
	win.x = (sw - win.w) / 2
	win.y = islandTopY
}

func islandButtonRect(win *islandWindow, btn int) rect {
	// Buttons hug the right edge of the top row.
	x := win.w - 10 - int32(islandBtnCount-btn)*islandBtnW
	return rect{x, 5, x + islandBtnW, islandCollapsedH - 5}
}

func islandButtonAt(win *islandWindow, x, y int32) int {
	for btn := 0; btn < islandBtnCount; btn++ {
		if pointInRect(x, y, islandButtonRect(win, btn)) {
			return btn
		}
	}
	return -1
}

// ---- Battery / network (real system state) ----

type systemPowerStatus struct {
	ACLineStatus        byte // 0 offline, 1 online, 255 unknown
	BatteryFlag         byte // 1 high, 2 low, 4 critical, 8 charging, 128 no battery
	BatteryLifePercent  byte // 0..100, 255 unknown
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

func batteryStatusText() string {
	var st systemPowerStatus
	r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return "电池未知"
	}
	if st.BatteryFlag&128 != 0 {
		return "无电池（台式机）"
	}
	if st.BatteryLifePercent == 255 {
		if st.ACLineStatus == 1 {
			return "已接电源"
		}
		return "电池未知"
	}
	pct := fmt.Sprintf("%d%%", st.BatteryLifePercent)
	switch {
	case st.BatteryFlag&8 != 0:
		return "充电中 " + pct
	case st.ACLineStatus == 1:
		return "已接电源 " + pct
	default:
		return "电池 " + pct
	}
}

func networkStatusText() string {
	var flags uint32
	r, _, _ := procInternetGetConnectedState.Call(
		uintptr(unsafe.Pointer(&flags)), 0)
	if r == 0 {
		return "网络未连接"
	}
	// INTERNET_CONNECTION_LAN=0x2 (covers Wi-Fi/ethernet),
	// MODEM=0x1, PROXY=0x4. The API reports a configured
	// connection; it cannot prove internet reachability.
	return "网络已连接"
}

func sampleIslandStatus(win *islandWindow) {
	win.batteryText = batteryStatusText()
	win.networkText = networkStatusText()
}

// ---- Painting ----

func islandSignature(win *islandWindow, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%t|%d|%s", win.expanded, win.hoverBtn, now.Format("2006-01-02 15:04"))
	p := PomodoroState()
	if p.Active() {
		fmt.Fprintf(&b, "|pomo%d:%t:%s", p.Phase, p.Running, p.RemainingText())
	}
	if pomodoroFlashing(now) {
		fmt.Fprintf(&b, "|flash%d", now.Second()%2)
	}
	if win.expanded {
		fmt.Fprintf(&b, "|todo%d|%s|%s", PendingTodoCount(),
			win.batteryText, win.networkText)
		if info, failed := Weather(); info.OK {
			fmt.Fprintf(&b, "|wx%s:%.1f:%d:%t", info.City, info.TempC, info.Code, failed)
		} else if failed {
			b.WriteString("|wx-unavailable")
		}
		if p.Active() {
			fmt.Fprintf(&b, "|pomoDone%d", p.Completed)
		}
	}
	return b.String()
}

func paintIsland(win *islandWindow, force bool) {
	if win.wnd == 0 {
		return
	}
	now := time.Now()
	sig := islandSignature(win, now)
	if !force && sig == win.sig {
		return
	}
	win.sig = sig
	w, h := win.w, win.h
	border := widgetBorderColor
	if pomodoroFlashing(now) && now.Second()%2 == 0 {
		border = widgetWarnColor
	}
	paintLayeredWindow(win.wnd, win.x, win.y, w, h,
		func(dc hdc, pixels []uint32) {
			radius := h / 2
			if win.expanded {
				radius = 24
			}
			drawGlass(dc, pixels, w, h, radius, 225, border)

			// Time, left.
			widgetDrawText(dc, now.Format("15:04"),
				rect{18, 0, 92, islandCollapsedH}, 19, widgetTextColor,
				dtLeft|dtVCenter|dtSingleLine)

			// Pomodoro state, centre-left, only while active.
			if p := PomodoroState(); p.Active() {
				label := fmt.Sprintf("%s %s", p.Phase, p.RemainingText())
				if !p.Running {
					label += " 已暂停"
				}
				color := widgetAccentColor
				if p.Phase == PomodoroBreak {
					color = widgetGreenColor
				}
				widgetDrawText(dc, label,
					rect{92, 0, w - 10 - islandBtnCount*islandBtnW, islandCollapsedH},
					14, color, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
			}

			for btn := 0; btn < islandBtnCount; btn++ {
				drawIslandButton(dc, islandButtonRect(win, btn), btn,
					btn == win.hoverBtn)
			}

			if !win.expanded {
				return
			}
			// Expanded detail lines.
			dateLine := fmt.Sprintf("%d年%d月%d日 %s",
				now.Year(), int(now.Month()), now.Day(), WeekdayCN(now))
			if lunar := LunarDateText(now); lunar != "" {
				dateLine += " · 农历" + lunar
			}
			widgetDrawText(dc, dateLine,
				rect{20, islandCollapsedH + 4, w - 20, islandCollapsedH + 32},
				14, widgetTextColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

			line2 := fmt.Sprintf("待办 %d 项 · %s · %s",
				PendingTodoCount(), win.batteryText, win.networkText)
			widgetDrawText(dc, line2,
				rect{20, islandCollapsedH + 32, w - 20, islandCollapsedH + 60},
				14, widgetDimColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)

			line3 := ""
			if info, failed := Weather(); info.OK {
				line3 = fmt.Sprintf("%s %.1f°C %s", info.City, info.TempC,
					WeatherCodeText(info.Code))
				if failed {
					line3 += "（上次数据）"
				}
			} else if failed {
				line3 = "天气不可用（无网络）"
			}
			if p := PomodoroState(); p.Active() {
				if line3 != "" {
					line3 += " · "
				}
				line3 += fmt.Sprintf("已完成 %d 个番茄", p.Completed)
			}
			if line3 != "" {
				widgetDrawText(dc, line3,
					rect{20, islandCollapsedH + 60, w - 20, h - 6},
					14, widgetDimColor, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
			}
		})
}

// drawIslandButton draws vector glyphs (GDI has no colour emoji, so
// ⏮⏯⏭ as text would render as boxes on many systems).
func drawIslandButton(dc hdc, r rect, btn int, hover bool) {
	if hover {
		roundRectFill(dc, r, 10, widgetHoverColor, widgetHoverColor)
	}
	cx, cy := (r.Left+r.Right)/2, (r.Top+r.Bottom)/2
	color := widgetTextColor
	switch btn {
	case islandBtnPrev:
		fillRectColor(dc, rect{cx - 9, cy - 8, cx - 6, cy + 8}, color)
		drawTriangle(dc, cx+8, cy-8, cx+8, cy+8, cx-4, cy, color)
	case islandBtnNext:
		drawTriangle(dc, cx-8, cy-8, cx-8, cy+8, cx+4, cy, color)
		fillRectColor(dc, rect{cx + 6, cy - 8, cx + 9, cy + 8}, color)
	case islandBtnPlayPause:
		drawTriangle(dc, cx-9, cy-8, cx-9, cy+8, cx+1, cy, color)
		fillRectColor(dc, rect{cx + 4, cy - 8, cx + 7, cy + 8}, color)
		fillRectColor(dc, rect{cx + 9, cy - 8, cx + 12, cy + 8}, color)
	case islandBtnVolDown:
		widgetDrawText(dc, "−", r, 20, color, dtCenter|dtVCenter|dtSingleLine)
	case islandBtnVolUp:
		widgetDrawText(dc, "+", r, 20, color, dtCenter|dtVCenter|dtSingleLine)
	}
}

var procPolygon = gdi32.NewProc("Polygon")

func drawTriangle(dc hdc, x1, y1, x2, y2, x3, y3 int32, color uintptr) {
	pts := [3]point{{x1, y1}, {x2, y2}, {x3, y3}}
	brush, _, _ := procCreateSolidBrush.Call(color)
	pen, _, _ := procCreatePen.Call(0, 1, color)
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procPolygon.Call(dc, uintptr(unsafe.Pointer(&pts[0])), 3)
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

// ---- Window proc ----

func islandWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	widgetWinMu.Lock()
	win := islandWin
	widgetWinMu.Unlock()
	if win == nil || win.wnd != h {
		r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
		return r
	}
	x := int32(int16(lParam & 0xFFFF))
	y := int32(int16((lParam >> 16) & 0xFFFF))
	switch message {
	case wmTimer:
		if wParam == islandTimerID {
			now := time.Now()
			// The island also advances the pomodoro so it keeps
			// time (and beeps) even with the widget closed.
			// advancePomodoro measures real elapsed time, so the
			// widget timer ticking too never double-advances.
			if ev := advancePomodoro(now); ev != PomodoroNoEvent {
				beepPomodoroDone()
				repaintWidgetWindow(WidgetPomodoro)
			}
			sampleIslandStatus(win)
			paintIsland(win, false)
		}
		return 0
	case wmIslandRepaint:
		paintIsland(win, false)
		return 0
	case wmMouseMove:
		changed := false
		if !win.expanded {
			win.expanded = true
			layoutIsland(win)
			changed = true
		}
		if btn := islandButtonAt(win, x, y); btn != win.hoverBtn {
			win.hoverBtn = btn
			changed = true
		}
		if changed {
			win.sig = ""
			paintIsland(win, false)
		}
		tme := trackMouseEvent{Flags: 0x2, HwndTrack: h} // TME_LEAVE
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		win.expanded = false
		win.hoverBtn = -1
		layoutIsland(win)
		win.sig = ""
		paintIsland(win, false)
		return 0
	case wmLButtonUp:
		switch islandButtonAt(win, x, y) {
		case islandBtnPrev:
			MediaPrev()
		case islandBtnPlayPause:
			MediaPlayPause()
		case islandBtnNext:
			MediaNext()
		case islandBtnVolDown:
			VolumeDown()
		case islandBtnVolUp:
			VolumeUp()
		}
		return 0
	case wmRButtonUp:
		if theApp != nil {
			theApp.showTrayMenu()
		}
		return 0
	case wmDestroy:
		procKillTimer.Call(h, islandTimerID)
		widgetWinMu.Lock()
		if islandWin == win {
			islandWin = nil
		}
		widgetWinMu.Unlock()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}
