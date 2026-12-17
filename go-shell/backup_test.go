package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	hexenc "encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfigFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readConfigFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestConfigDirOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", dir)
	if got := ConfigDir(); got != dir {
		t.Fatalf("ConfigDir()=%q want override %q", got, dir)
	}
}

func TestConfigDirAppData(t *testing.T) {
	t.Setenv("DESKBRAIN_CONFIG_DIR", "")
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	want := filepath.Join(appData, "DeskBrain")
	if got := ConfigDir(); got != want {
		t.Fatalf("ConfigDir()=%q want %q", got, want)
	}
}

func TestBackupRoundTripAndSensitiveExcluded(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", dir)

	original := map[string]string{
		"settings.json": `{"dockOnly":true}` + "\n",
		"todos.json":    `[{"text":"买菜","done":false}]`,
		"notes.txt":     "随手记\n第二行\n",
		"widgets.json":  `{"clock":true}`,
		"theme.json":    `{"themeId":"default"}`,
	}
	for name, content := range original {
		writeConfigFile(t, dir, name, content)
	}
	sensitive := []string{
		"password.txt", "api_token.json", "my-secret-notes.txt",
		"cert.pem", "private.key", "backup.key.txt", "TOKEN_backup.json",
	}
	for _, name := range sensitive {
		writeConfigFile(t, dir, name, "should-never-be-packaged")
	}
	// Non-allowlist, non-sensitive files are not packaged either.
	writeConfigFile(t, dir, "random.log", "noise")

	backupPath := filepath.Join(t.TempDir(), "sub", "deskbrain-backup.zip")
	if err := ExportBackup(backupPath); err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}

	// Inspect the zip directly: only allowlist + manifest, no secrets.
	rc, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range rc.File {
		names[f.Name] = true
		if IsSensitiveBackupName(f.Name) {
			t.Fatalf("sensitive file packaged: %s", f.Name)
		}
	}
	rc.Close()
	for name := range original {
		if !names[name] {
			t.Fatalf("backup missing %s (has %v)", name, names)
		}
	}
	if !names[BackupManifestName] {
		t.Fatalf("backup missing manifest (has %v)", names)
	}
	if len(names) != len(original)+1 {
		t.Fatalf("backup has unexpected entries: %v", names)
	}

	manifest, err := ReadBackupManifest(backupPath)
	if err != nil {
		t.Fatalf("ReadBackupManifest: %v", err)
	}
	if manifest.Version != BackupVersion || manifest.App != "DeskBrain" || manifest.CreatedAt == "" {
		t.Fatalf("bad manifest header: %+v", manifest)
	}
	if len(manifest.Files) != len(original) {
		t.Fatalf("manifest files=%+v", manifest.Files)
	}
	for _, entry := range manifest.Files {
		sum := sha256.Sum256([]byte(original[entry.Name]))
		if entry.SHA256 != hexenc.EncodeToString(sum[:]) {
			t.Fatalf("manifest hash for %s wrong: %s", entry.Name, entry.SHA256)
		}
		if entry.Size != int64(len(original[entry.Name])) {
			t.Fatalf("manifest size for %s wrong: %d", entry.Name, entry.Size)
		}
	}
	excluded := map[string]bool{}
	for _, e := range manifest.Excluded {
		excluded[e.Name] = true
		if e.Reason == "" {
			t.Fatalf("excluded %s has no reason", e.Name)
		}
	}
	for _, name := range sensitive {
		if !excluded[name] {
			t.Fatalf("sensitive file %s not noted in manifest excluded: %+v", name, manifest.Excluded)
		}
	}

	// Mutate the config, then import: originals come back byte for
	// byte, and the mutated versions land in a .bak-<timestamp> dir.
	writeConfigFile(t, dir, "settings.json", `{"dockOnly":false}`)
	if err := os.Remove(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	if err := ImportBackup(backupPath); err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	for name, content := range original {
		if got := readConfigFile(t, dir, name); got != content {
			t.Fatalf("after import %s=%q want %q", name, got, content)
		}
	}
	// Sensitive files on disk are untouched by import.
	if got := readConfigFile(t, dir, "password.txt"); got != "should-never-be-packaged" {
		t.Fatalf("sensitive file changed by import: %q", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	bakFound := false
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".bak-") {
			bakFound = true
			if got := readConfigFile(t, filepath.Join(dir, e.Name()), "settings.json"); got != `{"dockOnly":false}` {
				t.Fatalf(".bak settings=%q want pre-import version", got)
			}
		}
	}
	if !bakFound {
		t.Fatalf("no .bak-<timestamp> dir after import, entries=%v", entries)
	}
}

func TestExportBackupOnlyExistingFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", dir)
	writeConfigFile(t, dir, "settings.json", "{}")

	backupPath := filepath.Join(t.TempDir(), "b.zip")
	if err := ExportBackup(backupPath); err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}
	manifest, err := ReadBackupManifest(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 1 || manifest.Files[0].Name != "settings.json" {
		t.Fatalf("manifest files=%+v want only settings.json", manifest.Files)
	}

	// Import into a fresh config dir works and needs no .bak dir.
	fresh := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", fresh)
	if err := ImportBackup(backupPath); err != nil {
		t.Fatalf("ImportBackup into fresh dir: %v", err)
	}
	if got := readConfigFile(t, fresh, "settings.json"); got != "{}" {
		t.Fatalf("fresh settings=%q", got)
	}
	entries, _ := os.ReadDir(fresh)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".bak-") {
			t.Fatalf("unexpected .bak dir for fresh import: %s", e.Name())
		}
	}
}

