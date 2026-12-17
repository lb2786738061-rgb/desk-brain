//go:build windows

package main

// Dynamic wallpaper host: the classic WorkerW technique. Sending
// Progman the undocumented 0x052C message makes Explorer spawn a
// WorkerW window behind the desktop icons; our animated window is
// parented into that WorkerW (below SHELLDLL_DefView, so icons stay
// visible and clickable above it) and GDI StretchBlt upscales a
// low-resolution DIB buffer onto it at up to 30fps.
//
// Threading: StartDynWall/StopDynWall must be called from the UI
// thread (window creation/destruction happen there). The animation
// loop runs on its own goroutine and only ever draws via GetDC +
// StretchBlt, which do not send messages to the UI thread. Anything
// that must run on the UI thread mid-run (re-hosting after an
// Explorer restart, resizing after a display change) is posted to a
// hidden message-only window created at start.
//
// If no WorkerW host can be obtained (or it is lost and cannot be
// re-created), the scene degrades to rotating the existing static
// wallpapers every dynFallbackInterval instead of failing.
//
// Nothing here polls or touches the work area / taskbar: the only
// periodic checks are the foreground window (fullscreen pause) and
// the screen size (display change), neither of which can jitter the
// desktop.

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
	procSetParent           = user32.NewProc("SetParent")
	procGetParent           = user32.NewProc("GetParent")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procIsWindow            = user32.NewProc("IsWindow")
	procStretchBlt          = gdi32.NewProc("StretchBlt")
	procSetStretchBltMode   = gdi32.NewProc("SetStretchBltMode")
)

const (
	gwlStyle      = -16
	wsChild       = 0x40000000
	wmNCHitTest   = 0x0084
	wmDynRehost   = wmApp + 41
	wmDynResize   = wmApp + 42
	hwndMessage   = ^uintptr(2) // HWND_MESSAGE (-3)
	srcCopy       = 0x00CC0020
	colorOnColor  = 3 // COLORONCOLOR stretch mode
	smtoAbortHung = 0x0002
)

func init() {
	dynWallPlatformStart = dynPlatformStart
	dynWallPlatformStop = dynPlatformStop
	packApplyWallpaperHook = dynApplyWallpaperSettings
}

// dynApplyWallpaperSettings is the pack-import hook: a dynamic scene
// starts animating, a static style stops animation and is applied
// through the existing wallpaper path.
func dynApplyWallpaperSettings(ws WallpaperSettings) error {
	if ws.DynScene != "" {
		return StartDynWall(ws.DynScene)
	}
	if ws.Style != "" {
		StopDynWall()
		if theApp == nil {
			return fmt.Errorf("应用未初始化，无法设置静态壁纸")
		}
		theApp.applyWallpaperStyle(WallpaperIndex(ws.Style))
	}
	return nil
}

// ---- WorkerW host discovery ----

var (
	dynEnumWorkers  []hwnd
	dynEnumCallback uintptr
)

func hasDefView(parent hwnd) bool {
	r, _, _ := procFindWindowExW.Call(parent, 0,
		uintptr(unsafe.Pointer(utf16("SHELLDLL_DefView"))), 0)
	return r != 0
}

