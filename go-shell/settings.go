package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings persisted to %APPDATA%/DeskBrain/settings.json (Go shell).
// Kept deliberately small for the first runnable shell.
type FencePos struct {
	X int32 `json:"x"`
	Y int32 `json:"y"`
}

type Settings struct {
	Autostart   bool `json:"autostart"`
	DockEnabled bool `json:"dockEnabled"`
	// Pointer so an old settings file without the field gets the new
	// default (auto-hide ON) instead of bool's zero value.
	DockAutoHide *bool    `json:"dockAutoHide,omitempty"`
	TaskbarMode  string   `json:"taskbarMode"` // see ParseTaskbarMode; never "fully-hidden"
	PinnedApps   []string `json:"pinnedApps"`
	// Desktop organizer. Both default false: first run never hides icons
	// unasked; the tray menu / Ctrl+Alt+H toggles them.
	OrganizerEnabled   bool                `json:"organizerEnabled"`
	DesktopIconsHidden bool                `json:"desktopIconsHidden"`
	FencePositions     map[string]FencePos `json:"fencePositions"`
	FenceCollapsed     map[string]bool     `json:"fenceCollapsed"`
	// Wallpaper: current built-in style ID ("" = never changed by us,
	// so a restart never swaps the user's wallpaper unasked) and the
	// wallpaper that was set before DeskBrain first changed it, so
	// 「恢复原壁纸」 can put it back.
	WallpaperStyle         string `json:"wallpaperStyle,omitempty"`
	OriginalWallpaper      string `json:"originalWallpaper,omitempty"`
	OriginalWallpaperSaved bool   `json:"originalWallpaperSaved,omitempty"`
	// TrayHintShown: the one-time "I'm here" balloon has been shown.
	TrayHintShown bool `json:"trayHintShown,omitempty"`
}

func boolPtr(b bool) *bool { return &b }

// DockAutoHideEnabled reports whether the Dock auto-hides. Default ON:
// the Dock slides away when the mouse leaves and reappears at the
// bottom screen edge, so it never sits over the user's content.
func (s Settings) DockAutoHideEnabled() bool {
	return s.DockAutoHide == nil || *s.DockAutoHide
}

func DefaultSettings() Settings {
	return Settings{
		Autostart:      false,
		DockEnabled:    true,
		DockAutoHide:   boolPtr(true),
		TaskbarMode:    TaskbarAlwaysVisible.String(),
		PinnedApps:     []string{},
		FencePositions: map[string]FencePos{},
		FenceCollapsed: map[string]bool{},
	}
}

// Normalized returns a copy with invalid values repaired to safe defaults.
// In particular an unparsable taskbar mode (e.g. legacy "fully-hidden")
// falls back to always-visible.
func (s Settings) Normalized() Settings {
	mode, ok := ParseTaskbarMode(s.TaskbarMode)
	if !ok {
		mode = TaskbarAlwaysVisible
	}
	s.TaskbarMode = mode.String()
	if s.DockAutoHide == nil {
		s.DockAutoHide = boolPtr(true)
	}
	if s.PinnedApps == nil {
		s.PinnedApps = []string{}
	}
	if s.FencePositions == nil {
		s.FencePositions = map[string]FencePos{}
	}
	if s.FenceCollapsed == nil {
		s.FenceCollapsed = map[string]bool{}
	}
	if s.WallpaperStyle != "" && WallpaperIndex(s.WallpaperStyle) < 0 {
		s.WallpaperStyle = ""
	}
	return s
}

func (s Settings) Mode() TaskbarMode {
	mode, _ := ParseTaskbarMode(s.TaskbarMode)
	return mode
}

// LoadSettings reads settings from path; a missing or corrupt file yields
// defaults (never an error that blocks startup).
func LoadSettings(path string) Settings {
	data, err := os.ReadFile(path)
	if err != nil {
		return DefaultSettings()
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return DefaultSettings()
	}
	return s.Normalized()
}

// SaveSettings writes settings atomically (temp file + rename).
func SaveSettings(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Normalized(), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
