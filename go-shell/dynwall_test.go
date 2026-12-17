package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDynScenesAtLeast6(t *testing.T) {
	scenes := DynSceneList()
	if len(scenes) < 6 {
		t.Fatalf("want >=6 scenes, got %d", len(scenes))
	}
	seen := map[string]bool{}
	for _, s := range scenes {
		if s.ID == "" || s.Name == "" || seen[s.ID] {
			t.Fatalf("bad/duplicate scene %+v", s)
		}
		seen[s.ID] = true
		// Every scene must map to a real static style for fallback.
		if WallpaperIndex(s.StaticStyle) < 0 {
			t.Fatalf("scene %q fallback style %q unknown", s.ID, s.StaticStyle)
		}
		if got, ok := DynSceneByID(s.ID); !ok || got != s {
			t.Fatalf("DynSceneByID(%q) wrong", s.ID)
		}
	}
	// The six required scenes are all present.
	for _, id := range []string{"aurora", "starfield", "sakura", "ocean", "cybergrid", "fluid"} {
		if !seen[id] {
			t.Fatalf("required scene %q missing", id)
		}
	}
	// DynWallScenes carries "id 中文名" per entry.
	strs := DynWallScenes()
	if len(strs) != len(scenes) {
		t.Fatalf("DynWallScenes len %d != %d", len(strs), len(scenes))
	}
	for i, str := range strs {
		id, name, found := strings.Cut(str, " ")
		if !found || id != scenes[i].ID || name != scenes[i].Name {
			t.Fatalf("DynWallScenes()[%d] = %q, want %q %q", i, str, scenes[i].ID, scenes[i].Name)
		}
	}
}

func TestDynWallStartStopStateMachine(t *testing.T) {
	useTempConfigDir(t)
	var started []string
	stops := 0
	fallback := false
	failStart := false
	oldStart, oldStop := dynWallPlatformStart, dynWallPlatformStop
	dynWallPlatformStart = func(scene DynScene) (bool, error) {
		if failStart {
			return false, errors.New("host exploded")
		}
		started = append(started, scene.ID)
		return fallback, nil
	}
	dynWallPlatformStop = func() { stops++ }
	t.Cleanup(func() {
		StopDynWall()
		dynWallPlatformStart, dynWallPlatformStop = oldStart, oldStop
	})

	if DynWallRunning() != "" || DynWallFallback() {
		t.Fatal("must start stopped")
	}
	if err := StartDynWall("bogus"); err == nil {
		t.Fatal("unknown scene must error")
	}
	if err := StartDynWall("aurora"); err != nil {
		t.Fatal(err)
	}
	if DynWallRunning() != "aurora" || DynWallFallback() {
		t.Fatalf("running=%q fallback=%v", DynWallRunning(), DynWallFallback())
	}
	if got := SavedDynWallScene(); got != "aurora" {
		t.Fatalf("SavedDynWallScene = %q, want aurora", got)
	}
	// Starting the same scene again is a no-op (no platform restart).
	if err := StartDynWall("aurora"); err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 || stops != 0 {
		t.Fatalf("same-scene start restarted platform: started=%v stops=%d", started, stops)
	}
	// Switching stops the old scene first; fallback flag propagates.
	fallback = true
	if err := StartDynWall("ocean"); err != nil {
		t.Fatal(err)
	}
	if DynWallRunning() != "ocean" || !DynWallFallback() {
		t.Fatalf("running=%q fallback=%v, want ocean/true", DynWallRunning(), DynWallFallback())
	}
	if stops != 1 || len(started) != 2 {
		t.Fatalf("switch: started=%v stops=%d", started, stops)
	}
	// A platform failure leaves nothing running.
	failStart = true
	if err := StartDynWall("fluid"); err == nil {
		t.Fatal("platform failure must surface")
	}
	if DynWallRunning() != "" {
		t.Fatalf("after failed start running=%q", DynWallRunning())
	}
	// Stop is idempotent and clears the remembered scene.
	failStart = false
	fallback = false
	if err := StartDynWall("sakura"); err != nil {
		t.Fatal(err)
	}
	StopDynWall()
	StopDynWall()
	if DynWallRunning() != "" || SavedDynWallScene() != "" {
		t.Fatal("stop must clear running + saved scene")
	}
}