// findDynWallHost wakes WorkerW via Progman 0x052C and returns the
// WorkerW that sits behind the desktop icons, or 0 if there is none.
// Must run on the UI thread (it can block up to the send timeout if
// Explorer is hung).
func findDynWallHost() hwnd {
	progman, _, _ := procFindWindowW.Call(
		uintptr(unsafe.Pointer(utf16("Progman"))), 0)
	if progman == 0 {
		return 0
	}
	var result uintptr
	procSendMessageTimeoutW.Call(progman, 0x052C, 0, 0,
		smtoAbortHung, 1000, uintptr(unsafe.Pointer(&result)))

	// Classic layout: two top-level WorkerW windows; the one holding
	// SHELLDLL_DefView (icons) is above the empty wallpaper WorkerW.
	dynEnumWorkers = dynEnumWorkers[:0]
	if dynEnumCallback == 0 {
		dynEnumCallback = syscall.NewCallback(func(h hwnd, _ uintptr) uintptr {
			if className(h) == "WorkerW" {
				dynEnumWorkers = append(dynEnumWorkers, h)
			}
			return 1
		})
	}
	procEnumWindows.Call(dynEnumCallback, 0) // z-order, top first
	for i, w := range dynEnumWorkers {
		if hasDefView(w) && i+1 < len(dynEnumWorkers) {
			return dynEnumWorkers[i+1]
		}
	}
	// Newer Windows 11 layout: DefView and WorkerW are both children
	// of Progman, WorkerW behind DefView.
	if hasDefView(progman) {
		if child, _, _ := procFindWindowExW.Call(progman, 0,
			uintptr(unsafe.Pointer(utf16("WorkerW"))), 0); child != 0 {
			return child
		}
		// Or icons under Progman with a lone top-level WorkerW: that
		// WorkerW is the wallpaper layer.
		for _, w := range dynEnumWorkers {
			if !hasDefView(w) {
				return w
			}
		}
	}
	return 0
}

// ---- State ----

type dynWinState struct {
	scene    DynScene
	stopCh   chan struct{}
	doneCh   chan struct{}
	rehostCh chan bool

	mu       sync.Mutex // guards everything below + GDI objects
	hwnd     hwnd       // animated child window (0 in fallback)
	host     hwnd       // WorkerW it is parented into
	msgWnd   hwnd       // message-only window for UI-thread requests
	memDC    uintptr
	bmp      uintptr
	bits     []uint32
	bw, bh   int // buffer size
	sw, sh   int32
	fallback bool

	renderer *dynRenderer // owned by the loop goroutine
}

var (
	dynWinMu sync.Mutex
	dynWin   *dynWinState

	dynWndProcCallback uintptr
	dynClassRegistered bool
)

func currentDynWin() *dynWinState {
	dynWinMu.Lock()
	defer dynWinMu.Unlock()
	return dynWin
}

func (st *dynWinState) hwndSnapshot() hwnd {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.hwnd
}

func ensureDynClass() uintptr {
	if dynWndProcCallback == 0 {
		dynWndProcCallback = syscall.NewCallback(dynWndProc)
	}
	if !dynClassRegistered {
		// Result ignored: if the class already exists from an earlier
		// start in this process, RegisterClassEx fails but creation
		// still works; if registration truly failed, window creation
		// fails below and we fall back.
		registerClass("DeskBrainDynWall", dynWndProcCallback, 0)
		dynClassRegistered = true
	}
	return dynWndProcCallback
}

// createDIB makes a top-down 32bpp DIB section and a memory DC with
// it selected. bits aliases the DIB memory (0xAARRGGBB per pixel).
func createDIB(w, h int) (memDC, bmp uintptr, bits []uint32, err error) {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0, 0, nil, fmt.Errorf("GetDC 失败")
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ = procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return 0, 0, nil, fmt.Errorf("CreateCompatibleDC 失败")
	}
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bitsPtr unsafe.Pointer
	bmp, _, _ = procCreateDIBSection.Call(screenDC,
		uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if bmp == 0 || bitsPtr == nil {
		procDeleteDC.Call(memDC)
		return 0, 0, nil, fmt.Errorf("CreateDIBSection 失败")
	}
	procSelectObject.Call(memDC, bmp)
	bits = unsafe.Slice((*uint32)(bitsPtr), w*h)
	return memDC, bmp, bits, nil
}

func deleteDIB(memDC, bmp uintptr) {
	if memDC != 0 {
		procDeleteDC.Call(memDC)
	}
	if bmp != 0 {
		procDeleteObject.Call(bmp)
	}
}

