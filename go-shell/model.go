package main

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ---- Taskbar policy (portable) ----
//
// brain's call (2026-12-17, after seeing Dock + taskbar as two duplicate
// rows): 「只留一排就够了」. So the default is now Dock-only: DeskBrain
// hides the Windows taskbar and the Dock is the single bottom row.
// This is only safe with the rescue paths, which are part of the policy:
// Ctrl+Alt+T shows the taskbar again and turns the option off, exiting
// DeskBrain always restores taskbar + work area, and a recovery record
// lets the next start restore first if the previous run crashed.

type TaskbarMode int

const (
	TaskbarDockOnly      TaskbarMode = iota // hide taskbar, only the Dock row
	TaskbarAlwaysVisible                    // both rows shown
)

// ParseTaskbarMode parses a persisted setting value. The old
// "auto-hide" (native ABS_AUTOHIDE) option is merged into Dock-only:
// it meant "don't show me two rows", which is exactly what Dock-only
// does properly. Legacy "fully-hidden" from the original project is
// still rejected as a value (hiding only ever happens through the
// explicit, rescuable Dock-only option).
func ParseTaskbarMode(s string) (TaskbarMode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "dock-only", "only-dock", "hide-taskbar", "auto-hide", "autohide":
		return TaskbarDockOnly, true
	case "always-visible", "visible":
		return TaskbarAlwaysVisible, true
	default: // includes "fully-hidden"
		return TaskbarAlwaysVisible, false
	}
}

func (m TaskbarMode) String() string {
	if m == TaskbarAlwaysVisible {
		return "always-visible"
	}
	return "dock-only"
}

// TaskbarDecision is what the shell should do to the taskbar right now.
type TaskbarDecision struct {
	HideTaskbar   bool // SW_HIDE primary + secondary taskbars
	EnsureVisible bool // ShowWindow(SW_SHOW) the taskbar(s)
	ClearAutoHide bool // remove native ABS_AUTOHIDE so it can't fight us
}

// DecideTaskbar: Dock-only hides the taskbar, but only while the Dock
// itself is enabled — never leave the user with zero rows.
func DecideTaskbar(mode TaskbarMode, dockEnabled bool) TaskbarDecision {
	if mode == TaskbarDockOnly && dockEnabled {
		return TaskbarDecision{HideTaskbar: true, ClearAutoHide: true}
	}
	return TaskbarDecision{EnsureVisible: true, ClearAutoHide: true}
}

// RescueDecision is the one-action "找回任务栏": taskbar back, Dock-only off.
func RescueDecision() TaskbarDecision {
	return TaskbarDecision{EnsureVisible: true, ClearAutoHide: true}
}

// WorkAreaRect is the portable form of the Windows work area
// (SPI_GETWORKAREA), persisted in the crash-recovery record.
type WorkAreaRect struct {
	Left   int32 `json:"left"`
	Top    int32 `json:"top"`
	Right  int32 `json:"right"`
	Bottom int32 `json:"bottom"`
}

// DockWorkArea is the work area while Dock-only is on: full screen
// minus a bottom reserve for the Dock, so maximized windows stop
// above the Dock instead of sliding underneath it.
func DockWorkArea(screenW, screenH, reserve int32) WorkAreaRect {
	if reserve < 0 {
		reserve = 0
	}
	if reserve > screenH {
		reserve = screenH
	}
	return WorkAreaRect{Left: 0, Top: 0, Right: screenW, Bottom: screenH - reserve}
}

// ---- Dock model (portable) ----

// RunningApp is one program with at least one open window, as produced by
// the Windows window enumeration (grouped by executable path).
type RunningApp struct {
	Key         string // grouping key, lower-cased exe path
	Title       string // representative window title
	ExePath     string
	WindowCount int
	Minimized   bool // representative window is minimized
	Foreground  bool // representative window is the foreground window
}

// DockItem is one slot in the Dock: a pinned app and/or a running app.
type DockItem struct {
	Key         string
	Title       string
	ExePath     string
	Pinned      bool
	Running     bool
	WindowCount int
	Minimized   bool
	Foreground  bool
}

func appKey(exePath string) string {
	return strings.ToLower(strings.TrimSpace(exePath))
}

