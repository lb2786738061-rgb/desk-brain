package main

import (
	"path/filepath"
	"sort"
	"strings"
)

// ---- Taskbar policy (portable, mirrors core/taskbar_policy) ----
//
// Iron rule inherited from the C++ core: the Windows taskbar is NEVER fully
// hidden. There is deliberately no FullyHidden mode. The only hiding that
// exists is the native Windows auto-hide (edge reveal), and only when the
// user explicitly enables it.

type TaskbarMode int

const (
	TaskbarAlwaysVisible  TaskbarMode = iota
	TaskbarAutoHideNative             // native ABS_AUTOHIDE, edge reveal
)

// ParseTaskbarMode parses a persisted setting value. Legacy "fully-hidden"
// (the original project's behaviour that made open programs unfindable) is
// rejected so it can never sneak back in through an old config file.
func ParseTaskbarMode(s string) (TaskbarMode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "always-visible", "visible":
		return TaskbarAlwaysVisible, true
	case "auto-hide", "autohide":
		return TaskbarAutoHideNative, true
	default: // includes "fully-hidden"
		return TaskbarAlwaysVisible, false
	}
}

func (m TaskbarMode) String() string {
	if m == TaskbarAutoHideNative {
		return "auto-hide"
	}
	return "always-visible"
}

// TaskbarDecision is what the shell should do to the taskbar right now.
type TaskbarDecision struct {
	EnsureVisible bool // ShowWindow(SW_SHOW) the taskbar(s)
	SetAutoHide   bool // apply native ABS_AUTOHIDE
	ClearAutoHide bool // remove native ABS_AUTOHIDE
}

// DecideTaskbar: enabling the Dock never changes the taskbar decision
// (the original project's Dock-demanded auto-hide is the bug we avoid).
func DecideTaskbar(mode TaskbarMode, dockEnabled bool) TaskbarDecision {
	_ = dockEnabled // deliberately ignored
	if mode == TaskbarAutoHideNative {
		return TaskbarDecision{EnsureVisible: true, SetAutoHide: true}
	}
	return TaskbarDecision{EnsureVisible: true, ClearAutoHide: true}
}

// RescueDecision is the one-action "找回任务栏": always visible, auto-hide off.
func RescueDecision() TaskbarDecision {
	return TaskbarDecision{EnsureVisible: true, ClearAutoHide: true}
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
