package main

// Themes: built-in colour schemes for the Dock, widgets (fences /
// settings) and accents. Pure stdlib, cross-platform; the current
// theme (built-in or imported from a .dbpack) is persisted as a full
// JSON record in %APPDATA%/DeskBrain/theme.json so an imported custom
// theme survives restarts even though it is not in the built-in list.
//
// Other modules read colours through CurrentTheme() and convert with
// RGBA.ColorRef() for GDI brushes/pens/text.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// RGBA is one theme colour. JSON form: {"r":..,"g":..,"b":..,"a":..}.
type RGBA struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
	A uint8 `json:"a"`
}

// Hex returns "#RRGGBBAA".
func (c RGBA) Hex() string {
	return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A)
}

// ColorRef packs the colour as a Win32 COLORREF (0x00BBGGRR), ready
// for CreateSolidBrush / CreatePen / SetTextColor. Alpha is dropped:
// GDI solid brushes have no alpha; layered-window painters that need
// it read A themselves.
func (c RGBA) ColorRef() uint32 {
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16
}

// WithAlpha returns the colour with a replaced alpha channel.
func (c RGBA) WithAlpha(a uint8) RGBA { c.A = a; return c }

// Luminance is the perceived brightness in [0,1] (Rec. 601 weights).
func (c RGBA) Luminance() float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

// Theme is one complete colour scheme. All colour fields are exported
// so Dock / fence / settings painters can read them directly.
type Theme struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// DockBackground is the Dock pill fill (alpha honoured by the
	// layered-window painter).
	DockBackground RGBA `json:"dockBackground"`
	// Accent is the highlight colour: switches on, selected chips,
	// running indicators, links.
	Accent RGBA `json:"accent"`
	// Text is primary label text; TextDim is secondary/hint text.
	Text    RGBA `json:"text"`
	TextDim RGBA `json:"textDim"`
	// WidgetBackground is the fence / settings-card fill.
	WidgetBackground RGBA `json:"widgetBackground"`
	// Border is card and pill outlines.
	Border RGBA `json:"border"`
}

func rgba(r, g, b, a uint8) RGBA { return RGBA{r, g, b, a} }

// Themes is the built-in theme list. The first entry is the default
// and matches the colours the shell shipped with. Treat the slice as
// read-only; CurrentTheme/SetTheme copy values in and out.
var Themes = []Theme{
	{
		ID: "deep-sea", Name: "深海蓝",
		DockBackground:   rgba(24, 26, 34, 205),
		Accent:           rgba(64, 170, 220, 255),
		Text:             rgba(238, 240, 246, 255),
		TextDim:          rgba(150, 156, 172, 255),
		WidgetBackground: rgba(34, 37, 48, 215),
		Border:           rgba(52, 56, 70, 255),
	},
	{
		ID: "aurora", Name: "极光绿",
		DockBackground:   rgba(8, 26, 24, 205),
		Accent:           rgba(43, 255, 154, 255),
		Text:             rgba(232, 255, 242, 255),
		TextDim:          rgba(140, 180, 165, 255),
		WidgetBackground: rgba(14, 38, 34, 215),
		Border:           rgba(30, 72, 62, 255),
	},
	{
		ID: "sakura", Name: "樱花粉",
		DockBackground:   rgba(46, 24, 34, 205),
		Accent:           rgba(255, 93, 143, 255),
		Text:             rgba(255, 240, 243, 255),
		TextDim:          rgba(205, 160, 175, 255),
		WidgetBackground: rgba(62, 32, 44, 215),
		Border:           rgba(96, 52, 68, 255),
	},
	{
		ID: "cyber", Name: "赛博紫",
		DockBackground:   rgba(18, 6, 36, 210),
		Accent:           rgba(0, 245, 255, 255),
		Text:             rgba(240, 235, 255, 255),
		TextDim:          rgba(160, 145, 200, 255),
		WidgetBackground: rgba(30, 12, 56, 220),
		Border:           rgba(80, 40, 140, 255),
	},
	{
		ID: "sunset", Name: "落日橙",
		DockBackground:   rgba(40, 22, 18, 205),
		Accent:           rgba(255, 140, 66, 255),
		Text:             rgba(255, 243, 224, 255),
		TextDim:          rgba(205, 165, 140, 255),
		WidgetBackground: rgba(56, 32, 24, 215),
		Border:           rgba(96, 58, 40, 255),
	},
	{
		ID: "forest", Name: "森林雾",
		DockBackground:   rgba(20, 32, 22, 205),
		Accent:           rgba(140, 200, 120, 255),
		Text:             rgba(238, 246, 236, 255),
		TextDim:          rgba(155, 180, 150, 255),
		WidgetBackground: rgba(30, 46, 32, 215),
		Border:           rgba(52, 78, 54, 255),
	},
	{
		ID: "snow", Name: "雪山白",
		DockBackground:   rgba(244, 248, 255, 215),
		Accent:           rgba(36, 110, 200, 255),
		Text:             rgba(24, 32, 48, 255),
		TextDim:          rgba(96, 110, 132, 255),
		WidgetBackground: rgba(255, 255, 255, 225),
		Border:           rgba(190, 205, 225, 255),
	},
}

