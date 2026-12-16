package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings persisted to %APPDATA%/DeskBrain/settings.json (Go shell).
// Kept deliberately small for the first runnable shell.
type Settings struct {
	Autostart   bool     `json:"autostart"`
	DockEnabled bool     `json:"dockEnabled"`
	TaskbarMode string   `json:"taskbarMode"` // see ParseTaskbarMode; never "fully-hidden"
	PinnedApps  []string `json:"pinnedApps"`
}

func DefaultSettings() Settings {
	return Settings{
		Autostart:   false,
		DockEnabled: true,
		TaskbarMode: TaskbarAlwaysVisible.String(),
		PinnedApps:  []string{},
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
	if s.PinnedApps == nil {
		s.PinnedApps = []string{}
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