func TestDynWallUnsupportedPlatform(t *testing.T) {
	useTempConfigDir(t)
	oldStart, oldStop := dynWallPlatformStart, dynWallPlatformStop
	dynWallPlatformStart, dynWallPlatformStop = nil, nil
	t.Cleanup(func() { dynWallPlatformStart, dynWallPlatformStop = oldStart, oldStop })
	if err := StartDynWall("aurora"); err == nil {
		t.Fatal("nil platform hook must error, not pretend")
	}
	StopDynWall() // must not panic
}

func TestDynBufferSizeCaps(t *testing.T) {
	cases := []struct{ sw, sh, wantW, wantH int }{
		{1920, 1080, 960, 540},
		{3840, 2160, 960, 540},
		{2560, 1080, 960, 405},
		{800, 450, 800, 450}, // never upscale
		{960, 540, 960, 540}, // exact cap
		{0, 0, 16, 16},       // degenerate input
	}
	for _, c := range cases {
		w, h := dynBufferSize(c.sw, c.sh)
		if w != c.wantW || h != c.wantH {
			t.Fatalf("dynBufferSize(%d,%d) = %dx%d, want %dx%d",
				c.sw, c.sh, w, h, c.wantW, c.wantH)
		}
	}
}

func TestDynFrameIntervalCap(t *testing.T) {
	if got := dynFrameInterval(5); got != 33*time.Millisecond {
		t.Fatalf("fast frame interval %v, want 33ms (~30fps cap)", got)
	}
	if got := dynFrameInterval(24); got != 40*time.Millisecond {
		t.Fatalf("medium frame interval %v, want 40ms", got)
	}
	if got := dynFrameInterval(45); got != 50*time.Millisecond {
		t.Fatalf("slow frame interval %v, want 50ms backoff", got)
	}
}

func TestDynFrameRenderAnimatesAndDeterministic(t *testing.T) {
	const w, h = 160, 90
	for _, s := range DynSceneList() {
		a := renderDynFrame(s.ID, w, h, 0)
		b := renderDynFrame(s.ID, w, h, 0)
		c := renderDynFrame(s.ID, w, h, 2.7)
		if len(a) != w*h {
			t.Fatalf("scene %s frame len %d", s.ID, len(a))
		}
		colours := map[uint32]bool{}
		diff := 0
		for i, px := range a {
			if px != b[i] {
				t.Fatalf("scene %s not deterministic at pixel %d", s.ID, i)
			}
			if px>>24 != 0xFF {
				t.Fatalf("scene %s pixel %d alpha %#x, want opaque", s.ID, i, px>>24)
			}
			colours[px] = true
			if px != c[i] {
				diff++
			}
		}
		if len(colours) < 24 {
			t.Fatalf("scene %s looks flat: %d colours", s.ID, len(colours))
		}
		if diff < w*h/20 {
			t.Fatalf("scene %s barely animates: %d/%d pixels changed", s.ID, diff, w*h)
		}
	}
	if renderDynFrame("bogus", w, h, 0) != nil {
		t.Fatal("unknown scene must render nil")
	}
}

func TestDynParticlesStayInFrame(t *testing.T) {
	for _, id := range []string{"starfield", "aurora", "sakura"} {
		particles := dynParticles(id)
		if len(particles) == 0 {
			t.Fatalf("scene %s has no particles", id)
		}
		for _, p := range particles {
			for _, tm := range []float64{0, 3.3, 61.7, 3600} {
				x, y := petalPos(p, tm)
				if x < 0 || x >= 1 || y < 0 || y >= 1 {
					t.Fatalf("petalPos(%+v,%v) = (%v,%v) out of frame", p, tm, x, y)
				}
				if a := starAlpha(p, tm); a < 0 || a > 1 {
					t.Fatalf("starAlpha = %v out of [0,1]", a)
				}
			}
		}
	}
	// Petals actually fall: same petal lower after 10s (mod wrap).
	p := dynParticles("sakura")[0]
	_, y0 := petalPos(p, 0)
	_, y1 := petalPos(p, 10)
	if y1 == y0 {
		t.Fatal("petal did not move")
	}
	if dynParticles("ocean") != nil {
		t.Fatal("ocean should have no particle overlay")
	}
}