// DefaultTheme is the theme used before the user picks one, and the
// fallback when theme.json is missing or corrupt.
func DefaultTheme() Theme { return Themes[0] }

// ThemeByID looks up a built-in theme by ID.
func ThemeByID(id string) (Theme, bool) {
	for _, t := range Themes {
		if t.ID == id {
			return t, true
		}
	}
	return Theme{}, false
}

// Validate checks a theme record (built-in, loaded, or imported from
// a pack): a sane ID, a display name, and no fully transparent
// text/accent (which would make the UI invisible).
func (t Theme) Validate() error {
	if t.ID == "" || len(t.ID) > 64 {
		return fmt.Errorf("主题 ID 无效: %q", t.ID)
	}
	for _, r := range t.ID {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return fmt.Errorf("主题 ID 只能含小写字母/数字/-/_: %q", t.ID)
		}
	}
	if strings.TrimSpace(t.Name) == "" || utf8.RuneCountInString(t.Name) > 64 {
		return fmt.Errorf("主题名称无效: %q", t.Name)
	}
	if t.Text.A == 0 || t.Accent.A == 0 {
		return fmt.Errorf("主题 %q 的文字/强调色不能全透明", t.ID)
	}
	if t.DockBackground.A < 16 || t.WidgetBackground.A < 16 {
		return fmt.Errorf("主题 %q 的背景色太透明", t.ID)
	}
	return nil
}

// ---- Persistence ----

// deskBrainConfigDir is %APPDATA%/DeskBrain on Windows (APPDATA is
// always set there), falling back to the OS user config dir elsewhere
// so the pure logic and its tests run on Linux too. themeDirOverride
// lets tests redirect every file this feature owns (theme.json,
// dynwall.json, wallpaper-settings.json) into a temp dir.
var themeDirOverride string

func deskBrainConfigDir() string {
	if themeDirOverride != "" {
		return themeDirOverride
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "DeskBrain")
	}
	cfg, err := os.UserConfigDir()
	if err != nil || cfg == "" {
		cfg = "."
	}
	return filepath.Join(cfg, "DeskBrain")
}

func themeFilePath() string {
	return filepath.Join(deskBrainConfigDir(), "theme.json")
}

// writeJSONAtomic writes v as indented JSON via temp file + rename,
// the same pattern SaveSettings uses, so a crash mid-write can never
// leave a half-written record behind.
func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

var (
	themeMu          sync.Mutex
	themeCache       Theme
	themeCacheLoaded bool
)

// CurrentTheme returns the active theme: the persisted record if it
// exists and validates, otherwise the default. The result is cached;
// SetTheme/ApplyTheme refresh the cache, so painters may call this
// every frame.
func CurrentTheme() Theme {
	themeMu.Lock()
	defer themeMu.Unlock()
	if themeCacheLoaded {
		return themeCache
	}
	themeCache = DefaultTheme()
	if data, err := os.ReadFile(themeFilePath()); err == nil {
		var t Theme
		if json.Unmarshal(data, &t) == nil && t.Validate() == nil {
			themeCache = t
		}
	}
	themeCacheLoaded = true
	return themeCache
}

// SetTheme switches to a built-in theme by ID and persists it.
// Re-selecting an imported custom theme by its ID also works while it
// is current; any other unknown ID is an error and changes nothing.
func SetTheme(id string) error {
	if t, ok := ThemeByID(id); ok {
		return ApplyTheme(t)
	}
	if cur := CurrentTheme(); cur.ID == id {
		return ApplyTheme(cur)
	}
	return fmt.Errorf("未知主题: %q", id)
}

// ApplyTheme validates, persists and activates a theme record. Pack
// import uses it for custom themes; SetTheme uses it for built-ins.
func ApplyTheme(t Theme) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if err := writeJSONAtomic(themeFilePath(), t); err != nil {
		return fmt.Errorf("保存主题失败: %w", err)
	}
	themeMu.Lock()
	themeCache = t
	themeCacheLoaded = true
	themeMu.Unlock()
	return nil
}

// themeSetDirOverride redirects the config dir and drops the cache.
// Test-only seam (same package), not part of the public API.
func themeSetDirOverride(dir string) {
	themeMu.Lock()
	themeDirOverride = dir
	themeCacheLoaded = false
	themeMu.Unlock()
}
