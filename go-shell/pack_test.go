package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// craftPack writes a pack with the given manifest/files through the
// same writer ExportPack uses, then optionally mutates raw entries.
// For malicious archives the tests build zips directly instead.
func craftPack(t *testing.T, manifest PackManifest, files []packEntry) string {
	t.Helper()
	var buf bytes.Buffer
	if err := writePackZip(&buf, manifest, files); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.dbpack")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func craftRawZip(t *testing.T, entries []packEntry) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		fw, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "raw.dbpack")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func themeJSON(t *testing.T, th Theme) []byte {
	t.Helper()
	data, err := json.Marshal(th)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPackExportImportRoundTrip(t *testing.T) {
	useTempConfigDir(t)
	if err := SetTheme("cyber"); err != nil {
		t.Fatal(err)
	}
	if err := SaveWallpaperSettings(WallpaperSettings{Style: "sakura"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "look.dbpack")
	if err := ExportPack(path); err != nil {
		t.Fatal(err)
	}

	// The zip really contains manifest + theme + wallpaper, and the
	// manifest carries name/type/files+sha256.
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	zr.Close()
	for _, want := range []string{"pack.json", "theme.json", "wallpaper.json"} {
		if !names[want] {
			t.Fatalf("exported pack missing %s (has %v)", want, names)
		}
	}

	// Switch away, then import: theme and wallpaper settings return.
	if err := SetTheme("snow"); err != nil {
		t.Fatal(err)
	}
	var applied *WallpaperSettings
	oldHook := packApplyWallpaperHook
	packApplyWallpaperHook = func(ws WallpaperSettings) error {
		applied = &ws
		return nil
	}
	t.Cleanup(func() { packApplyWallpaperHook = oldHook })
	if err := ImportPack(path); err != nil {
		t.Fatal(err)
	}
	if got := CurrentTheme(); got.ID != "cyber" {
		t.Fatalf("imported theme = %q, want cyber", got.ID)
	}
	if applied == nil || applied.Style != "sakura" {
		t.Fatalf("wallpaper hook got %+v, want style sakura", applied)
	}
	if got := CurrentWallpaperSettings(); got.Style != "sakura" {
		t.Fatalf("persisted wallpaper settings = %+v", got)
	}
}

func TestPackImportCustomTheme(t *testing.T) {
	useTempConfigDir(t)
	custom := Theme{
		ID: "shared-look", Name: "分享的主题",
		DockBackground:   rgba(30, 16, 40, 215),
		Accent:           rgba(255, 46, 151, 255),
		Text:             rgba(255, 240, 248, 255),
		TextDim:          rgba(190, 160, 185, 255),
		WidgetBackground: rgba(42, 24, 54, 225),
		Border:           rgba(90, 52, 110, 255),
	}
	wall, _ := json.Marshal(WallpaperSettings{DynScene: "aurora"})
	path := craftPack(t,
		PackManifest{Name: "x", Type: packType, Version: packVersion},
		[]packEntry{{packThemeName, themeJSON(t, custom)}, {packWallpaperName, wall}})
	if err := ImportPack(path); err != nil {
		t.Fatal(err)
	}
	if got := CurrentTheme(); got != custom {
		t.Fatalf("custom pack theme not applied: %+v", got)
	}
}

func TestPackRejectsMaliciousPaths(t *testing.T) {
	useTempConfigDir(t)
	if err := SetTheme("forest"); err != nil {
		t.Fatal(err)
	}
	evilNames := []string{
		"../evil.json",
		"a/../../evil.json",
		"/abs/evil.json",
		"C:/evil.json",
		`C:\evil.json`,
		`..\evil.json`,
		`dir\evil.json`,
		"./evil.json",
		"a//b.json",
		"",
	}
	for _, evil := range evilNames {
		if err := validatePackPath(evil); err == nil {
			t.Fatalf("validatePackPath(%q) must reject", evil)
		}
		// Also as a real zip entry alongside an otherwise valid pack.
		// (zip.Create may normalise some names; skip those it rewrites.)
		path := craftRawZip(t, []packEntry{
			{packManifestName, []byte(`{"name":"x","type":"` + packType + `","version":1,"files":[]}`)},
			{evil, []byte("pwned")},
		})
		if err := ImportPack(path); err == nil {
			t.Fatalf("pack containing %q must be rejected", evil)
		}
	}
	// Safe relative paths pass validation.
	for _, ok := range []string{"theme.json", "assets/a.png", "a-b_c.d/e.json"} {
		if err := validatePackPath(ok); err != nil {
			t.Fatalf("validatePackPath(%q) = %v, want ok", ok, err)
		}
	}
	if got := CurrentTheme(); got.ID != "forest" {
		t.Fatalf("rejected packs changed theme to %q", got.ID)
	}
}

func TestPackRejectsHashMismatchAndTampering(t *testing.T) {
	useTempConfigDir(t)
	th, _ := ThemeByID("sunset")
	good := craftPack(t,
		PackManifest{Name: "x", Type: packType, Version: packVersion},
		[]packEntry{{packThemeName, themeJSON(t, th)}})

	// Flip a byte inside theme.json after the manifest was hashed:
	// rebuild the zip with tampered content but the original manifest.
	zr, err := zip.OpenReader(good)
	if err != nil {
		t.Fatal(err)
	}
	var entries []packEntry
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		data := buf.Bytes()
		if f.Name == packThemeName {
			data = bytes.Replace(data, []byte("sunset"), []byte("sunseu"), 1)
		}
		entries = append(entries, packEntry{f.Name, data})
	}
	zr.Close()
	if err := ImportPack(craftRawZip(t, entries)); err == nil {
		t.Fatal("hash-mismatched pack must be rejected")
	}

	// Extra file not listed in the manifest.
	extra := append(append([]packEntry{}, entries[:1]...),
		packEntry{packThemeName, themeJSON(t, th)},
		packEntry{"extra.json", []byte("{}")})
	if err := ImportPack(craftRawZip(t, extra)); err == nil {
		t.Fatal("pack with unlisted extra file must be rejected")
	}

	// Manifest lists a file the zip does not contain.
	missing := craftPack(t,
		PackManifest{Name: "x", Type: packType, Version: packVersion},
		[]packEntry{{packThemeName, themeJSON(t, th)}, {packWallpaperName, []byte("{}")}})
	// Remove wallpaper.json, keep manifest.
	zr2, err := zip.OpenReader(missing)
	if err != nil {
		t.Fatal(err)
	}
	var kept []packEntry
	for _, f := range zr2.File {
		if f.Name == packWallpaperName {
			continue
		}
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		rc.Close()
		kept = append(kept, packEntry{f.Name, buf.Bytes()})
	}
	zr2.Close()
	if err := ImportPack(craftRawZip(t, kept)); err == nil {
		t.Fatal("pack missing a manifest file must be rejected")
	}
}

func TestPackRejectsStructuralProblems(t *testing.T) {
	useTempConfigDir(t)
	th, _ := ThemeByID("aurora")
	validTheme := themeJSON(t, th)

	cases := map[string]string{
		"no manifest": craftRawZip(t, []packEntry{{packThemeName, validTheme}}),
		"wrong type": craftPack(t,
			PackManifest{Name: "x", Type: "something-else", Version: 1},
			[]packEntry{{packThemeName, validTheme}}),
		"future version": craftPack(t,
			PackManifest{Name: "x", Type: packType, Version: packVersion + 1},
			[]packEntry{{packThemeName, validTheme}}),
		"no theme": craftPack(t,
			PackManifest{Name: "x", Type: packType, Version: 1},
			[]packEntry{{packWallpaperName, []byte(`{"style":"ocean"}`)}}),
		"invalid theme": craftPack(t,
			PackManifest{Name: "x", Type: packType, Version: 1},
			[]packEntry{{packThemeName, []byte(`{"id":"Bad ID","name":"x"}`)}}),
		"unknown wallpaper style": craftPack(t,
			PackManifest{Name: "x", Type: packType, Version: 1},
			[]packEntry{{packThemeName, validTheme},
				{packWallpaperName, []byte(`{"style":"nope"}`)}}),
		"unknown dyn scene": craftPack(t,
			PackManifest{Name: "x", Type: packType, Version: 1},
			[]packEntry{{packThemeName, validTheme},
				{packWallpaperName, []byte(`{"dynScene":"nope"}`)}}),
		"not a zip": func() string {
			p := filepath.Join(t.TempDir(), "fake.dbpack")
			_ = os.WriteFile(p, []byte("hello"), 0o644)
			return p
		}(),
	}
	for name, path := range cases {
		if err := ImportPack(path); err == nil {
			t.Fatalf("%s: must be rejected", name)
		}
	}
	if err := ImportPack(filepath.Join(t.TempDir(), "missing.dbpack")); err == nil {
		t.Fatal("missing file must error")
	}
}

func TestPackRejectsOversized(t *testing.T) {
	useTempConfigDir(t)
	th, _ := ThemeByID("aurora")

	// One entry over the per-file cap (zeros compress to almost
	// nothing, so this also covers the decompression-bomb shape).
	big := make([]byte, packMaxFileBytes+1)
	path := craftPack(t,
		PackManifest{Name: "x", Type: packType, Version: 1},
		[]packEntry{{packThemeName, themeJSON(t, th)}, {"big.bin", big}})
	if err := ImportPack(path); err == nil {
		t.Fatal("oversized entry must be rejected")
	}

	// Too many entries.
	var many []packEntry
	for i := 0; i <= packMaxFiles; i++ {
		many = append(many, packEntry{strings.Repeat("a", i+1) + ".json", []byte("{}")})
	}
	if err := ImportPack(craftRawZip(t, many)); err == nil {
		t.Fatal("too many entries must be rejected")
	}

	// Duplicate entry names.
	dup := craftRawZip(t, []packEntry{
		{packManifestName, []byte(`{"name":"x","type":"` + packType + `","version":1,"files":[]}`)},
		{packThemeName, themeJSON(t, th)},
		{packThemeName, themeJSON(t, th)},
	})
	if err := ImportPack(dup); err == nil {
		t.Fatal("duplicate entries must be rejected")
	}
}
