package main

import (
	"bytes"
	"crypto/sha256"
	"image/png"
	"testing"
)

func TestWallpaperStylesAtLeast12(t *testing.T) {
	if len(WallpaperStyles) < 12 {
		t.Fatalf("want >=12 styles, got %d", len(WallpaperStyles))
	}
	seen := map[string]bool{}
	for _, s := range WallpaperStyles {
		if s.ID == "" || s.Name == "" || seen[s.ID] {
			t.Fatalf("bad/duplicate style %+v", s)
		}
		seen[s.ID] = true
	}
}

func TestGenerateWallpaperDeterministicAndDistinct(t *testing.T) {
	hashes := map[[32]byte]int{}
	for i := range WallpaperStyles {
		a, err := GenerateWallpaperPNG(i, 160, 90)
		if err != nil {
			t.Fatal(err)
		}
		b, err := GenerateWallpaperPNG(i, 160, 90)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("style %d not deterministic", i)
		}
		img, err := png.Decode(bytes.NewReader(a))
		if err != nil {
			t.Fatalf("style %d not a PNG: %v", i, err)
		}
		if img.Bounds().Dx() != 160 || img.Bounds().Dy() != 90 {
			t.Fatalf("style %d wrong size %v", i, img.Bounds())
		}
		h := sha256.Sum256(a)
		if prev, dup := hashes[h]; dup {
			t.Fatalf("styles %d and %d identical", prev, i)
		}
		hashes[h] = i
		// Not a flat colour: sample corners/centre must vary.
		cols := map[[4]uint32]bool{}
		for _, p := range [][2]int{{0, 0}, {159, 0}, {0, 89}, {159, 89}, {80, 45}, {40, 30}, {120, 60}} {
			r, g, bl, al := img.At(p[0], p[1]).RGBA()
			cols[[4]uint32{r, g, bl, al}] = true
		}
		if len(cols) < 3 {
			t.Fatalf("style %d looks flat: %d sampled colours", i, len(cols))
		}
	}
	if _, err := GenerateWallpaperPNG(-1, 64, 64); err == nil {
		t.Fatal("negative style must error")
	}
	if _, err := GenerateWallpaperPNG(0, 4, 4); err == nil {
		t.Fatal("tiny size must error")
	}
}

func TestNextWallpaperIndex(t *testing.T) {
	if got := NextWallpaperIndex(-1); got != 0 {
		t.Fatalf("unset -> %d, want 0", got)
	}
	if got := NextWallpaperIndex(len(WallpaperStyles) - 1); got != 0 {
		t.Fatalf("last -> %d, want wrap to 0", got)
	}
	if got := NextWallpaperIndex(3); got != 4 {
		t.Fatalf("3 -> %d, want 4", got)
	}
	if WallpaperIndex("aurora") != 0 || WallpaperIndex("nope") != -1 {
		t.Fatal("WallpaperIndex lookup wrong")
	}
}

func TestSettingsWallpaperFieldsRoundTrip(t *testing.T) {
	path := t.TempDir() + "/settings.json"
	s := DefaultSettings()
	s.WallpaperStyle = "sakura"
	s.OriginalWallpaper = `C:\Windows\Web\Wallpaper\img0.jpg`
	s.OriginalWallpaperSaved = true
	s.TrayHintShown = true
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	if got.WallpaperStyle != "sakura" || !got.OriginalWallpaperSaved ||
		got.OriginalWallpaper != s.OriginalWallpaper || !got.TrayHintShown {
		t.Fatalf("round trip lost fields: %+v", got)
	}
	// Unknown style is repaired to unset, original record kept.
	s.WallpaperStyle = "bogus"
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); got.WallpaperStyle != "" || !got.OriginalWallpaperSaved {
		t.Fatalf("bogus style not repaired: %+v", got)
	}
}
