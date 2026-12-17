package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func useTempConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	themeSetDirOverride(dir)
	t.Cleanup(func() { themeSetDirOverride("") })
	return dir
}

func TestThemesAtLeast6AndValid(t *testing.T) {
	if len(Themes) < 6 {
		t.Fatalf("want >=6 themes, got %d", len(Themes))
	}
	seen := map[string]bool{}
	for _, th := range Themes {
		if err := th.Validate(); err != nil {
			t.Fatalf("built-in theme %q invalid: %v", th.ID, err)
		}
		if seen[th.ID] {
			t.Fatalf("duplicate theme ID %q", th.ID)
		}
		seen[th.ID] = true
		// Text must actually be readable on the Dock background.
		if math.Abs(th.Text.Luminance()-th.DockBackground.Luminance()) < 0.35 {
			t.Fatalf("theme %q text/dock contrast too low", th.ID)
		}
		if got, ok := ThemeByID(th.ID); !ok || got != th {
			t.Fatalf("ThemeByID(%q) = %+v, %v", th.ID, got, ok)
		}
	}
	if _, ok := ThemeByID("nope"); ok {
		t.Fatal("unknown theme ID must not resolve")
	}
	if DefaultTheme() != Themes[0] {
		t.Fatal("default theme must be the first built-in")
	}
}

func TestRGBAHelpers(t *testing.T) {
	c := RGBA{0x12, 0x34, 0x56, 0x78}
	if c.Hex() != "#12345678" {
		t.Fatalf("Hex = %s", c.Hex())
	}
	if c.ColorRef() != 0x563412 {
		t.Fatalf("ColorRef = %#x, want 0x563412 (BGR)", c.ColorRef())
	}
	if c.WithAlpha(255).A != 255 || c.A != 0x78 {
		t.Fatal("WithAlpha must copy, not mutate")
	}
	if (RGBA{255, 255, 255, 255}).Luminance() != 1 ||
		(RGBA{0, 0, 0, 255}).Luminance() != 0 {
		t.Fatal("Luminance endpoints wrong")
	}
}

func TestThemePersistRoundTrip(t *testing.T) {
	dir := useTempConfigDir(t)
	if got := CurrentTheme(); got != DefaultTheme() {
		t.Fatalf("fresh dir theme = %+v, want default", got)
	}
	if err := SetTheme("sakura"); err != nil {
		t.Fatal(err)
	}
	if got := CurrentTheme(); got.ID != "sakura" {
		t.Fatalf("after SetTheme current = %q", got.ID)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme.json")); err != nil {
		t.Fatalf("theme.json not written: %v", err)
	}
	// Simulate a restart: drop the cache, reload from disk.
	themeMu.Lock()
	themeCacheLoaded = false
	themeMu.Unlock()
	sakura, _ := ThemeByID("sakura")
	if got := CurrentTheme(); got != sakura {
		t.Fatalf("reloaded theme = %+v, want %+v", got, sakura)
	}
	// Unknown ID errors and changes nothing.
	if err := SetTheme("bogus"); err == nil {
		t.Fatal("SetTheme(bogus) must error")
	}
	if got := CurrentTheme(); got.ID != "sakura" {
		t.Fatalf("failed SetTheme changed current to %q", got.ID)
	}
}

func TestThemeCustomApplyAndCorruptFile(t *testing.T) {
	dir := useTempConfigDir(t)
	custom := Theme{
		ID: "my-theme", Name: "我的主题",
		DockBackground:   rgba(10, 10, 16, 220),
		Accent:           rgba(255, 200, 40, 255),
		Text:             rgba(250, 250, 250, 255),
		TextDim:          rgba(170, 170, 180, 255),
		WidgetBackground: rgba(20, 20, 28, 230),
		Border:           rgba(60, 60, 72, 255),
	}
	if err := ApplyTheme(custom); err != nil {
		t.Fatal(err)
	}
	if got := CurrentTheme(); got != custom {
		t.Fatalf("custom theme not current: %+v", got)
	}
	// Re-selecting the current custom theme by ID works.
	if err := SetTheme("my-theme"); err != nil {
		t.Fatalf("SetTheme(current custom) = %v", err)
	}
	// Invalid records are rejected.
	bad := custom
	bad.ID = "Bad ID!"
	if err := ApplyTheme(bad); err == nil {
		t.Fatal("invalid theme ID must be rejected")
	}
	bad = custom
	bad.Text.A = 0
	if err := ApplyTheme(bad); err == nil {
		t.Fatal("transparent text must be rejected")
	}
	// A corrupt theme.json falls back to the default, never crashes.
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	themeMu.Lock()
	themeCacheLoaded = false
	themeMu.Unlock()
	if got := CurrentTheme(); got != DefaultTheme() {
		t.Fatalf("corrupt theme.json -> %+v, want default", got)
	}
}