func displayName(exePath, title string) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	base := filepath.Base(strings.ReplaceAll(exePath, `\`, "/"))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// MergeDockItems merges pinned apps (in pinned order) with running apps
// (sorted by title for stability). A pinned app that is running appears
// once, marked both pinned and running.
func MergeDockItems(pinned []string, running []RunningApp) []DockItem {
	byKey := make(map[string]*DockItem, len(running))
	sorted := append([]RunningApp(nil), running...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Title) < strings.ToLower(sorted[j].Title)
	})
	for _, r := range sorted {
		key := r.Key
		if key == "" {
			key = appKey(r.ExePath)
		}
		if key == "" {
			continue
		}
		if existing, ok := byKey[key]; ok {
			existing.WindowCount += r.WindowCount
			continue
		}
		byKey[key] = &DockItem{
			Key: key, Title: displayName(r.ExePath, r.Title), ExePath: r.ExePath,
			Running: true, WindowCount: r.WindowCount,
			Minimized: r.Minimized, Foreground: r.Foreground,
		}
	}

	var items []DockItem
	seen := make(map[string]bool)
	for _, p := range pinned {
		key := appKey(p)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if it, ok := byKey[key]; ok {
			it.Pinned = true
			items = append(items, *it)
			delete(byKey, key)
		} else {
			items = append(items, DockItem{
				Key: key, Title: displayName(p, ""), ExePath: p, Pinned: true,
			})
		}
	}
	// Remaining running apps, in sorted-title order.
	for _, r := range sorted {
		key := r.Key
		if key == "" {
			key = appKey(r.ExePath)
		}
		if it, ok := byKey[key]; ok {
			items = append(items, *it)
			delete(byKey, key)
		}
	}
	return items
}

// ClickAction decides what clicking a Dock item does.
type ClickAction int

const (
	ClickActivate ClickAction = iota // restore + bring to front (or launch)
	ClickMinimize                    // already foreground: minimize
)

func DecideClick(item DockItem) ClickAction {
	if item.Running && item.Foreground && !item.Minimized {
		return ClickMinimize
	}
	return ClickActivate
}

// ShouldListWindow is the portable half of the alt-tab style window filter.
// The Windows side supplies the raw facts; the policy lives here so it is
// unit-testable on Linux.
type WindowFacts struct {
	Visible     bool
	Cloaked     bool // DWM cloaked (e.g. on another virtual desktop / UWP suspended)
	ToolWindow  bool // WS_EX_TOOLWINDOW
	AppWindow   bool // WS_EX_APPWINDOW
	HasOwner    bool
	Title       string
	ClassName   string
	IsOwnWindow bool // DeskBrain's own dock/launchpad/tray windows
}

var shellWindowClasses = map[string]bool{
	"Shell_TrayWnd":              true,
	"Shell_SecondaryTrayWnd":     true,
	"Progman":                    true,
	"WorkerW":                    true,
	"Button":                     true,  // start button
	"Windows.UI.Core.CoreWindow": false, // UWP content: handled via its frame
}

func ShouldListWindow(f WindowFacts) bool {
	if f.IsOwnWindow || !f.Visible || f.Cloaked {
		return false
	}
	if shellWindowClasses[f.ClassName] {
		return false
	}
	if f.ToolWindow && !f.AppWindow {
		return false
	}
	if f.HasOwner && !f.AppWindow {
		return false
	}
	// Empty-title windows are listed only if they look like real app
	// windows (app-window style); plain empty helpers stay out.
	if strings.TrimSpace(f.Title) == "" && !f.AppWindow {
		return false
	}
	return true
}

// IsUWPFrame reports whether an exe is the UWP frame host whose real app
// identity lives in a child CoreWindow.
func IsUWPFrame(exePath string) bool {
	return strings.EqualFold(filepath.Base(strings.ReplaceAll(exePath, `\`, "/")),
		"ApplicationFrameHost.exe")
}

// ---- Dock auto-hide + sizing (portable) ----

// DockHideDelayMs is how long the Dock stays up after the mouse leaves
// before it slides away.
const DockHideDelayMs = 800

// DockVisibilityInput is everything the auto-hide decision needs; the
// Windows side supplies cursor/fullscreen facts, policy stays testable.
type DockVisibilityInput struct {
	AutoHideEnabled   bool
	MouseInDock       bool // cursor over the Dock (or its hidden strip)
	MouseAtBottomEdge bool // cursor pushed against the bottom screen edge
	Fullscreen        bool // a fullscreen app is in the foreground
	MenuOpen          bool // tray/context menu is open
	MsSinceMouseLeft  int64
}

// DockShouldShow decides whether the Dock is (still) shown. Fullscreen
// always hides it; with auto-hide off it always shows; otherwise it
// shows while hovered / edge-touched / menu-open and for DockHideDelayMs
// after the mouse leaves.
func DockShouldShow(in DockVisibilityInput) bool {
	if in.Fullscreen {
		return false
	}
	if !in.AutoHideEnabled || in.MenuOpen || in.MouseInDock || in.MouseAtBottomEdge {
		return true
	}
	return in.MsSinceMouseLeft < DockHideDelayMs
}

// DockIconSize is the compact icon size, with restrained hover growth:
// hovered 44, neighbours 40, the rest 38.
func DockIconSize(index, hoverIndex int) int32 {
	switch {
	case hoverIndex < 0:
		return 38
	case index == hoverIndex:
		return 44
	case index == hoverIndex-1 || index == hoverIndex+1:
		return 40
	default:
		return 38
	}
}

// Equal reports whether two work areas are identical. Used to make
// SPI_SETWORKAREA a no-op when nothing would change: every real call
// broadcasts WM_SETTINGCHANGE and makes maximized windows re-layout,
// so repeating it on a timer visibly jitters the whole screen.
func (w WorkAreaRect) Equal(o WorkAreaRect) bool { return w == o }

// DockItemsSignature fingerprints everything the Dock paints from the
// item list. The 1s refresh compares it and skips repainting (and the
// layered-window move that comes with it) when nothing changed.
func DockItemsSignature(items []DockItem) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.Key)
		b.WriteByte(0)
		b.WriteString(it.Title)
		b.WriteByte(0)
		b.WriteString(it.ExePath)
		b.WriteByte(0)
		for _, f := range []bool{it.Pinned, it.Running, it.Minimized, it.Foreground} {
			if f {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		b.WriteString(strconv.Itoa(it.WindowCount))
		b.WriteByte('\n')
	}
	return b.String()
}
