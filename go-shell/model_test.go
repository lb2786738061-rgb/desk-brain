package main

import (
	"path/filepath"
	"testing"
)

func TestParseTaskbarModeRejectsFullyHidden(t *testing.T) {
	if _, ok := ParseTaskbarMode("fully-hidden"); ok {
		t.Fatal("fully-hidden must be rejected")
	}
	if m, ok := ParseTaskbarMode("auto-hide"); !ok || m != TaskbarAutoHideNative {
		t.Fatalf("auto-hide: got %v %v", m, ok)
	}
	if m, ok := ParseTaskbarMode(""); !ok || m != TaskbarAlwaysVisible {
		t.Fatalf("empty: got %v %v", m, ok)
	}
}

func TestDockNeverHidesTaskbar(t *testing.T) {
	for _, dock := range []bool{false, true} {
		d := DecideTaskbar(TaskbarAlwaysVisible, dock)
		if !d.EnsureVisible || d.SetAutoHide || !d.ClearAutoHide {
			t.Fatalf("dock=%v decision=%+v", dock, d)
		}
	}
	r := RescueDecision()
	if !r.EnsureVisible || !r.ClearAutoHide || r.SetAutoHide {
		t.Fatalf("rescue=%+v", r)
	}
}

func TestMergeDockItems(t *testing.T) {
	pinned := []string{`C:\Apps\Code.exe`, `C:\Apps\Notes.exe`}
	running := []RunningApp{
		{ExePath: `c:\apps\code.exe`, Title: "main.go - Code", WindowCount: 2, Foreground: true},
		{ExePath: `C:\Windows\explorer.exe`, Title: "文件资源管理器", WindowCount: 1},
	}
	items := MergeDockItems(pinned, running)
	if len(items) != 3 {
		t.Fatalf("want 3 items, got %d: %+v", len(items), items)
	}
	if !items[0].Pinned || !items[0].Running || items[0].WindowCount != 2 {
		t.Fatalf("pinned+running merge wrong: %+v", items[0])
	}
	if !items[1].Pinned || items[1].Running || items[1].Title != "Notes" {
		t.Fatalf("pinned-only wrong: %+v", items[1])
	}
	if items[2].Pinned || !items[2].Running {
		t.Fatalf("running-only wrong: %+v", items[2])
	}
}

func TestDecideClick(t *testing.T) {
	if DecideClick(DockItem{Running: true, Foreground: true}) != ClickMinimize {
		t.Fatal("foreground click should minimize")
	}
	if DecideClick(DockItem{Running: true, Foreground: true, Minimized: true}) != ClickActivate {
		t.Fatal("minimized click should activate")
	}
	if DecideClick(DockItem{Pinned: true}) != ClickActivate {
		t.Fatal("pinned click should activate/launch")
	}
}

func TestShouldListWindow(t *testing.T) {
	cases := []struct {
		name string
		f    WindowFacts
		want bool
	}{
		{"normal", WindowFacts{Visible: true, Title: "记事本", ClassName: "Notepad"}, true},
		{"taskbar", WindowFacts{Visible: true, Title: "", ClassName: "Shell_TrayWnd"}, false},
		{"cloaked", WindowFacts{Visible: true, Cloaked: true, Title: "设置"}, false},
		{"toolwindow", WindowFacts{Visible: true, ToolWindow: true, Title: "palette"}, false},
		{"tool+app", WindowFacts{Visible: true, ToolWindow: true, AppWindow: true, Title: "app"}, true},
		{"owned dialog", WindowFacts{Visible: true, HasOwner: true, Title: "另存为"}, false},
		{"empty helper", WindowFacts{Visible: true, Title: "  "}, false},
		{"empty appwindow", WindowFacts{Visible: true, AppWindow: true, Title: ""}, true},
		{"own dock", WindowFacts{Visible: true, Title: "DeskBrain Dock", IsOwnWindow: true}, false},
		{"invisible", WindowFacts{Visible: false, Title: "x"}, false},
	}
	for _, c := range cases {
		if got := ShouldListWindow(c.f); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestIsUWPFrame(t *testing.T) {
	if !IsUWPFrame(`C:\Windows\System32\ApplicationFrameHost.exe`) {
		t.Fatal("frame host not detected")
	}
	if IsUWPFrame(`C:\Apps\Code.exe`) {
		t.Fatal("false positive")
	}
}

func TestSettingsRoundTripAndRepair(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	s := DefaultSettings()
	s.Autostart = true
	s.TaskbarMode = "fully-hidden" // must be repaired on save
	s.PinnedApps = []string{`C:\Apps\Code.exe`}
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	if !got.Autostart || len(got.PinnedApps) != 1 {
		t.Fatalf("round trip: %+v", got)
	}
	if got.Mode() != TaskbarAlwaysVisible {
		t.Fatalf("fully-hidden not repaired: %q", got.TaskbarMode)
	}

	// Missing file -> defaults, no error.
	if d := LoadSettings(filepath.Join(dir, "nope.json")); !d.DockEnabled {
		t.Fatalf("defaults: %+v", d)
	}
}

func TestDockShouldShow(t *testing.T) {
	base := DockVisibilityInput{AutoHideEnabled: true, MsSinceMouseLeft: 5000}
	if DockShouldShow(base) {
		t.Fatal("idle auto-hide dock should be hidden")
	}
	if !DockShouldShow(DockVisibilityInput{AutoHideEnabled: true, MouseInDock: true}) {
		t.Fatal("hovered dock should show")
	}
	if !DockShouldShow(DockVisibilityInput{AutoHideEnabled: true, MouseAtBottomEdge: true}) {
		t.Fatal("bottom edge should reveal dock")
	}
	if !DockShouldShow(DockVisibilityInput{AutoHideEnabled: true, MsSinceMouseLeft: DockHideDelayMs - 1}) {
		t.Fatal("dock should linger briefly after mouse leaves")
	}
	if DockShouldShow(DockVisibilityInput{AutoHideEnabled: true, MsSinceMouseLeft: DockHideDelayMs}) {
		t.Fatal("dock should hide after delay")
	}
	if !DockShouldShow(DockVisibilityInput{AutoHideEnabled: false, MsSinceMouseLeft: 99999}) {
		t.Fatal("auto-hide off should always show")
	}
	if DockShouldShow(DockVisibilityInput{AutoHideEnabled: false, Fullscreen: true, MouseInDock: true}) {
		t.Fatal("fullscreen should always hide dock")
	}
	if !DockShouldShow(DockVisibilityInput{AutoHideEnabled: true, MenuOpen: true, MsSinceMouseLeft: 99999}) {
		t.Fatal("open menu should keep dock up")
	}
}

func TestDockIconSizeCompact(t *testing.T) {
	if DockIconSize(0, -1) != 38 || DockIconSize(2, 2) != 44 ||
		DockIconSize(1, 2) != 40 || DockIconSize(0, 2) != 38 {
		t.Fatal("compact hover sizes wrong")
	}
}

func TestDockAutoHideDefaultsOn(t *testing.T) {
	if !DefaultSettings().DockAutoHideEnabled() {
		t.Fatal("auto-hide should default on")
	}
	// Old settings file without the field -> still on after repair.
	old := Settings{}.Normalized()
	if !old.DockAutoHideEnabled() {
		t.Fatal("missing dockAutoHide should default on")
	}
	off := false
	s := DefaultSettings()
	s.DockAutoHide = &off
	if s.Normalized().DockAutoHideEnabled() {
		t.Fatal("explicit off must be respected")
	}
}