// createHostWindow finds the WorkerW host and parents a fresh
// full-screen child window into it, at the bottom of its z-order
// (under the icon layer). UI thread only.
func (st *dynWinState) createHostWindow() error {
	host := findDynWallHost()
	if host == 0 {
		return fmt.Errorf("找不到 WorkerW 宿主窗口")
	}
	ensureDynClass()
	st.mu.Lock()
	sw, sh := st.sw, st.sh
	st.mu.Unlock()
	w := createWindow(wsExToolWindow|wsExNoActivate, wsPopup,
		"DeskBrainDynWall", "DeskBrainDynWall", 0, 0, sw, sh)
	if w == 0 {
		return fmt.Errorf("创建动态壁纸窗口失败")
	}
	procSetParent.Call(w, host)
	if parent, _, _ := procGetParent.Call(w); parent != host {
		procDestroyWindow.Call(w)
		return fmt.Errorf("动态壁纸窗口挂到 WorkerW 失败")
	}
	styleIdx := int32(gwlStyle)
	procSetWindowLongPtrW.Call(w, uintptr(styleIdx), wsChild|wsVisible)
	procSetWindowPos.Call(w, hwndBottom, 0, 0, uintptr(sw), uintptr(sh),
		swpNoActivate|swpShowWindow)
	st.mu.Lock()
	st.hwnd = w
	st.host = host
	st.mu.Unlock()
	return nil
}

func dynPlatformStart(scene DynScene) (bool, error) {
	dynPlatformStop() // clean slate; the state machine also stops first
	sw, sh := screenSize()
	bw, bh := dynBufferSize(int(sw), int(sh))
	st := &dynWinState{
		scene:    scene,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
		rehostCh: make(chan bool, 1),
		bw:       bw,
		bh:       bh,
		sw:       sw,
		sh:       sh,
		renderer: newDynRenderer(scene, bw, bh),
	}
	memDC, bmp, bits, dibErr := createDIB(bw, bh)
	if dibErr == nil {
		st.memDC, st.bmp, st.bits = memDC, bmp, bits
		// Render one frame now so the window never flashes black.
		st.renderer.render(0)
		copy(st.bits, st.renderer.pix)
	}

	ensureDynClass()
	msgWnd, _, _ := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16("DeskBrainDynWall"))),
		uintptr(unsafe.Pointer(utf16(""))), 0,
		0, 0, 0, 0, hwndMessage, 0, moduleHandle(), 0)
	st.msgWnd = msgWnd

	hostErr := dibErr
	if hostErr == nil {
		hostErr = st.createHostWindow()
	}
	if hostErr != nil {
		if theApp == nil {
			// No host and no way to rotate static wallpapers either.
			if msgWnd != 0 {
				procDestroyWindow.Call(msgWnd)
			}
			deleteDIB(st.memDC, st.bmp)
			return false, fmt.Errorf("动态壁纸启动失败: %w", hostErr)
		}
		st.fallback = true
	}

	dynWinMu.Lock()
	dynWin = st
	dynWinMu.Unlock()
	go st.loop()
	return st.fallback, nil
}

func dynPlatformStop() {
	dynWinMu.Lock()
	st := dynWin
	dynWin = nil
	dynWinMu.Unlock()
	if st == nil {
		return
	}
	close(st.stopCh)
	<-st.doneCh // loop exits promptly: every wait selects on stopCh
	st.mu.Lock()
	w, msgWnd, memDC, bmp := st.hwnd, st.msgWnd, st.memDC, st.bmp
	st.hwnd, st.msgWnd, st.memDC, st.bmp = 0, 0, 0, 0
	st.mu.Unlock()
	if w != 0 {
		if r, _, _ := procIsWindow.Call(w); r != 0 {
			procDestroyWindow.Call(w)
		}
	}
	if msgWnd != 0 {
		procDestroyWindow.Call(msgWnd)
	}
	deleteDIB(memDC, bmp)
}

// ---- Window procedure (UI thread) ----

func dynWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	st := currentDynWin()
	if st != nil {
		st.mu.Lock()
		msgWnd, w := st.msgWnd, st.hwnd
		st.mu.Unlock()
		switch {
		case h == msgWnd && message == wmDynRehost:
			ok := st.createHostWindow() == nil
			select {
			case st.rehostCh <- ok:
			default:
			}
			return 0
		case h == msgWnd && message == wmDynResize:
			if w != 0 {
				procSetWindowPos.Call(w, hwndBottom, 0, 0,
					wParam, lParam, swpNoActivate|swpShowWindow)
			}
			return 0
		case h == w && message == wmEraseBkg:
			return 1 // every frame paints the whole client area
		case h == w && message == wmNCHitTest:
			return ^uintptr(0) // HTTRANSPARENT: clicks belong to icons
		case h == w && message == wmPaint:
			st.paint(h)
			return 0
		case h == w && message == wmDestroy:
			return 0 // the loop notices via IsWindow and re-hosts
		}
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

// paint blits the current buffer (WM_PAINT after e.g. icon refresh).
func (st *dynWinState) paint(h hwnd) {
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	st.mu.Lock()
	if st.memDC != 0 && st.hwnd == h {
		procSetStretchBltMode.Call(dc, colorOnColor)
		procStretchBlt.Call(dc, 0, 0, uintptr(st.sw), uintptr(st.sh),
			st.memDC, 0, 0, uintptr(st.bw), uintptr(st.bh), srcCopy)
	}
	st.mu.Unlock()
	procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
}

// ---- Animation loop (own goroutine) ----

func (st *dynWinState) loop() {
	defer close(st.doneCh)
	st.mu.Lock()
	fallback := st.fallback
	st.mu.Unlock()
	if !fallback && st.hostLoop() {
		// Host lost for good: degrade to static rotation.
		st.mu.Lock()
		st.fallback = true
		st.mu.Unlock()
		dynWallSetFallback(true)
		fallback = true
	}
	if fallback {
		st.fallbackLoop()
	}
}

const (
	dynLoopStopped  = false
	dynLoopFallback = true
)

// hostLoop animates until stopped (returns dynLoopStopped) or the
// host is irretrievably lost (returns dynLoopFallback).
func (st *dynWinState) hostLoop() bool {
	animT := 0.0
	avgMs := 8.0
	frame := 0
	for {
		select {
		case <-st.stopCh:
			return dynLoopStopped
		default:
		}
		frameStart := time.Now()
		w := st.hwndSnapshot()

		if dynFullscreenForeground(w) {
			// A game/video owns the screen: don't burn CPU painting
			// a wallpaper nobody can see. Animation time freezes, so
			// it resumes where it left off.
			if !st.wait(250 * time.Millisecond) {
				return dynLoopStopped
			}
			continue
		}

		st.renderer.render(animT)
		st.mu.Lock()
		if st.memDC != 0 && st.hwnd == w && w != 0 {
			copy(st.bits, st.renderer.pix)
			if dc, _, _ := procGetDC.Call(w); dc != 0 {
				procSetStretchBltMode.Call(dc, colorOnColor)
				procStretchBlt.Call(dc, 0, 0, uintptr(st.sw), uintptr(st.sh),
					st.memDC, 0, 0, uintptr(st.bw), uintptr(st.bh), srcCopy)
				procReleaseDC.Call(w, dc)
			}
		}
		st.mu.Unlock()

		interval := dynFrameInterval(avgMs)
		animT += interval.Seconds()
		frame++

		if frame%30 == 0 { // ~once a second at 30fps
			if r, _, _ := procIsWindow.Call(w); w == 0 || r == 0 {
				if !st.rehost() {
					select {
					case <-st.stopCh:
						return dynLoopStopped
					default:
						return dynLoopFallback
					}
				}
			}
			st.checkDisplayChange()
		}

		elapsed := time.Since(frameStart)
		avgMs = 0.85*avgMs + 0.15*float64(elapsed.Microseconds())/1000
		if rest := interval - elapsed; rest > 0 {
			if !st.wait(rest) {
				return dynLoopStopped
			}
		}
	}
}

// wait sleeps for d, returning false if stop was signalled.
func (st *dynWinState) wait(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-st.stopCh:
		return false
	case <-timer.C:
		return true
	}
}

