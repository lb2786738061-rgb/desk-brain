//go:build windows

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

// Launchpad (Ctrl+Alt+L): near-fullscreen translucent dark overlay with
// a focused search box and a real-icon grid over Start Menu shortcuts,
// pinned apps and running programs, plus a system-entry row (Start
// menu, Settings, Explorer, Recycle Bin, shutdown/restart/sleep) that
// is also searchable. Pure logic (merge/dedupe, pinyin-initial search,
// ranking, .lnk target parsing) lives in launchpad.go.
//
// The window is WS_EX_LAYERED with a uniform alpha (frosted dark card
// look) rather than per-pixel UpdateLayeredWindow, so the child EDIT
// search box renders and receives IME input normally. The EDIT is
// subclassed so arrows/Enter/Esc drive the grid while typing (incl.
// Chinese IME composition) stays native.

var (
	procLpSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procLpSetFocus                   = user32.NewProc("SetFocus")
	procLpSendMessageW               = user32.NewProc("SendMessageW")
	procLpMoveWindow                 = user32.NewProc("MoveWindow")
	procLpSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procLpCallWindowProcW            = user32.NewProc("CallWindowProcW")
	procLpSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procLpKeybdEvent                 = user32.NewProc("keybd_event")
	procLpExitWindowsEx              = user32.NewProc("ExitWindowsEx")
	procLpGetKeyState                = user32.NewProc("GetKeyState")
	procLpCreateRoundRectRgn         = gdi32.NewProc("CreateRoundRectRgn")
	procLpSetBkColor                 = gdi32.NewProc("SetBkColor")
	procLpArc                        = gdi32.NewProc("Arc")
	procLpPolygon                    = gdi32.NewProc("Polygon")
	procLpOpenProcessToken           = advapi32.NewProc("OpenProcessToken")
	procLpLookupPrivilegeValueW      = advapi32.NewProc("LookupPrivilegeValueW")
	procLpAdjustTokenPrivileges      = advapi32.NewProc("AdjustTokenPrivileges")
	procLpGetCurrentProcess          = kernel32.NewProc("GetCurrentProcess")
	procLpSetSuspendState            = syscall.NewLazyDLL("powrprof.dll").NewProc("SetSuspendState")
	procLpImmGetContext              = syscall.NewLazyDLL("imm32.dll").NewProc("ImmGetContext")
	procLpImmGetCompositionStringW   = syscall.NewLazyDLL("imm32.dll").NewProc("ImmGetCompositionStringW")
	procLpImmReleaseContext          = syscall.NewLazyDLL("imm32.dll").NewProc("ImmReleaseContext")
)

const (
	lpWmEraseBkg     = 0x0014
	lpWmActivate     = 0x0006
	lpWmChar         = 0x0102
	lpWmCtlColorEdit = 0x0133
	lpWmClose        = 0x0010

	lpWsChild        = 0x40000000
	lpWsClipChildren = 0x02000000
	lpEsAutoHScroll  = 0x0080

	lpEnChange             = 0x0300
	lpEmSetCueBanner       = 0x1501
	lpEmSetSel             = 0x00B1
	lpWmSetFont            = 0x0030
	lpGwlpWndProc    int32 = -4
	lpLwaAlpha             = 0x2

	lpVkTab    = 0x09
	lpVkReturn = 0x0D
	lpVkShift  = 0x10
	lpVkPrior  = 0x21 // PageUp
	lpVkNext   = 0x22 // PageDown
	lpVkLeft   = 0x25
	lpVkUp     = 0x26
	lpVkRight  = 0x27
	lpVkDown   = 0x28
	lpVkLWin   = 0x5B

	lpEditID = 2001

	// Grid metrics.
	lpCellW    = 136
	lpCellH    = 132
	lpIconBase = 62
	lpPad      = 56
)

// lpState is launchpad-only state kept out of the app struct so this
// file stays self-contained.
type lpState struct {
	items   []LaunchItem // merged: pinned + running + start menu + system
	results []LaunchItem // grid contents for the current query
	system  []LaunchItem // bottom-row entries (== system part of items)
	query   string
	sel     int
	hover   int // grid hover index into results, -1 none
	sysHov  int // system-row hover index, -1 none
	scroll  int // first visible grid row

	edit       hwnd
	editOrig   uintptr // original EDIT window proc
	editFont   uintptr
	editBrush  uintptr
	confirming bool // shutdown/restart MessageBox is up: don't auto-hide

	iconCache map[string]uintptr
	fontCache map[int32]uintptr
}

var lp = lpState{hover: -1, sysHov: -1, sel: -1,
	iconCache: map[string]uintptr{}, fontCache: map[int32]uintptr{}}

var lpEditCallback uintptr

// toggleLaunchpad is the Ctrl+Alt+L entry point (signature unchanged).
func (a *app) toggleLaunchpad() {
	if a.launchShown && a.launchWnd != 0 {
		a.hideLaunchpad()
		return
	}
	if a.launchWnd == 0 && !a.createLaunchpad() {
		return
	}
	a.refreshLaunchItems()
	// Fresh search every open, focus in the box. Set the text before
	// clearing lp.query would fire EN_CHANGE; order below keeps the
	// final state empty either way.
	lp.query = ""
	lpSetWindowText(lp.edit, "")
	lp.query = ""
	a.applyLaunchQuery()
	lp.sel, lp.hover, lp.sysHov, lp.scroll = 0, -1, -1, 0
	if len(lp.results) == 0 {
		lp.sel = -1
	}
	a.positionLaunchpad()
	a.launchShown = true
	showWindow(a.launchWnd, swShow)
	activateWindow(a.launchWnd)
	procLpSetFocus.Call(lp.edit)
	a.invalidateLaunchpad()
}

func (a *app) hideLaunchpad() {
	a.launchShown = false
	if a.launchWnd != 0 {
		showWindow(a.launchWnd, swHide)
	}
}

