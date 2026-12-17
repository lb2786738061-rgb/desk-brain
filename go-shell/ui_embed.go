package main

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// The UI prototype is embedded in the exe so a standalone DeskBrain.exe
// works anywhere — the user never has to place it next to a ui/ folder.
//
// Source of truth is the repository-root ui/ directory. The copy under
// go-shell/ui/ exists only because go:embed cannot reference ../ui;
// build.sh re-syncs it from ../ui before every build, so do not edit
// go-shell/ui/ by hand.

//go:embed ui
var embeddedUI embed.FS

// extractEmbeddedUI writes the embedded UI files into destDir (creating it
// if needed) and returns the path of index.html. Files whose contents are
// already identical are left untouched.
func extractEmbeddedUI(destDir string) (string, error) {
	err := fs.WalkDir(embeddedUI, "ui", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("ui", path)
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := embeddedUI.ReadFile(path)
		if err != nil {
			return err
		}
		if existing, err := os.ReadFile(target); err == nil && bytes.Equal(existing, data) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(destDir, "index.html"), nil
}
