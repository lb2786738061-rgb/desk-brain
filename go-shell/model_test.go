package main

import (
	"path/filepath"
	"testing"
)

func TestParseTaskbarMode(t *testing.T) {
	if _, ok := ParseTaskbarMode("fully-hidden"); ok {
		t.Fatal("fully-hidden must be rejected as a value")
	}
	// Old native auto-hide option migrates into Dock-only.
	if m, ok := ParseTaskbarMode("auto-hide"); !ok || m != TaskbarDockOnly {
		t.Fatalf("auto-hide migration: got %v %v", m, ok)
	}
	if m, ok := ParseTaskbarMode("dock-only"); !ok || m != TaskbarDockOnly {
		t.Fatalf("dock-only: got %v %v", m, ok)
	}
	if m, ok := ParseTaskbarMode(""); !ok || m != TaskbarDockOnly {
		t.Fatalf("empty should default to dock-only: got %v %v", m, ok)
	}
	if m, ok := ParseTaskbarMode("always-visible"); !ok || m != TaskbarAlwaysVisible {
		t.Fatalf("always-visible: got %v %v", m, ok)
	}
}

func TestDockOnlyDecision(t *testing.T) {
	d := DecideTaskbar(TaskbarDockOnly, true)
	if !d.HideTaskbar || d.EnsureVisible || !d.ClearAutoHide {
		t.Fatalf("dock-only decision=%+v", d)
	}
	// Dock disabled: never hide the taskbar (zero rows is not allowed).
	d = DecideTaskbar(TaskbarDockOnly, false)
	if d.HideTaskbar || !d.EnsureVisible {
		t.Fatalf("dock disabled decision=%+v", d)
	}
	d = DecideTaskbar(TaskbarAlwaysVisible, true)
	if d.HideTaskbar || !d.EnsureVisible || !d.ClearAutoHide {
		t.Fatalf("both rows decision=%+v", d)
	}
	r := RescueDecision()
	if r.HideTaskbar || !r.EnsureVisible || !r.ClearAutoHide {
		t.Fatalf("rescue=%+v", r)
	}
}

func TestDockOnlyDefaultsOnAndMigration(t *testing.T) {
	if !DefaultSettings().DockOnlyEnabled() {
		t.Fatal("dock-only should default on")
	}
	// Old settings files (no dockOnly field), whatever the old
	// taskbarMode, migrate to dock-only on.
	for _, legacy := range []string{"always-visible", "auto-hide", ""} {
		old := Settings{TaskbarMode: legacy}.Normalized()
		if !old.DockOnlyEnabled() || old.Mode() != TaskbarDockOnly ||
			old.TaskbarMode != "dock-only" {
			t.Fatalf("legacy %q not migrated: %+v", legacy, old)
		}
	}
	// Explicit off is respected and mirrored.
	off := false
	s := DefaultSettings()
	s.DockOnly = &off
	n := s.Normalized()
	if n.DockOnlyEnabled() || n.Mode() != TaskbarAlwaysVisible ||
		n.TaskbarMode != "always-visible" {
		t.Fatalf("explicit off not respected: %+v", n)
	}
}

func TestDockWorkAreaReserve(t *testing.T) {
	wa := DockWorkArea(1920, 1080, 60)
	if wa != (WorkAreaRect{0, 0, 1920, 1020}) {
		t.Fatalf("work area=%+v", wa)
	}
	if wa := DockWorkArea(1920, 1080, 99999); wa.Bottom != 0 {
		t.Fatalf("reserve clamp: %+v", wa)
	}
}

func TestTaskbarRecoveryRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "taskbar-recovery.json")
	if _, ok := LoadTaskbarRecovery(path); ok {
		t.Fatal("missing record must not load")
	}
	rec := TaskbarRecovery{Active: true, OrigAppBar: 2,
		WorkArea: WorkAreaRect{0, 0, 1920, 1032}}
	if err := SaveTaskbarRecovery(path, rec); err != nil {
		t.Fatal(err)
	}
	got, ok := LoadTaskbarRecovery(path)
	if !ok || got != rec {
		t.Fatalf("round trip: %+v %v", got, ok)
	}
	ClearTaskbarRecovery(path)
	if _, ok := LoadTaskbarRecovery(path); ok {
		t.Fatal("cleared record must not load")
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
	s.TaskbarMode = "fully-hidden" // mirror repaired from DockOnly on save
	s.PinnedApps = []string{`C:\Apps\Code.exe`}
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	if !got.Autostart || len(got.PinnedApps) != 1 {
		t.Fatalf("round trip: %+v", got)
	}
	if got.Mode() != TaskbarDockOnly || got.TaskbarMode != "dock-only" ||
		!got.DockOnlyEnabled() {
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

func TestWorkAreaEqual(t *testing.T) {
	a := DockWorkArea(1920, 1080, 60)
	if !a.Equal(WorkAreaRect{0, 0, 1920, 1020}) {
		t.Fatal("identical work areas must compare equal (no re-broadcast)")
	}
	if a.Equal(DockWorkArea(1920, 1080, 0)) {
		t.Fatal("different work areas must not compare equal")
	}
}

func TestDockItemsSignatureStableAndSensitive(t *testing.T) {
	items := []DockItem{
		{Key: "a", Title: "A", ExePath: `C:\a.exe`, Running: true, Foreground: true, WindowCount: 1},
		{Key: "b", Title: "B", ExePath: `C:\b.exe`, Pinned: true},
	}
	sig := DockItemsSignature(items)
	if sig != DockItemsSignature(append([]DockItem(nil), items...)) {
		t.Fatal("same items must produce the same signature (skip repaint)")
	}
	changed := append([]DockItem(nil), items...)
	changed[0].Foreground = false
	changed[1].Foreground = true
	if DockItemsSignature(changed) == sig {
		t.Fatal("foreground change must change the signature (repaint)")
	}
	if DockItemsSignature(nil) == sig {
		t.Fatal("empty dock must differ from populated dock")
	}
}