// rehost asks the UI thread to re-create the host window (Explorer
// restart destroyed the old one), retrying a few times while the new
// WorkerW settles. False means give up and fall back.
func (st *dynWinState) rehost() bool {
	st.mu.Lock()
	st.hwnd = 0
	st.host = 0
	msgWnd := st.msgWnd
	st.mu.Unlock()
	if msgWnd == 0 {
		return false
	}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 && !st.wait(2*time.Second) {
			return false
		}
		select {
		case <-st.rehostCh: // drain any stale reply
		default:
		}
		if r, _, _ := procPostMessageW.Call(msgWnd, wmDynRehost, 0, 0); r == 0 {
			return false
		}
		select {
		case ok := <-st.rehostCh:
			if ok {
				return true
			}
		case <-st.stopCh:
			return false
		case <-time.After(5 * time.Second):
			return false
		}
	}
	return false
}

// checkDisplayChange adapts to a new screen size: the UI thread
// resizes the window, this goroutine swaps the DIB buffer.
func (st *dynWinState) checkDisplayChange() {
	nsw, nsh := screenSize()
	st.mu.Lock()
	changed := nsw != st.sw || nsh != st.sh
	msgWnd := st.msgWnd
	if changed {
		st.sw, st.sh = nsw, nsh
	}
	st.mu.Unlock()
	if !changed {
		return
	}
	if msgWnd != 0 {
		procPostMessageW.Call(msgWnd, wmDynResize, uintptr(nsw), uintptr(nsh))
	}
	nbw, nbh := dynBufferSize(int(nsw), int(nsh))
	st.mu.Lock()
	same := nbw == st.bw && nbh == st.bh
	st.mu.Unlock()
	if same {
		return
	}
	memDC, bmp, bits, err := createDIB(nbw, nbh)
	if err != nil {
		return // keep the old buffer; StretchBlt still covers
	}
	st.mu.Lock()
	oldDC, oldBmp := st.memDC, st.bmp
	st.memDC, st.bmp, st.bits = memDC, bmp, bits
	st.bw, st.bh = nbw, nbh
	st.mu.Unlock()
	deleteDIB(oldDC, oldBmp)
	st.renderer = newDynRenderer(st.scene, nbw, nbh)
}

// fallbackLoop rotates the existing static wallpapers, starting from
// this scene's matching style. Rotation is skipped while a
// fullscreen app is in front (no SPI broadcast under a game).
func (st *dynWinState) fallbackLoop() {
	idx := WallpaperIndex(st.scene.StaticStyle)
	if idx < 0 {
		idx = 0
	}
	next := time.Now() // first rotation immediately
	for {
		select {
		case <-st.stopCh:
			return
		default:
		}
		if !time.Now().Before(next) && !dynFullscreenForeground(0) {
			if theApp != nil {
				theApp.applyWallpaperStyle(idx)
			}
			idx = NextWallpaperIndex(idx)
			next = time.Now().Add(dynFallbackInterval)
		}
		if !st.wait(5 * time.Second) {
			return
		}
	}
}

// dynFullscreenForeground reports whether a fullscreen app (game,
// video) covers the primary screen. Shell windows and our own host
// never count; a maximised window only covers the work area, so it
// does not count either.
func dynFullscreenForeground(own hwnd) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 || fg == own || isIconic(fg) {
		return false
	}
	switch className(fg) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}
	var r rect
	procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&r)))
	sw, sh := screenSize()
	return r.Left <= 0 && r.Top <= 0 && r.Right >= sw && r.Bottom >= sh
}
