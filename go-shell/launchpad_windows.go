//go:build windows

package main

import (
	"unsafe"
)

// Launchpad placeholder window (Ctrl+Alt+L). Full search/grid lives in the
// UI prototype for now; this proves the hotkey + window path in the shell.

func (a *app) toggleLaunchpad() {
	if a.launchWnd == 0 {
		if !registerClass("DeskBrainLaunchpad", sharedWndProc(), 0) {
		}
		wa := workArea()
		w, h := int32(720), int32(480)
		x := wa.Left + (wa.W()-w)/2
		y := wa.Top + (wa.H()-h)/2
		a.launchWnd = createWindow(wsExTopmost|wsExToolWindow, wsPopup,
			"DeskBrainLaunchpad", "DeskBrain 启动台", x, y, w, h)
		if a.launchWnd == 0 {
			return
		}
	}
	a.launchShown = !a.launchShown
	if a.launchShown {
		showWindow(a.launchWnd, swShow)
		activateWindow(a.launchWnd)
	} else {
		showWindow(a.launchWnd, swHide)
	}
}

func launchpadWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch message {
	case wmPaint:
		var ps paintStruct
		dc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
		brush, _, _ := procCreateSolidBrush.Call(rgb(24, 26, 34))
		full := rect{0, 0, 720, 480}
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&full)), brush)
		procDeleteObject.Call(brush)
		a.drawText(dc, "DeskBrain 启动台", rect{0, 150, 720, 210}, 36, rgb(240, 242, 248))
		a.drawText(dc, "完整启动台在 DeskBrain 界面里（托盘菜单打开）", rect{0, 220, 720, 260}, 16, rgb(170, 176, 190))
		a.drawText(dc, "Esc 关闭 · Ctrl+Alt+L 切换 · Ctrl+Alt+T 找回任务栏", rect{0, 270, 720, 305}, 14, rgb(140, 146, 160))
		procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			a.launchShown = false
			showWindow(h, swHide)
		}
		return 0
	case wmLButtonUp:
		a.launchShown = false
		showWindow(h, swHide)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}
