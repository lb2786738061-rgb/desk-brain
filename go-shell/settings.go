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
	DockAutoHide *bool `json:"dockAutoHide,omitempty"`
	// DockOnly （只留 Dock，隐藏任务栏）: pointer so old settings files
	// without the field get the new default ON (brain: 只留一排就够了).
	// Turning it off persists false and both rows show again.
	DockOnly *bool `json:"dockOnly,omitempty"`
	// TaskbarMode is kept as a human-readable mirror of DockOnly for
	// old tooling; DockOnly is authoritative. Old "auto-hide" values
	// migrate to dock-only.
	TaskbarMode string   `json:"taskbarMode"`
	PinnedApps  []string `json:"pinnedApps"`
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

// DockOnlyEnabled reports whether only the Dock row is shown (the
// Windows taskbar is hidden). Default ON, including for settings
// files written before this option existed.
func (s Settings) DockOnlyEnabled() bool {
	return s.DockOnly == nil || *s.DockOnly
}

func DefaultSettings() Settings {
	return Settings{
		Autostart:      false,
		DockEnabled:    true,
		DockAutoHide:   boolPtr(true),
		DockOnly:       boolPtr(true),
		TaskbarMode:    TaskbarDockOnly.String(),
		PinnedApps:     []string{},
		FencePositions: map[string]FencePos{},
		FenceCollapsed: map[string]bool{},
	}
}

// Normalized returns a copy with invalid values repaired and the
// legacy taskbarMode mirror kept in sync with DockOnly. A settings
// file from before DockOnly existed (whatever its taskbarMode was,
// including the old default "always-visible" and the old "auto-hide"
// option) migrates to Dock-only ON, per brain's 只留一排； only an
// explicit dockOnly:false keeps both rows.
func (s Settings) Normalized() Settings {
	if s.DockOnly == nil {
		s.DockOnly = boolPtr(true)
	}
	s.TaskbarMode = s.Mode().String()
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
	if s.DockOnlyEnabled() {
		return TaskbarDockOnly
	}
	return TaskbarAlwaysVisible
}

// ---- Crash recovery for the hidden taskbar ----
//
// Before hiding the taskbar / shrinking the work area, DeskBrain
// writes this record next to settings.json. Normal exit, rescue and
// toggling Dock-only off all restore and clear it. If the process
// crashes (or is killed) while the taskbar is hidden, the next start
// finds the record, restores taskbar + work area first, and only then
// re-applies the current settings.
type TaskbarRecovery struct {
	Active     bool         `json:"active"`
	OrigAppBar uintptr      `json:"origAppBar"`
	WorkArea   WorkAreaRect `json:"workArea"`
}

func SaveTaskbarRecovery(path string, r TaskbarRecovery) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadTaskbarRecovery returns the record and whether an active one
// exists. Missing/corrupt/inactive all mean "nothing to restore".
func LoadTaskbarRecovery(path string) (TaskbarRecovery, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return TaskbarRecovery{}, false
	}
	var r TaskbarRecovery
	if err := json.Unmarshal(data, &r); err != nil || !r.Active {
		return TaskbarRecovery{}, false
	}
	return r, true
}

func ClearTaskbarRecovery(path string) {
	_ = os.Remove(path)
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