func TestExportBackupNothingToPack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", dir)
	writeConfigFile(t, dir, "password.txt", "x")
	if err := ExportBackup(filepath.Join(t.TempDir(), "b.zip")); err == nil {
		t.Fatal("export with only sensitive files must fail")
	}
	if err := ExportBackup(""); err == nil {
		t.Fatal("export with empty path must fail")
	}
}

func TestIsSensitiveBackupName(t *testing.T) {
	for _, name := range []string{
		"password.txt", "MyPassword.json", "api_token.json", "token",
		"secret.txt", "app-secret.json", "cert.pem", "id.key",
		"key.pem.bak", "notes.key.txt",
	} {
		if !IsSensitiveBackupName(name) {
			t.Fatalf("%q should be sensitive", name)
		}
	}
	for _, name := range BackupFileNames() {
		if IsSensitiveBackupName(name) {
			t.Fatalf("allowlisted %q must not be sensitive", name)
		}
	}
}

// craftBackup builds a zip from raw entries for import-attack tests.
func craftBackup(t *testing.T, entries map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// Deterministic order: manifest first, then the rest sorted-ish
	// via a fixed key walk is unnecessary; zip order does not matter.
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "crafted.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func manifestEntry(t *testing.T, files map[string]string, version int) string {
	t.Helper()
	m := BackupManifest{Version: version, App: "DeskBrain", CreatedAt: "2026-12-17T00:00:00Z"}
	for name, content := range files {
		sum := sha256.Sum256([]byte(content))
		m.Files = append(m.Files, BackupFileEntry{
			Name: name, SHA256: hexenc.EncodeToString(sum[:]), Size: int64(len(content)),
		})
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestImportBackupRejectsMalicious(t *testing.T) {
	good := map[string]string{"settings.json": "{}"}
	cases := []struct {
		name    string
		entries map[string]string
	}{
		{"parent traversal", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "../evil.txt": "pwned",
		}},
		{"nested traversal", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "sub/../../evil.txt": "pwned",
		}},
		{"absolute path", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "/tmp/evil.txt": "pwned",
		}},
		{"drive letter", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "C:/evil.txt": "pwned",
		}},
		{"backslash path", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", `..\evil.txt`: "pwned",
		}},
		{"sensitive entry", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "api_token.json": "pwned",
		}},
		{"unknown extra file", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion),
			"settings.json":    "{}", "evil.exe": "pwned",
		}},
		{"missing manifest", map[string]string{
			"settings.json": "{}",
		}},
		{"unsupported version", map[string]string{
			BackupManifestName: manifestEntry(t, good, BackupVersion+99),
			"settings.json":    "{}",
		}},
		{"hash mismatch", map[string]string{
			BackupManifestName: manifestEntry(t, map[string]string{"settings.json": "original"}, BackupVersion),
			"settings.json":    "tampered!",
		}},
		{"manifest lists missing file", map[string]string{
			BackupManifestName: manifestEntry(t, map[string]string{"settings.json": "{}", "todos.json": "[]"}, BackupVersion),
			"settings.json":    "{}",
		}},
		{"manifest traversal name", map[string]string{
			BackupManifestName: manifestEntry(t, map[string]string{"../settings.json": "{}"}, BackupVersion),
			"settings.json":    "{}",
		}},
		{"corrupt manifest", map[string]string{
			BackupManifestName: "{not json",
			"settings.json":    "{}",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("DESKBRAIN_CONFIG_DIR", dir)
			writeConfigFile(t, dir, "settings.json", "keep-me")

			path := craftBackup(t, tc.entries)
			err := ImportBackup(path)
			if err == nil {
				t.Fatalf("malicious backup %q was imported", tc.name)
			}
			// Nothing may have been written: config intact, no .bak,
			// no stray files inside or next to the config dir.
			if got := readConfigFile(t, dir, "settings.json"); got != "keep-me" {
				t.Fatalf("config modified by rejected import: %q", got)
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 1 {
				names := []string{}
				for _, e := range entries {
					names = append(names, e.Name())
				}
				t.Fatalf("rejected import left files behind: %v", names)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil.txt")); !os.IsNotExist(err) {
				t.Fatalf("traversal wrote evil.txt outside config dir")
			}
		})
	}
}

func TestImportBackupBadPaths(t *testing.T) {
	t.Setenv("DESKBRAIN_CONFIG_DIR", t.TempDir())
	if err := ImportBackup(""); err == nil {
		t.Fatal("empty path must fail")
	}
	if err := ImportBackup(filepath.Join(t.TempDir(), "nope.zip")); err == nil {
		t.Fatal("missing file must fail")
	}
	notZip := filepath.Join(t.TempDir(), "not.zip")
	if err := os.WriteFile(notZip, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ImportBackup(notZip); err == nil {
		t.Fatal("non-zip file must fail")
	}
}