func (a *app) invalidateLaunchpad() {
	if a.launchWnd != 0 {
		procInvalidateRect.Call(a.launchWnd, 0, 0)
	}
}

func lpSetWindowText(h hwnd, s string) {
	if h == 0 {
		return
	}
	// SetWindowTextW via SendMessage WM_SETTEXT (0x000C).
	procLpSendMessageW.Call(h, 0x000C, 0, uintptr(unsafe.Pointer(utf16(s))))
}

func (a *app) createLaunchpad() bool {
	registerClass("DeskBrainLaunchpad", sharedWndProc(), 0)
	a.launchWnd = createWindow(
		wsExTopmost|wsExToolWindow|wsExLayered,
		wsPopup|lpWsClipChildren,
		"DeskBrainLaunchpad", "DeskBrain 启动台", 0, 0, 960, 640)
	if a.launchWnd == 0 {
		return false
	}
	// Uniform translucency: dark frosted overlay, child EDIT still
	// renders and takes IME input.
	procLpSetLayeredWindowAttributes.Call(a.launchWnd, 0, 242, lpLwaAlpha)

	// Search box: native EDIT for caret/selection/IME.
	r, _, _ := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16("EDIT"))),
		uintptr(unsafe.Pointer(utf16(""))),
		lpWsChild|wsVisible|lpEsAutoHScroll,
		0, 0, 100, 30,
		a.launchWnd, lpEditID, moduleHandle(), 0)
	lp.edit = r
	if lp.edit == 0 {
		return true // grid still works via parent keys; search degraded
	}
	lp.editFont, _, _ = procCreateFontW.Call(
		uintptr(^uintptr(19)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	procLpSendMessageW.Call(lp.edit, lpWmSetFont, lp.editFont, 1)
	procLpSendMessageW.Call(lp.edit, lpEmSetCueBanner, 1,
		uintptr(unsafe.Pointer(utf16("搜索应用（支持拼音首字母，如 wx）"))))
	lp.editBrush, _, _ = procCreateSolidBrush.Call(rgb(38, 42, 56))
	if lpEditCallback == 0 {
		lpEditCallback = syscall.NewCallback(launchEditWndProc)
	}
	gwlpWndProc := lpGwlpWndProc // variable: constant -4 overflows uintptr
	orig, _, _ := procLpSetWindowLongPtrW.Call(lp.edit,
		uintptr(gwlpWndProc), lpEditCallback)
	lp.editOrig = orig
	return true
}

// positionLaunchpad sizes the overlay to nearly the whole work area
// (recomputed on every open so display changes are picked up) and
// places the search EDIT inside its painted pill.
func (a *app) positionLaunchpad() {
	wa := workArea()
	margin := int32(24)
	x, y := wa.Left+margin, wa.Top+margin
	w, h := wa.W()-margin*2, wa.H()-margin*2
	if w < 640 {
		w = wa.W()
		x = wa.Left
	}
	if h < 480 {
		h = wa.H()
		y = wa.Top
	}
	procSetWindowPos.Call(a.launchWnd, hwndTopmost,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpShowWindow)
	if rgn, _, _ := procLpCreateRoundRectRgn.Call(0, 0,
		uintptr(w+1), uintptr(h+1), 32, 32); rgn != 0 {
		procLpSetWindowRgn.Call(a.launchWnd, rgn, 1) // system owns rgn now
	}
	lay := lpLayoutFor(w, h)
	if lp.edit != 0 {
		er := lay.searchRect
		procLpMoveWindow.Call(lp.edit,
			uintptr(er.Left+44), uintptr(er.Top+13),
			uintptr(er.W()-60), uintptr(er.H()-24), 1)
	}
}

// ---- Item collection ----

func (a *app) refreshLaunchItems() {
	// Drop cached icon misses so newly installed apps can appear.
	for k, v := range lp.iconCache {
		if v == 0 {
			delete(lp.iconCache, k)
		}
	}
	var pinned []LaunchItem
	for _, p := range a.settings.PinnedApps {
		if strings.TrimSpace(p) == "" {
			continue
		}
		pinned = append(pinned, LaunchItem{
			Name: displayName(p, ""), Path: p, Source: SourcePinned})
	}
	lp.system = SystemLaunchItems()
	for i := range lp.system {
		if lp.system[i].Action == ActionExplorer {
			lp.system[i].Path = lpExplorerPath()
			lp.system[i].IconPath = lp.system[i].Path
		}
	}
	lp.items = MergeLaunchItems(pinned, runningLaunchItems(),
		startMenuLaunchItems(), lp.system)
	a.applyLaunchQuery()
}

// applyLaunchQuery recomputes the grid for lp.query. With no query the
// system entries live only in the bottom row; while searching they
// join the grid so e.g. 关机/gj/shutdown + Enter reaches them.
func (a *app) applyLaunchQuery() {
	if strings.TrimSpace(lp.query) == "" {
		lp.results = lp.results[:0]
		for _, it := range lp.items {
			if it.Source != SourceSystem {
				lp.results = append(lp.results, it)
			}
		}
	} else {
		lp.results = SearchLaunchItems(lp.items, lp.query)
	}
	if lp.sel >= len(lp.results) {
		lp.sel = len(lp.results) - 1
	}
	if lp.sel < 0 && len(lp.results) > 0 {
		lp.sel = 0
	}
	lp.scroll = 0
}

// runningLaunchItems groups the Dock's window enumeration by exe.
func runningLaunchItems() []LaunchItem {
	entries := enumerateWindows()
	byKey := map[string]*LaunchItem{}
	var order []string
	for _, e := range entries {
		key := appKey(e.exePath)
		it, ok := byKey[key]
		if !ok {
			path := e.exePath
			if !strings.Contains(path, `\`) {
				path = "" // enumeration fell back to title; not launchable
			}
			it = &LaunchItem{
				Name:   RunningDisplayName(e.title, e.exePath),
				Path:   path,
				Source: SourceRunning,
				Window: e.hwnd,
			}
			byKey[key] = it
			order = append(order, key)
		}
		// Representative window: foreground > non-minimized > first.
		if e.foreground || (isIconic(it.Window) && !e.minimized) {
			it.Window = e.hwnd
			if name := RunningDisplayName(e.title, e.exePath); name != "" {
				it.Name = name
			}
		}
	}
	out := make([]LaunchItem, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	return out
}

// startMenuLaunchItems scans the user + public Start Menu Programs
// folders recursively for .lnk shortcuts.
func startMenuLaunchItems() []LaunchItem {
	var roots []string
	if appData := os.Getenv("APPDATA"); appData != "" {
		roots = append(roots, filepath.Join(appData,
			`Microsoft\Windows\Start Menu\Programs`))
	} else if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home,
			`AppData\Roaming\Microsoft\Windows\Start Menu\Programs`))
	}
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	roots = append(roots, filepath.Join(programData,
		`Microsoft\Windows\Start Menu\Programs`))

	var out []LaunchItem
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || len(out) >= 800 {
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			if name == "" || IsUninstallShortcut(name) {
				return nil
			}
			it := LaunchItem{Name: name, Path: path, IconPath: path,
				Source: SourceStartMenu}
			if data, err := os.ReadFile(path); err == nil && len(data) <= 1<<20 {
				it.TargetPath = ParseLnkTarget(data)
			}
			out = append(out, it)
			return nil
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai, aj := PinyinInitials(out[i].Name), PinyinInitials(out[j].Name)
		if ai != aj {
			return ai < aj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func lpExplorerPath() string {
	if windir := os.Getenv("WINDIR"); windir != "" {
		return filepath.Join(windir, "explorer.exe")
	}
	return `C:\Windows\explorer.exe`
}

// ---- Layout / hit testing ----

type lpLayout struct {
	w, h       int32
	searchRect rect
	cols, rows int
	gridX      int32
	gridTop    int32
	systemY    int32 // top of system row, 0 when hidden (searching)
	systemX    int32
	systemBtnW int32
}

func lpLayoutFor(w, h int32) lpLayout {
	searchW := w - lpPad*2
	if searchW > 680 {
		searchW = 680
	}
	lay := lpLayout{w: w, h: h}
	lay.searchRect = rect{(w - searchW) / 2, 62, (w + searchW) / 2, 62 + 54}
	lay.gridTop = lay.searchRect.Bottom + 34
	gridBottom := h - 64 // footer hint strip
	if strings.TrimSpace(lp.query) == "" && len(lp.system) > 0 {
		lay.systemY = h - 118
		gridBottom = lay.systemY - 14
		lay.systemBtnW = 118
		total := lay.systemBtnW * int32(len(lp.system))
		if total > w-lpPad*2 {
			lay.systemBtnW = (w - lpPad*2) / int32(len(lp.system))
			total = lay.systemBtnW * int32(len(lp.system))
		}
		lay.systemX = (w - total) / 2
	}
	lay.cols = int((w - lpPad*2) / lpCellW)
	if lay.cols < 1 {
		lay.cols = 1
	}
	if lay.cols > 12 {
		lay.cols = 12
	}
	lay.gridX = (w - int32(lay.cols)*lpCellW) / 2
	lay.rows = int((gridBottom - lay.gridTop) / lpCellH)
	if lay.rows < 1 {
		lay.rows = 1
	}
	return lay
}

func (lay lpLayout) cellRect(idx int) rect {
	row := idx/lay.cols - lp.scroll
	col := idx % lay.cols
	x := lay.gridX + int32(col)*lpCellW
	y := lay.gridTop + int32(row)*lpCellH
	return rect{x, y, x + lpCellW, y + lpCellH}
}

func (lay lpLayout) itemAt(x, y int32) int {
	if x < lay.gridX || y < lay.gridTop {
		return -1
	}
	col := int(x-lay.gridX) / lpCellW
	row := int(y-lay.gridTop)/lpCellH + lp.scroll
	if col >= lay.cols || row < lp.scroll || row >= lp.scroll+lay.rows {
		return -1
	}
	idx := row*lay.cols + col
	if idx >= len(lp.results) {
		return -1
	}
	return idx
}

func (lay lpLayout) systemAt(x, y int32) int {
	if lay.systemY == 0 || y < lay.systemY || y > lay.systemY+96 || x < lay.systemX {
		return -1
	}
	idx := int(x-lay.systemX) / int(lay.systemBtnW)
	if idx >= len(lp.system) {
		return -1
	}
	return idx
}

// clampScroll keeps the selection visible and scroll in range. It
// adjusts lp.scroll only when the selection is outside the viewport
// or scroll is out of range, so wheel scrolling is not fought.
func (lay lpLayout) clampScroll() {
	totalRows := (len(lp.results) + lay.cols - 1) / lay.cols
	maxScroll := totalRows - lay.rows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if lp.scroll > maxScroll {
		lp.scroll = maxScroll
	}
	if lp.scroll < 0 {
		lp.scroll = 0
	}
}

func (lay lpLayout) scrollToSelection() {
	if lp.sel >= 0 {
		selRow := lp.sel / lay.cols
		if selRow < lp.scroll {
			lp.scroll = selRow
		}
		if selRow >= lp.scroll+lay.rows {
			lp.scroll = selRow - lay.rows + 1
		}
	}
	lay.clampScroll()
}

func lpClientSize(h hwnd) (int32, int32) {
	var r rect
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if r.W() <= 0 || r.H() <= 0 {
		return 960, 640
	}
	return r.W(), r.H()
}

// ---- Window procs ----

func launchpadWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch message {
	case lpWmEraseBkg:
		return 1 // fully painted in WM_PAINT (double-buffered)
	case wmPaint:
		paintLaunchpad(a, h)
		return 0
	case lpWmCtlColorEdit:
		procSetTextColor.Call(wParam, rgb(240, 242, 248))
		procLpSetBkColor.Call(wParam, rgb(38, 42, 56))
		return lp.editBrush
	case wmCommand:
		if hwnd(lParam) == lp.edit && uint32(wParam>>16) == lpEnChange {
			lp.query = windowText(lp.edit)
			lp.sel = 0
			a.applyLaunchQuery()
			a.invalidateLaunchpad()
		}
		return 0
	case lpWmActivate:
		// Clicking away closes the overlay (but not while the
		// shutdown confirmation box is up).
		if uint32(wParam&0xFFFF) == 0 && a.launchShown && !lp.confirming {
			a.hideLaunchpad()
		}
		return 0
	case wmKeyDown:
		if a.handleLaunchKey(uint32(wParam)) {
			return 0
		}
	case wmMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		w, hh := lpClientSize(h)
		lay := lpLayoutFor(w, hh)
		lay.clampScroll()
		hover, sysHov := lay.itemAt(x, y), lay.systemAt(x, y)
		if hover != lp.hover || sysHov != lp.sysHov {
			lp.hover, lp.sysHov = hover, sysHov
			a.invalidateLaunchpad()
		}
		tme := lpTrackMouseEvent{Flags: 0x2, HwndTrack: h} // TME_LEAVE
		tme.Size = uint32(unsafe.Sizeof(tme))
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		if lp.hover != -1 || lp.sysHov != -1 {
			lp.hover, lp.sysHov = -1, -1
			a.invalidateLaunchpad()
		}
		return 0
	case wmMouseWheel:
		a.launchWheel(int32(int16((wParam >> 16) & 0xFFFF)))
		return 0
	case wmLButtonUp:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		w, hh := lpClientSize(h)
		lay := lpLayoutFor(w, hh)
		lay.clampScroll()
		if idx := lay.systemAt(x, y); idx >= 0 {
			a.launchItem(lp.system[idx])
			return 0
		}
		if idx := lay.itemAt(x, y); idx >= 0 {
			lp.sel = idx
			a.launchItem(lp.results[idx])
			return 0
		}
		sr := lay.searchRect
		if x >= sr.Left && x <= sr.Right && y >= sr.Top && y <= sr.Bottom {
			procLpSetFocus.Call(lp.edit)
			return 0
		}
		a.hideLaunchpad() // click on empty overlay area closes
		return 0
	case lpWmClose:
		a.hideLaunchpad()
		return 0
	case wmDestroy:
		return 0 // never quit the shell from the overlay
	}
	r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
	return r
}

type lpTrackMouseEvent struct {
	Size      uint32
	Flags     uint32
	HwndTrack hwnd
	HoverTime uint32
}

// launchEditWndProc subclasses the search EDIT: grid keys are handled
// here, everything else (typing, IME, caret) goes to the real EDIT.
func launchEditWndProc(h hwnd, message uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch message {
	case wmKeyDown:
		// While an IME composition is open, arrows/Enter/Esc belong
		// to candidate selection, not to the grid.
		if !lpImeComposing(h) && a.handleLaunchKey(uint32(wParam)) {
			return 0
		}
	case wmMouseWheel:
		// Wheel messages go to the focused EDIT; forward to the grid.
		a.launchWheel(int32(int16((wParam >> 16) & 0xFFFF)))
		return 0
	case lpWmChar:
		if wParam == lpVkReturn || wParam == vkEscape || wParam == lpVkTab {
			return 0 // handled on key-down; swallow to avoid beeps
		}
	}
	if lp.editOrig == 0 {
		r, _, _ := procDefWindowProcW.Call(h, uintptr(message), wParam, lParam)
		return r
	}
	r, _, _ := procLpCallWindowProcW.Call(lp.editOrig, h,
		uintptr(message), wParam, lParam)
	return r
}

// lpImeComposing reports whether the EDIT has an open IME composition.
func lpImeComposing(h hwnd) bool {
	ctx, _, _ := procLpImmGetContext.Call(h)
	if ctx == 0 {
		return false
	}
	defer procLpImmReleaseContext.Call(h, ctx)
	// GCS_COMPSTR = 0x0008; length > 0 means composing.
	n, _, _ := procLpImmGetCompositionStringW.Call(ctx, 0x0008, 0, 0)
	return int32(n) > 0
}

func (a *app) launchWheel(delta int32) {
	w, h := lpClientSize(a.launchWnd)
	lay := lpLayoutFor(w, h)
	lp.scroll -= int(delta / 120)
	lay.clampScroll()
	a.invalidateLaunchpad()
}

// handleLaunchKey drives selection/launch/close. Returns true when the
// key was consumed (so the EDIT does not also act on it).
func (a *app) handleLaunchKey(vk uint32) bool {
	w, h := lpClientSize(a.launchWnd)
	lay := lpLayoutFor(w, h)
	move := func(dx, dy int) {
		lp.sel = MoveSelection(lp.sel, lay.cols, len(lp.results), dx, dy)
		lay.scrollToSelection()
		a.invalidateLaunchpad()
	}
	switch vk {
	case vkEscape:
		a.hideLaunchpad()
	case lpVkReturn:
		if lp.sel >= 0 && lp.sel < len(lp.results) {
			a.launchItem(lp.results[lp.sel])
		}
	case lpVkLeft:
		move(-1, 0)
	case lpVkRight:
		move(1, 0)
	case lpVkUp:
		move(0, -1)
	case lpVkDown:
		move(0, 1)
	case lpVkPrior:
		move(0, -lay.rows)
	case lpVkNext:
		move(0, lay.rows)
	case lpVkTab:
		shift, _, _ := procLpGetKeyState.Call(lpVkShift)
		if shift&0x8000 != 0 {
			move(-1, 0)
		} else {
			move(1, 0)
		}
	default:
		return false
	}
	return true
}

// ---- Launching ----

func (a *app) launchItem(it LaunchItem) {
	if it.Action != "" {
		a.runSystemAction(it)
		return
	}
	a.hideLaunchpad()
	if it.Running && it.Window != 0 {
		activateWindow(it.Window)
		return
	}
	if it.Path != "" {
		shellOpen(it.Path) // ShellExecuteW: .lnk keeps its args/workdir
	}
}

func (a *app) runSystemAction(it LaunchItem) {
	switch it.Action {
	case ActionStartMenu:
		a.hideLaunchpad()
		// Simulate the Windows key.
		procLpKeybdEvent.Call(lpVkLWin, 0, 0, 0)
		procLpKeybdEvent.Call(lpVkLWin, 0, 2, 0) // KEYEVENTF_KEYUP
	case ActionSettings:
		a.hideLaunchpad()
		shellOpen("ms-settings:")
	case ActionExplorer:
		a.hideLaunchpad()
		shellOpen(lpExplorerPath())
	case ActionRecycle:
		a.hideLaunchpad()
		lpShellExecuteParams(lpExplorerPath(), "shell:RecycleBinFolder")
	case ActionSleep:
		a.hideLaunchpad()
		lpEnableShutdownPrivilege()
		procLpSetSuspendState.Call(0, 0, 0) // sleep, not hibernate
	case ActionShutdown, ActionRestart:
		verb := "关机"
		flags := uintptr(0x1 | 0x8 | 0x10) // SHUTDOWN|POWEROFF|FORCEIFHUNG
		if it.Action == ActionRestart {
			verb = "重启"
			flags = 0x2 | 0x10 // REBOOT|FORCEIFHUNG
		}
		// Second confirmation: these sit one Enter away in search.
		lp.confirming = true
		r, _, _ := procMessageBoxW.Call(a.launchWnd,
			uintptr(unsafe.Pointer(utf16("确定要"+verb+"吗？未保存的工作可能会丢失。"))),
			uintptr(unsafe.Pointer(utf16("DeskBrain 启动台"))),
			0x4|0x30|0x40000|0x100) // YESNO|ICONWARNING|TOPMOST|DEFBUTTON2
		lp.confirming = false
		if r != 6 { // IDYES
			procLpSetFocus.Call(lp.edit)
			return
		}
		a.hideLaunchpad()
		lpEnableShutdownPrivilege()
		procLpExitWindowsEx.Call(flags, 0)
	}
}

func lpShellExecuteParams(file, params string) bool {
	r, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(utf16("open"))),
		uintptr(unsafe.Pointer(utf16(file))),
		uintptr(unsafe.Pointer(utf16(params))), 0, swShow)
	return r > 32
}

// lpEnableShutdownPrivilege turns on SeShutdownPrivilege, required by
// ExitWindowsEx (and SetSuspendState) for interactive users.
func lpEnableShutdownPrivilege() {
	proc, _, _ := procLpGetCurrentProcess.Call()
	var token uintptr
	r, _, _ := procLpOpenProcessToken.Call(proc, 0x20|0x8, // ADJUST_PRIVILEGES|QUERY
		uintptr(unsafe.Pointer(&token)))
	if r == 0 || token == 0 {
		return
	}
	defer procCloseHandle.Call(token)
	var luid struct{ Low, High uint32 }
	r, _, _ = procLpLookupPrivilegeValueW.Call(0,
		uintptr(unsafe.Pointer(utf16("SeShutdownPrivilege"))),
		uintptr(unsafe.Pointer(&luid)))
	if r == 0 {
		return
	}
	// TOKEN_PRIVILEGES { DWORD count; LUID_AND_ATTRIBUTES[1] }
	tp := struct {
		Count uint32
		Low   uint32
		High  uint32
		Attrs uint32
	}{1, luid.Low, luid.High, 0x2} // SE_PRIVILEGE_ENABLED
	procLpAdjustTokenPrivileges.Call(token, 0,
		uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
}

// ---- Painting ----

func paintLaunchpad(a *app, h hwnd) {
	var ps paintStruct
	dc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	w, hh := lpClientSize(h)

	// Double-buffer: hover/selection repaints must not flicker.
	memDC, _, _ := procCreateCompatibleDC.Call(dc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(dc, uintptr(w), uintptr(hh))
	if memDC == 0 || bmp == 0 {
		if memDC != 0 {
			procDeleteDC.Call(memDC)
		}
		drawLaunchpad(a, dc, w, hh)
		return
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	drawLaunchpad(a, memDC, w, hh)
	procBitBlt.Call(dc, 0, 0, uintptr(w), uintptr(hh), memDC, 0, 0, 0xCC0020)
	procSelectObject.Call(memDC, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(memDC)
}

func drawLaunchpad(a *app, dc hdc, w, h int32) {
	lay := lpLayoutFor(w, h)
	lay.clampScroll()

	// Frosted dark backdrop: vertical gradient bands under the card.
	for i := int32(0); i < 24; i++ {
		y0 := h * i / 24
		y1 := h * (i + 1) / 24
		t := float64(i) / 23
		c := rgb(byte(34-16*t), byte(38-18*t), byte(52-24*t))
		lpFillRect(dc, rect{0, y0, w, y1}, c)
	}
	// Big rounded card.
	lpRoundRect(dc, rect{24, 24, w - 24, h - 24}, 28,
		rgb(27, 30, 41), rgb(74, 80, 102))

	lpDrawText(dc, "启动台", rect{lpPad, 34, lpPad + 200, 62}, 20,
		rgb(240, 242, 248), 0x0|0x800)
	lpDrawText(dc, "Ctrl+Alt+L 打开 / 关闭", rect{w - lpPad - 260, 38, w - lpPad, 62},
		13, rgb(140, 146, 160), 0x2|0x800)

	// Search pill + magnifier glyph (EDIT sits inside, inset right).
	sr := lay.searchRect
	lpRoundRect(dc, sr, 27, rgb(38, 42, 56), rgb(96, 108, 150))
	drawMagnifier(dc, sr.Left+24, (sr.Top+sr.Bottom)/2)
	if lp.edit == 0 && lp.query == "" {
		lpDrawText(dc, "搜索应用（支持拼音首字母，如 wx）",
			rect{sr.Left + 44, sr.Top + 14, sr.Right - 16, sr.Bottom},
			16, rgb(140, 146, 160), 0x0|0x800)
	}

	// Grid.
	if len(lp.results) == 0 {
		msg := "没有找到应用"
		if lp.query != "" {
			msg = "没有找到「" + lp.query + "」"
		}
		lpDrawText(dc, msg, rect{lpPad, lay.gridTop + 60, w - lpPad, lay.gridTop + 100},
			18, rgb(200, 205, 218), 0x1|0x800)
		lpDrawText(dc, "试试中文名、拼音首字母（如 wx）或英文名",
			rect{lpPad, lay.gridTop + 104, w - lpPad, lay.gridTop + 134},
			14, rgb(140, 146, 160), 0x1|0x800)
	}
	start := lp.scroll * lay.cols
	end := start + lay.rows*lay.cols
	if end > len(lp.results) {
		end = len(lp.results)
	}
	for idx := start; idx < end; idx++ {
		drawLaunchTile(a, dc, lay, idx, lp.results[idx])
	}
	// Scrollbar thumb.
	totalRows := (len(lp.results) + lay.cols - 1) / lay.cols
	if totalRows > lay.rows && lay.rows > 0 {
		track := rect{w - 44, lay.gridTop, w - 38,
			lay.gridTop + int32(lay.rows)*lpCellH}
		thumbH := track.H() * int32(lay.rows) / int32(totalRows)
		if thumbH < 28 {
			thumbH = 28
		}
		maxScroll := totalRows - lay.rows
		thumbY := track.Top
		if maxScroll > 0 {
			thumbY += (track.H() - thumbH) * int32(lp.scroll) / int32(maxScroll)
		}
		lpRoundRect(dc, rect{track.Left, thumbY, track.Right, thumbY + thumbH},
			3, rgb(96, 104, 128), rgb(96, 104, 128))
	}

	// System-entry row (hidden while searching; entries join the grid).
	if lay.systemY != 0 {
		lpFillRect(dc, rect{lpPad, lay.systemY - 8, w - lpPad, lay.systemY - 7},
			rgb(58, 63, 82))
		for i, it := range lp.system {
			x := lay.systemX + int32(i)*lay.systemBtnW
			btn := rect{x + 4, lay.systemY, x + lay.systemBtnW - 4, lay.systemY + 96}
			if i == lp.sysHov {
				lpRoundRect(dc, btn, 16, rgb(46, 51, 70), rgb(96, 108, 150))
			}
			size := int32(48)
			if i == lp.sysHov {
				size = 54
			}
			tile := rect{btn.Left + (btn.W()-size)/2, btn.Top + 8,
				btn.Left + (btn.W()+size)/2, btn.Top + 8 + size}
			drawSystemTile(dc, it.Action, tile)
			lpDrawText(dc, it.Name,
				rect{btn.Left, btn.Top + 62, btn.Right, btn.Top + 88},
				13, rgb(226, 230, 240), 0x1|0x800)
		}
	} else {
		lpDrawText(dc, "方向键选择 · 回车打开 · Esc 关闭",
			rect{lpPad, h - 52, w - lpPad, h - 28},
			13, rgb(140, 146, 160), 0x1|0x800)
	}
}

func drawLaunchTile(a *app, dc hdc, lay lpLayout, idx int, it LaunchItem) {
	cell := lay.cellRect(idx)
	inner := rect{cell.Left + 6, cell.Top + 4, cell.Right - 6, cell.Bottom - 4}
	if idx == lp.sel {
		lpRoundRect(dc, inner, 18, rgb(52, 58, 84), rgb(110, 130, 255))
	} else if idx == lp.hover {
		lpRoundRect(dc, inner, 18, rgb(42, 46, 64), rgb(42, 46, 64))
	}
	// Hover magnification (neighbours grow a little too).
	size := int32(lpIconBase)
	switch {
	case idx == lp.hover:
		size = 76
	case lp.hover >= 0 && (idx == lp.hover-1 || idx == lp.hover+1):
		size = 68
	case idx == lp.sel:
		size = 68
	}
	iconX := cell.Left + (lpCellW-size)/2
	iconY := cell.Top + 16 - (size-lpIconBase)/2
	if it.Action != "" {
		drawSystemTile(dc, it.Action, rect{iconX, iconY, iconX + size, iconY + size})
	} else if icon := lpIconFor(it); icon != 0 {
		procDrawIconEx.Call(dc, uintptr(iconX), uintptr(iconY), icon,
			uintptr(size), uintptr(size), 0, 0, 3) // DI_NORMAL
	} else {
		a.drawLetterTile(dc, DockItem{Key: it.Path + it.Name, Title: it.Name},
			iconX, iconY, size)
	}
	if it.Pinned {
		lpDot(dc, cell.Right-22, cell.Top+16, 4, rgb(242, 183, 74))
	}
	if it.Running {
		lpDot(dc, cell.Left+lpCellW/2, cell.Top+86, 3, rgb(80, 220, 140))
	}
	lpDrawText(dc, it.Name,
		rect{cell.Left + 4, cell.Top + 92, cell.Right - 4, cell.Bottom - 2},
		13, rgb(232, 235, 244), 0x1|0x10|0x8000|0x800) // center|wrap|ellipsis
}

// ---- Icons ----

type lpShFileInfo struct {
	Icon        uintptr
	IconIndex   int32
	Attributes  uint32
	DisplayName [260]uint16
	TypeName    [80]uint16
}

// lpIconFor resolves a real icon via SHGetFileInfo (correct for .lnk),
// falling back to ExtractIconEx. Misses are cached until next open.
func lpIconFor(it LaunchItem) uintptr {
	path := it.IconPath
	if path == "" {
		path = it.Path
	}
	if path == "" {
		return 0
	}
	if icon, ok := lp.iconCache[path]; ok {
		return icon
	}
	var info lpShFileInfo
	r, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(utf16(path))), 0,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info),
		0x100) // SHGFI_ICON | SHGFI_LARGEICON
	icon := info.Icon
	if r == 0 || icon == 0 {
		var large, small uintptr
		procExtractIconExW.Call(uintptr(unsafe.Pointer(utf16(path))), 0,
			uintptr(unsafe.Pointer(&large)),
			uintptr(unsafe.Pointer(&small)), 1)
		icon = large
		if icon == 0 {
			icon = small
		} else if small != 0 {
			procDestroyIcon.Call(small)
		}
	}
	lp.iconCache[path] = icon
	return icon
}

// ---- Self-drawn glyphs (no copied assets) ----

func systemTileColor(action string) uintptr {
	switch action {
	case ActionStartMenu:
		return rgb(37, 99, 235)
	case ActionSettings:
		return rgb(71, 85, 105)
	case ActionExplorer:
		return rgb(217, 164, 65)
	case ActionRecycle:
		return rgb(13, 148, 136)
	case ActionShutdown:
		return rgb(190, 50, 60)
	case ActionRestart:
		return rgb(217, 119, 42)
	case ActionSleep:
		return rgb(79, 70, 200)
	}
	return rgb(71, 85, 105)
}

func drawSystemTile(dc hdc, action string, r rect) {
	color := systemTileColor(action)
	lpRoundRect(dc, r, r.W()/4, color, color)
	cx, cy := (r.Left+r.Right)/2, (r.Top+r.Bottom)/2
	s := r.W() // tile size
	white := rgb(255, 255, 255)
	switch action {
	case ActionStartMenu: // four panes
		g := s / 10
		q := s/4 - g/2
		for _, dx := range []int32{-1, 1} {
			for _, dy := range []int32{-1, 1} {
				x := cx + dx*(q/2+g/2) - q/2
				y := cy + dy*(q/2+g/2) - q/2
				lpFillRect(dc, rect{x, y, x + q, y + q}, white)
			}
		}
	case ActionSettings: // gear: ring + spokes + hub
		pen, _, _ := procCreatePen.Call(0, uintptr(lpMax32(3, s/14)), white)
		brush, _, _ := procCreateSolidBrush.Call(color)
		ob, _, _ := procSelectObject.Call(dc, brush)
		op, _, _ := procSelectObject.Call(dc, pen)
		rad := s / 4
		procEllipse.Call(dc, uintptr(cx-rad), uintptr(cy-rad),
			uintptr(cx+rad), uintptr(cy+rad))
		spokes := [][2]int32{{1, 0}, {1, 2}, {-1, 2}, {-1, 0}, {-1, -2}, {1, -2}}
		for _, sp := range spokes {
			scale := rad + s/10
			x2, y2 := cx+sp[0]*scale/2, cy+sp[1]*scale/4
			if sp[1] == 0 {
				x2 = cx + sp[0]*scale
			}
			procMoveToEx.Call(dc, uintptr(cx), uintptr(cy), 0)
			procLineTo.Call(dc, uintptr(x2), uintptr(y2))
		}
		procSelectObject.Call(dc, ob)
		procSelectObject.Call(dc, op)
		procDeleteObject.Call(brush)
		procDeleteObject.Call(pen)
		lpDot(dc, cx, cy, lpMax32(3, s/12), white)
	case ActionExplorer: // folder
		fw, fh := s*3/5, s*2/5
		x, y := cx-fw/2, cy-fh/2+s/16
		lpRoundRect(dc, rect{x, y - s/10, x + fw/2, y + s/10}, 3, white, white)
		lpRoundRect(dc, rect{x, y, x + fw, y + fh}, 4, white, white)
	case ActionRecycle: // bin with lid
		bw, bh := s*2/5, s/2
		x, y := cx-bw/2, cy-bh/2+s/12
		pen, _, _ := procCreatePen.Call(0, uintptr(lpMax32(3, s/16)), white)
		op, _, _ := procSelectObject.Call(dc, pen)
		procMoveToEx.Call(dc, uintptr(x-s/16), uintptr(y), 0)
		procLineTo.Call(dc, uintptr(x+bw+s/16), uintptr(y)) // lid
		procMoveToEx.Call(dc, uintptr(cx), uintptr(y-s/10), 0)
		procLineTo.Call(dc, uintptr(cx), uintptr(y)) // handle
		procMoveToEx.Call(dc, uintptr(x), uintptr(y), 0)
		procLineTo.Call(dc, uintptr(x+s/20), uintptr(y+bh))
		procLineTo.Call(dc, uintptr(x+bw-s/20), uintptr(y+bh))
		procLineTo.Call(dc, uintptr(x+bw), uintptr(y))
		for _, fx := range []int32{bw / 3, 2 * bw / 3} {
			procMoveToEx.Call(dc, uintptr(x+fx), uintptr(y+s/12), 0)
			procLineTo.Call(dc, uintptr(x+fx), uintptr(y+bh-s/12))
		}
		procSelectObject.Call(dc, op)
		procDeleteObject.Call(pen)
	case ActionShutdown: // power symbol
		rad := s / 4
		pen, _, _ := procCreatePen.Call(0, uintptr(lpMax32(3, s/14)), white)
		brush, _, _ := procCreateSolidBrush.Call(color)
		ob, _, _ := procSelectObject.Call(dc, brush)
		op, _, _ := procSelectObject.Call(dc, pen)
		// Arc with the gap at the top (start NW, end NE, CCW = long way).
		procLpArc.Call(dc, uintptr(cx-rad), uintptr(cy-rad+s/16),
			uintptr(cx+rad), uintptr(cy+rad+s/16),
			uintptr(cx-rad*7/10), uintptr(cy-rad*7/10+s/16),
			uintptr(cx+rad*7/10), uintptr(cy-rad*7/10+s/16))
		procMoveToEx.Call(dc, uintptr(cx), uintptr(cy-rad-s/12), 0)
		procLineTo.Call(dc, uintptr(cx), uintptr(cy+s/16))
		procSelectObject.Call(dc, ob)
		procSelectObject.Call(dc, op)
		procDeleteObject.Call(brush)
		procDeleteObject.Call(pen)
	case ActionRestart: // circular arrow
		rad := s / 4
		pen, _, _ := procCreatePen.Call(0, uintptr(lpMax32(3, s/14)), white)
		brush, _, _ := procCreateSolidBrush.Call(color)
		ob, _, _ := procSelectObject.Call(dc, brush)
		op, _, _ := procSelectObject.Call(dc, pen)
		// Gap at top-right where the arrowhead sits.
		procLpArc.Call(dc, uintptr(cx-rad), uintptr(cy-rad),
			uintptr(cx+rad), uintptr(cy+rad),
			uintptr(cx+rad), uintptr(cy), uintptr(cx), uintptr(cy-rad))
		procSelectObject.Call(dc, ob)
		procSelectObject.Call(dc, op)
		procDeleteObject.Call(brush)
		procDeleteObject.Call(pen)
		// Arrowhead triangle pointing right at the top.
		pts := []point{
			{cx - s/16, cy - rad - s/10},
			{cx + s/6, cy - rad + s/20},
			{cx - s/16, cy - rad + s/5},
		}
		wbrush, _, _ := procCreateSolidBrush.Call(white)
		wpen, _, _ := procCreatePen.Call(0, 1, white)
		ob2, _, _ := procSelectObject.Call(dc, wbrush)
		op2, _, _ := procSelectObject.Call(dc, wpen)
		procLpPolygon.Call(dc, uintptr(unsafe.Pointer(&pts[0])), 3)
		procSelectObject.Call(dc, ob2)
		procSelectObject.Call(dc, op2)
		procDeleteObject.Call(wbrush)
		procDeleteObject.Call(wpen)
	case ActionSleep: // crescent moon
		rad := s / 4
		brush, _, _ := procCreateSolidBrush.Call(white)
		pen, _, _ := procCreatePen.Call(0, 1, white)
		ob, _, _ := procSelectObject.Call(dc, brush)
		op, _, _ := procSelectObject.Call(dc, pen)
		procEllipse.Call(dc, uintptr(cx-rad), uintptr(cy-rad),
			uintptr(cx+rad), uintptr(cy+rad))
		procSelectObject.Call(dc, ob)
		procSelectObject.Call(dc, op)
		procDeleteObject.Call(brush)
		procDeleteObject.Call(pen)
		brush2, _, _ := procCreateSolidBrush.Call(color)
		pen2, _, _ := procCreatePen.Call(0, 1, color)
		ob3, _, _ := procSelectObject.Call(dc, brush2)
		op3, _, _ := procSelectObject.Call(dc, pen2)
		off := rad * 3 / 5
		procEllipse.Call(dc, uintptr(cx-rad+off), uintptr(cy-rad-off/2),
			uintptr(cx+rad+off), uintptr(cy+rad-off/2))
		procSelectObject.Call(dc, ob3)
		procSelectObject.Call(dc, op3)
		procDeleteObject.Call(brush2)
		procDeleteObject.Call(pen2)
		lpDot(dc, cx+rad, cy-rad, lpMax32(2, s/16), white) // star
	}
}

func drawMagnifier(dc hdc, cx, cy int32) {
	color := rgb(170, 178, 198)
	pen, _, _ := procCreatePen.Call(0, 3, color)
	brush, _, _ := procCreateSolidBrush.Call(rgb(38, 42, 56))
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procEllipse.Call(dc, uintptr(cx-9), uintptr(cy-9),
		uintptr(cx+7), uintptr(cy+7))
	procMoveToEx.Call(dc, uintptr(cx+5), uintptr(cy+5), 0)
	procLineTo.Call(dc, uintptr(cx+13), uintptr(cy+13))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

// ---- Small GDI helpers ----

func lpMax32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func lpFillRect(dc hdc, r rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	procDeleteObject.Call(brush)
}

func lpRoundRect(dc hdc, r rect, radius int32, fill, border uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(fill)
	pen, _, _ := procCreatePen.Call(0, 1, border)
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procRoundRect.Call(dc, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right), uintptr(r.Bottom),
		uintptr(radius*2), uintptr(radius*2))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

func lpDot(dc hdc, cx, cy, rad int32, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	pen, _, _ := procCreatePen.Call(0, 1, color)
	ob, _, _ := procSelectObject.Call(dc, brush)
	op, _, _ := procSelectObject.Call(dc, pen)
	procEllipse.Call(dc, uintptr(cx-rad), uintptr(cy-rad),
		uintptr(cx+rad), uintptr(cy+rad))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

// lpDrawText is drawTextFlags with a per-size font cache: a full grid
// repaint draws dozens of labels and must not create a font per label.
func lpDrawText(dc hdc, text string, r rect, size int32, color uintptr, flags uintptr) {
	font, ok := lp.fontCache[size]
	if !ok {
		font, _, _ = procCreateFontW.Call(
			uintptr(-size), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
			uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
		lp.fontCache[size] = font
	}
	old, _, _ := procSelectObject.Call(dc, font)
	procSetBkMode.Call(dc, 1) // TRANSPARENT
	procSetTextColor.Call(dc, color)
	procDrawTextW.Call(dc, uintptr(unsafe.Pointer(utf16(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&r)), flags)
	procSelectObject.Call(dc, old)
}
