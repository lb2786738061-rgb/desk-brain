package main

// Dynamic wallpaper: procedural animated scenes rendered into a
// low-resolution pixel buffer and upscaled by GDI onto a WorkerW host
// window under the desktop icons (dynwall_windows.go). This file is
// the cross-platform half: scene catalogue, the frame renderer, and
// the start/stop state machine. The Windows half injects platform
// hooks from its init(); on other platforms StartDynWall reports the
// feature as unsupported instead of pretending.
//
// CPU budget: the buffer is capped at 960x540 and upscaled, the
// frame rate is capped at 30fps (and backed off when a frame runs
// long), background maths is separable (per-column / per-row terms
// precomputed once per frame) and glow falloff uses a lookup table,
// so the per-pixel inner loop is plain arithmetic — no transcendentals
// and no hashing per pixel.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DynScene describes one animated wallpaper scene.
type DynScene struct {
	ID   string // stable ID, e.g. "aurora"
	Name string // Chinese display name, e.g. "极光"
	// StaticStyle is the existing static wallpaper style this scene
	// maps to, used when the WorkerW host is unavailable and the
	// fallback rotates static wallpapers instead.
	StaticStyle string
}

var dynScenes = []DynScene{
	{"aurora", "极光", "aurora"},
	{"starfield", "星空粒子", "starfield"},
	{"sakura", "樱花飘落", "sakura"},
	{"ocean", "海洋波浪", "ocean"},
	{"cybergrid", "赛博网格", "cybergrid"},
	{"fluid", "流体渐变", "fluid"},
}

// DynSceneList returns the scene catalogue (ID + Chinese name +
// static fallback style) for menus.
func DynSceneList() []DynScene {
	out := make([]DynScene, len(dynScenes))
	copy(out, dynScenes)
	return out
}

// DynWallScenes returns one "id 中文名" string per scene, e.g.
// "aurora 极光". Split on the first space to recover the ID.
func DynWallScenes() []string {
	out := make([]string, len(dynScenes))
	for i, s := range dynScenes {
		out[i] = s.ID + " " + s.Name
	}
	return out
}

// DynSceneByID looks up a scene by ID.
func DynSceneByID(id string) (DynScene, bool) {
	for _, s := range dynScenes {
		if s.ID == id {
			return s, true
		}
	}
	return DynScene{}, false
}

// ---- Start/stop state machine ----

// Platform hooks, installed by dynwall_windows.go's init(). The start
// hook reports whether it had to fall back to static-wallpaper
// rotation because no WorkerW host was available. Tests substitute
// fakes; nil hooks mean "unsupported on this platform".
var (
	dynWallPlatformStart func(scene DynScene) (fallback bool, err error)
	dynWallPlatformStop  func()
)

var (
	dynWallOpMu     sync.Mutex // serialises Start/Stop against each other
	dynWallMu       sync.Mutex // guards the two fields below
	dynWallScene    string
	dynWallFallback bool
)

// StartDynWall starts (or switches to) an animated scene. Starting
// the scene that is already running is a no-op. If the WorkerW host
// cannot be obtained on Windows, this still succeeds by rotating the
// existing static wallpapers on a timer; DynWallFallback reports that
// degraded mode so the UI can tell the user. The chosen scene is
// remembered in dynwall.json for SavedDynWallScene (restore on next
// launch is the caller's decision).
//
// On Windows, call StartDynWall/StopDynWall from the UI thread: the
// host window is created and destroyed there.
func StartDynWall(sceneID string) error {
	scene, ok := DynSceneByID(sceneID)
	if !ok {
		return fmt.Errorf("未知动态壁纸场景: %q", sceneID)
	}
	dynWallOpMu.Lock()
	defer dynWallOpMu.Unlock()
	if DynWallRunning() == sceneID {
		return nil
	}
	if dynWallPlatformStart == nil {
		return fmt.Errorf("动态壁纸仅支持 Windows")
	}
	if DynWallRunning() != "" && dynWallPlatformStop != nil {
		dynWallPlatformStop()
		dynWallSetState("", false)
	}
	fallback, err := dynWallPlatformStart(scene)
	if err != nil {
		dynWallSetState("", false)
		return err
	}
	dynWallSetState(sceneID, fallback)
	saveDynWallScene(sceneID)
	return nil
}

// StopDynWall stops the animation (or the fallback rotation) and
// removes the host window, revealing the static wallpaper underneath.
// It does not change the static wallpaper itself. Safe to call when
// nothing is running.
func StopDynWall() {
	dynWallOpMu.Lock()
	defer dynWallOpMu.Unlock()
	if DynWallRunning() == "" {
		return
	}
	if dynWallPlatformStop != nil {
		dynWallPlatformStop()
	}
	dynWallSetState("", false)
	saveDynWallScene("")
}

// DynWallRunning returns the running scene ID, or "" when stopped.
func DynWallRunning() string {
	dynWallMu.Lock()
	defer dynWallMu.Unlock()
	return dynWallScene
}

// DynWallFallback reports whether the running scene degraded to
// static-wallpaper rotation because the WorkerW host failed.
func DynWallFallback() bool {
	dynWallMu.Lock()
	defer dynWallMu.Unlock()
	return dynWallScene != "" && dynWallFallback
}

func dynWallSetState(scene string, fallback bool) {
	dynWallMu.Lock()
	dynWallScene = scene
	dynWallFallback = fallback
	dynWallMu.Unlock()
}

// dynWallSetFallback is called by the Windows loop if the host is
// lost mid-run (e.g. Explorer restart) and re-hosting fails.
func dynWallSetFallback(fallback bool) {
	dynWallMu.Lock()
	if dynWallScene != "" {
		dynWallFallback = fallback
	}
	dynWallMu.Unlock()
}

// ---- Remembered scene (dynwall.json next to theme.json) ----

func dynWallFilePath() string {
	return filepath.Join(deskBrainConfigDir(), "dynwall.json")
}

func saveDynWallScene(sceneID string) {
	// Best effort: failing to remember the choice must not fail the
	// start/stop itself.
	_ = writeJSONAtomic(dynWallFilePath(), map[string]string{"scene": sceneID})
}

// SavedDynWallScene returns the scene chosen last time, or "" if none
// (never started, stopped, or the record is unreadable/unknown).
func SavedDynWallScene() string {
	data, err := os.ReadFile(dynWallFilePath())
	if err != nil {
		return ""
	}
	var rec struct {
		Scene string `json:"scene"`
	}
	if json.Unmarshal(data, &rec) != nil {
		return ""
	}
	if _, ok := DynSceneByID(rec.Scene); !ok {
		return ""
	}
	return rec.Scene
}

// ---- Frame sizing / pacing (pure, unit-tested) ----

const (
	dynMaxBufferW = 960
	dynMaxBufferH = 540
	// dynFallbackInterval is how often the static-wallpaper fallback
	// rotates to the next built-in style.
	dynFallbackInterval = 60 * time.Second
)

// dynBufferSize is the render buffer size for a screen: the screen
// size scaled down to fit the caps, never upscaled. The GDI blit
// stretches it back to full screen; these scenes are soft gradients
// and particles, so the upscale is not noticeable.
func dynBufferSize(screenW, screenH int) (int, int) {
	if screenW < 16 || screenH < 16 {
		return 16, 16
	}
	scale := math.Min(1, math.Min(
		float64(dynMaxBufferW)/float64(screenW),
		float64(dynMaxBufferH)/float64(screenH)))
	w := int(float64(screenW) * scale)
	h := int(float64(screenH) * scale)
	if w < 16 {
		w = 16
	}
	if h < 16 {
		h = 16
	}
	return w, h
}

// dynFrameInterval caps animation at 30fps and backs off to 25/20fps
// when frames run long, so a slow machine degrades frame rate instead
// of burning a core.
func dynFrameInterval(avgFrameMs float64) time.Duration {
	switch {
	case avgFrameMs <= 20:
		return 33 * time.Millisecond // ~30fps cap
	case avgFrameMs <= 28:
		return 40 * time.Millisecond
	default:
		return 50 * time.Millisecond
	}
}

// ---- Renderer ----

// expNegTable[i] = exp(-i/128) for i in [0,2048], covering exp(-x)
// for x in [0,16]; beyond that the glow is invisible anyway.
var expNegTable [2049]float64

func init() {
	for i := range expNegTable {
		expNegTable[i] = math.Exp(-float64(i) / 128)
	}
}

func expNeg(x float64) float64 {
	if x >= 16 {
		return 0
	}
	if x <= 0 {
		return 1
	}
	return expNegTable[int(x*128)]
}

// dynParticle is one deterministic star/petal. Positions are pure
// functions of time, so frames are reproducible and no per-frame
// state can drift.
type dynParticle struct {
	x, y  float64 // base position in [0,1]
	size  float64 // radius as a fraction of buffer height
	speed float64
	phase float64
	sway  float64
}

func dynParticles(sceneID string) []dynParticle {
	var n int
	var seed uint32
	switch sceneID {
	case "starfield":
		n, seed = 260, 101
	case "aurora":
		n, seed = 130, 102
	case "sakura":
		n, seed = 90, 103
	default:
		return nil
	}
	out := make([]dynParticle, n)
	for i := range out {
		out[i] = dynParticle{
			x:     hash2(i, 1, seed),
			y:     hash2(i, 2, seed),
			size:  0.004 + 0.014*hash2(i, 3, seed),
			speed: 0.5 + hash2(i, 4, seed),
			phase: hash2(i, 5, seed) * 2 * math.Pi,
			sway:  0.5 + hash2(i, 6, seed),
		}
	}
	return out
}

// starAlpha is a star's twinkle brightness at time t, in [0.15,1].
func starAlpha(p dynParticle, t float64) float64 {
	return 0.15 + 0.85*(0.5+0.5*math.Sin(t*(0.8+p.speed)+p.phase))
}

// petalPos is a sakura petal's centre at time t: it falls, sways and
// wraps around the screen edges. Always in [0,1]x[0,1].
func petalPos(p dynParticle, t float64) (float64, float64) {
	y := math.Mod(p.y+t*0.022*p.speed, 1)
	x := math.Mod(p.x+0.025*p.sway*math.Sin(t*0.9+p.phase)+t*0.004, 1)
	if x < 0 {
		x++
	}
	return x, y
}

// dynRenderer renders one scene at a fixed buffer size. Reused across
// frames; not safe for concurrent use (the Windows loop owns it).
type dynRenderer struct {
	scene     DynScene
	w, h      int
	pix       []uint32 // 0xAARRGGBB, top-down, len w*h
	particles []dynParticle
	rowBase   []rgbF // per-row background gradient
}

func newDynRenderer(scene DynScene, w, h int) *dynRenderer {
	return &dynRenderer{
		scene:     scene,
		w:         w,
		h:         h,
		pix:       make([]uint32, w*h),
		particles: dynParticles(scene.ID),
		rowBase:   make([]rgbF, h),
	}
}

func clamp255(v float64) uint32 {
	return uint32(min(max(v, 0), 1) * 255)
}

func packARGB(c rgbF) uint32 {
	return 0xFF000000 | clamp255(c.r)<<16 | clamp255(c.g)<<8 | clamp255(c.b)
}

// packRGB packs channel floats directly; the scene inner loops work
// in bare channels to avoid struct copies and function-call mixes.
func packRGB(r, g, b float64) uint32 {
	return 0xFF000000 | clamp255(r)<<16 | clamp255(g)<<8 | clamp255(b)
}

// blendPix mixes a tint into an already-packed pixel (particles).
func (r *dynRenderer) blendPix(x, y int, tint rgbF, alpha float64) {
	if x < 0 || x >= r.w || y < 0 || y >= r.h || alpha <= 0 {
		return
	}
	i := y*r.w + x
	px := r.pix[i]
	cur := rgbF{
		float64(px>>16&0xFF) / 255,
		float64(px>>8&0xFF) / 255,
		float64(px&0xFF) / 255,
	}
	r.pix[i] = packARGB(mix(cur, tint, alpha))
}

func (r *dynRenderer) fillRows(stops ...rgbF) {
	for y := 0; y < r.h; y++ {
		r.rowBase[y] = vgrad((float64(y)+0.5)/float64(r.h), stops...)
	}
}

// render draws the frame at time t (seconds, any epoch) into r.pix.
func (r *dynRenderer) render(t float64) {
	switch r.scene.ID {
	case "aurora":
		r.renderAurora(t)
	case "starfield":
		r.renderStarfield(t)
	case "sakura":
		r.renderSakura(t)
	case "ocean":
		r.renderOcean(t)
	case "cybergrid":
		r.renderCybergrid(t)
	case "fluid":
		r.renderFluid(t)
	default:
		r.fillRows(hex(0x10131F))
		for y := 0; y < r.h; y++ {
			for x := 0; x < r.w; x++ {
				r.pix[y*r.w+x] = packARGB(r.rowBase[y])
			}
		}
	}
}

// The scene renderers below share one shape: per-column and per-row
// terms are precomputed once per frame, and the per-pixel inner loop
// is bare channel arithmetic with reciprocal multiplies instead of
// divisions and table-lookup glow falloff. Measured on the build VM
// (throttled shared vCPU) a 960x540 frame takes a few ms per scene;
// a real desktop core is several times faster.

func (r *dynRenderer) renderAurora(t float64) {
	r.fillRows(hex(0x030816), hex(0x0A1B33), hex(0x123524))
	bands := []struct {
		base, amp, freq, speed float64
		tint                   rgbF
	}{
		{0.30, 0.10, 2.2, 0.11, hex(0x2BFF9A)},
		{0.42, 0.13, 1.6, 0.07, hex(0x27D8FF)},
		{0.22, 0.08, 3.1, 0.15, hex(0xB06CFF)},
	}
	// Per-column band centres + shimmer, computed once per frame.
	centers := make([][]float64, len(bands))
	shimmer := make([][]float64, len(bands))
	ridge := make([]float64, r.w)
	for i, b := range bands {
		centers[i] = make([]float64, r.w)
		shimmer[i] = make([]float64, r.w)
		for x := 0; x < r.w; x++ {
			u := (float64(x) + 0.5) / float64(r.w)
			centers[i][x] = b.base + b.amp*math.Sin(u*b.freq*math.Pi+t*b.speed*2*math.Pi+float64(i)*1.7)
			shimmer[i][x] = 0.7 + 0.3*math.Sin(u*9-t*0.7+float64(i)*2.0)
		}
	}
	for x := 0; x < r.w; x++ {
		u := (float64(x) + 0.5) / float64(r.w)
		ridge[x] = 0.86 + 0.05*math.Sin(u*9.0) + 0.02*math.Sin(u*23.0)
	}
	white := hex(0xE8FFF2)
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		base := r.rowBase[y]
		row := r.pix[y*r.w : (y+1)*r.w]
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			for i, b := range bands {
				dv := v - centers[i][x]
				d := dv * 10 // /0.10 band radius
				k := 0.55 * shimmer[i][x] * expNeg(d*d)
				cR += (b.tint.r - cR) * k
				cG += (b.tint.g - cG) * k
				cB += (b.tint.b - cB) * k
				d2 := dv * 28.571 // /0.035 bright core
				k2 := 0.30 * shimmer[i][x] * expNeg(d2*d2)
				cR += (white.r - cR) * k2
				cG += (white.g - cG) * k2
				cB += (white.b - cB) * k2
			}
			if v > ridge[x] {
				cR, cG, cB = cR*0.25, cG*0.25, cB*0.25
			}
			row[x] = packRGB(cR, cG, cB)
		}
	}
	r.drawStars(t, 0.55) // sparse stars above the ridge line
}

func (r *dynRenderer) renderStarfield(t float64) {
	r.fillRows(hex(0x02030F), hex(0x0B1030), hex(0x1B1440))
	aspect := float64(r.w) / float64(r.h)
	nebula := []struct {
		cx, cy, invR2, strength float64
		tint                    rgbF
	}{
		{0.72, 0.30, 1 / (0.35 * 0.35), 0.16, hex(0xFF7AD9)},
		{0.20, 0.75, 1 / (0.40 * 0.40), 0.14, hex(0x27D8FF)},
	}
	milky := hex(0x8FA8FF)
	drift := 0.01 * math.Sin(t*0.05)
	du := 1 / float64(r.w)
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		base := r.rowBase[y]
		row := r.pix[y*r.w : (y+1)*r.w]
		u := 0.5 * du
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			// Milky-way diagonal band, drifting very slowly.
			d := ((v - 0.15) - (u-0.1)*0.55 + drift) * 6.25 // /0.16
			k := 0.28 * expNeg(d*d)
			cR += (milky.r - cR) * k
			cG += (milky.g - cG) * k
			cB += (milky.b - cB) * k
			for _, nb := range nebula {
				dx := (u - nb.cx) * aspect
				dy := v - nb.cy
				if q := (dx*dx + dy*dy) * nb.invR2; q < 16 {
					kn := nb.strength * expNeg(q)
					cR += (nb.tint.r - cR) * kn
					cG += (nb.tint.g - cG) * kn
					cB += (nb.tint.b - cB) * kn
				}
			}
			row[x] = packRGB(cR, cG, cB)
			u += du
		}
	}
	r.drawStars(t, 1.0)
}

// drawStars overlays twinkling star particles; maxY limits them to
// the upper part of the frame (aurora ridge).
func (r *dynRenderer) drawStars(t, maxY float64) {
	white := rgbF{1, 1, 1}
	for _, p := range r.particles {
		if p.y > maxY {
			continue
		}
		a := starAlpha(p, t)
		x := int(p.x * float64(r.w))
		y := int(p.y * float64(r.h))
		r.blendPix(x, y, white, a)
		if p.size > 0.012 { // brighter stars get a small cross
			r.blendPix(x-1, y, white, a*0.35)
			r.blendPix(x+1, y, white, a*0.35)
			r.blendPix(x, y-1, white, a*0.35)
			r.blendPix(x, y+1, white, a*0.35)
		}
	}
}

func (r *dynRenderer) renderSakura(t float64) {
	r.fillRows(hex(0xFFF0F3), hex(0xFFC2D4), hex(0xFF8FA3))
	hill := make([]float64, r.w)
	for x := 0; x < r.w; x++ {
		u := (float64(x) + 0.5) / float64(r.w)
		hill[x] = 0.88 + 0.04*math.Sin(u*5.0+1.2) + 0.015*math.Sin(u*13.0)
	}
	hillCol := hex(0xC96F8A)
	aspect := float64(r.w) / float64(r.h)
	du := 1 / float64(r.w)
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		base := r.rowBase[y]
		row := r.pix[y*r.w : (y+1)*r.w]
		dy := v - 0.18
		u := 0.5 * du
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			if v > hill[x] {
				cR += (hillCol.r - cR) * 0.75
				cG += (hillCol.g - cG) * 0.75
				cB += (hillCol.b - cB) * 0.75
			}
			dx := (u - 0.82) * aspect
			if q := (dx*dx + dy*dy) * 11.111; q < 16 { // sun glow, /0.30^2
				k := 0.5 * expNeg(q)
				cR += (1 - cR) * k
				cG += (1 - cG) * k
				cB += (1 - cB) * k
			}
			row[x] = packRGB(cR, cG, cB)
			u += du
		}
	}
	// Falling petals: soft ellipses whose vertical radius flutters
	// as they tumble.
	petal := hex(0xFF5D8F)
	petalLight := hex(0xFFD6E4)
	for _, p := range r.particles {
		px, py := petalPos(p, t)
		cx := px * float64(r.w)
		cy := py * float64(r.h)
		rx := p.size * float64(r.h) * 1.6
		ry := rx * (0.45 + 0.4*(0.5+0.5*math.Sin(t*2.2*p.speed+p.phase)))
		if rx < 1.5 {
			rx = 1.5
		}
		if ry < 1 {
			ry = 1
		}
		tint := petal
		if p.sway > 1.1 {
			tint = petalLight
		}
		for dy := -int(ry); dy <= int(ry); dy++ {
			f := 1 - float64(dy*dy)/(ry*ry)
			if f <= 0 {
				continue
			}
			half := int(rx * math.Sqrt(f))
			alpha := 0.35 + 0.45*f
			for dx := -half; dx <= half; dx++ {
				r.blendPix(int(cx)+dx, int(cy)+dy, tint, alpha)
			}
		}
	}
}

func (r *dynRenderer) renderOcean(t float64) {
	r.fillRows(hex(0x062A4A), hex(0x0B5E7A), hex(0x12A5B4))
	const waves = 7
	// Wave centres per column, flat [x*waves+i]; centres stay sorted
	// (spacing 0.12 > total amplitude 0.047), which the inner loop
	// relies on to only foam-shade the two nearest waves.
	centers := make([]float64, r.w*waves)
	for x := 0; x < r.w; x++ {
		u := (float64(x) + 0.5) / float64(r.w)
		for i := 0; i < waves; i++ {
			centers[x*waves+i] = 0.16 + float64(i)*0.12 +
				0.035*math.Sin(u*6*math.Pi+t*1.1+float64(i)*1.3) +
				0.012*math.Sin(u*17*math.Pi-t*0.7+float64(i))
		}
	}
	foam := hex(0xCFFAFE)
	deep := hex(0x083B5C)
	sun := hex(0xFFF1B8)
	aspect := float64(r.w) / float64(r.h)
	du := 1 / float64(r.w)
	// darken[k] = 1-0.88^k: cumulative mix toward deep below k waves.
	darken := [waves + 1]float64{}
	for k := 1; k <= waves; k++ {
		darken[k] = 1 - math.Pow(0.88, float64(k))
	}
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		base := r.rowBase[y]
		row := r.pix[y*r.w : (y+1)*r.w]
		dySun := v - 0.2
		u := 0.5 * du
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			dxSun := (u - 0.78) * aspect
			if q := (dxSun*dxSun + dySun*dySun) * 12.755; q < 16 { // /0.28^2
				k := 0.35 * expNeg(q)
				cR += (sun.r - cR) * k
				cG += (sun.g - cG) * k
				cB += (sun.b - cB) * k
			}
			col := centers[x*waves : x*waves+waves]
			above := 0 // waves whose centre is above this pixel
			for above < waves && v > col[above] {
				above++
			}
			if above > 0 {
				k := darken[above]
				cR += (deep.r - cR) * k
				cG += (deep.g - cG) * k
				cB += (deep.b - cB) * k
			}
			// Foam lines: only the nearest wave above and below can
			// be within the thin foam radius.
			for _, i := range [2]int{above - 1, above} {
				if i < 0 || i >= waves {
					continue
				}
				d := (v - col[i]) * 83.333 // /0.012 foam radius
				if d*d < 16 {
					k := 0.55 * expNeg(d*d)
					cR += (foam.r - cR) * k
					cG += (foam.g - cG) * k
					cB += (foam.b - cB) * k
				}
			}
			row[x] = packRGB(cR, cG, cB)
			u += du
		}
	}
}

func (r *dynRenderer) renderCybergrid(t float64) {
	r.fillRows(hex(0x05010F), hex(0x1B0533), hex(0x2D0A4E))
	const horizon = 0.55
	aspect := float64(r.w) / float64(r.h)
	sunTop, sunBot := hex(0xFFB347), hex(0xFF2E97)
	grid := hex(0x00F5FF)
	ground := hex(0x0A0221)
	du := 1 / float64(r.w)
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		base := r.rowBase[y]
		row := r.pix[y*r.w : (y+1)*r.w]
		tt := (v - horizon) / (1 - horizon)
		// Per-row terms: perspective row line, column phase step,
		// sun stripe gap, horizon glow.
		rowK := 0.0
		colStep := 0.0
		colPhase := 0.0
		groundK := 0.0
		fade := 0.0
		if v > horizon {
			phase := math.Mod(0.55/(tt+0.06)-t*0.35, 1)
			if phase < 0 {
				phase++
			}
			d := math.Min(phase, 1-phase) * 14.286 // /0.07
			rowK = expNeg(d * d)
			// Column phase advances incrementally across the row;
			// the step is always < 0.02, so one conditional wrap
			// keeps it in [0,1) — no per-pixel Mod/division.
			colScale := 1.4 / (tt + 0.08)
			colStep = colScale * du
			colPhase = math.Mod(-0.5*colScale, 1)
			if colPhase < 0 {
				colPhase++
			}
			groundK = 0.35 + 0.4*tt
			fade = 0.25 + 0.75*tt
		}
		sunGap := false
		if v < 0.52 && v > 0.40 {
			// Synthwave stripes widening toward the sun's base.
			phase := math.Mod((0.52-v)*22+t*0.4, 1)
			sunGap = phase < (0.52-v)*2.2
		}
		dh := (v - horizon) * 166.667 // /0.006 horizon line
		horizonK := 0.6 * expNeg(dh*dh)
		sunMix := clamp01((v - 0.39) / 0.13)
		dy := v - 0.52
		u := 0.5 * du
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			dx := (u - 0.5) * aspect
			d2 := dx*dx + dy*dy
			if q := d2 * 8.65; q < 16 { // sun glow, /0.34^2
				k := 0.45 * expNeg(q)
				cR += (sunBot.r - cR) * k
				cG += (sunBot.g - cG) * k
				cB += (sunBot.b - cB) * k
			}
			if d2 < 0.0169 && v < 0.52 && !sunGap { // sun disc
				cR = sunTop.r + (sunBot.r-sunTop.r)*sunMix
				cG = sunTop.g + (sunBot.g-sunTop.g)*sunMix
				cB = sunTop.b + (sunBot.b-sunTop.b)*sunMix
			}
			if v > horizon {
				cR += (ground.r - cR) * groundK
				cG += (ground.g - cG) * groundK
				cB += (ground.b - cB) * groundK
				dc := math.Min(colPhase, 1-colPhase) * 20 // /0.05
				k := math.Max(rowK, expNeg(dc*dc)) * fade * 0.85
				cR += (grid.r - cR) * k
				cG += (grid.g - cG) * k
				cB += (grid.b - cB) * k
				colPhase += colStep
				if colPhase >= 1 {
					colPhase -= 1
				}
			}
			if horizonK > 0.001 {
				cR += (grid.r - cR) * horizonK
				cG += (grid.g - cG) * horizonK
				cB += (grid.b - cB) * horizonK
			}
			row[x] = packRGB(cR, cG, cB)
			u += du
		}
	}
}

func (r *dynRenderer) renderFluid(t float64) {
	base := hex(0x0F0C29)
	blobs := []struct {
		px, py, sx, sy, radius float64
		col                    rgbF
	}{
		{0.0, 1.3, 0.11, 0.09, 0.42, hex(0x7B2FF7)},
		{2.1, 0.4, 0.09, 0.13, 0.36, hex(0xF107A3)},
		{4.0, 2.6, 0.13, 0.08, 0.46, hex(0x00C9FF)},
		{1.2, 4.4, 0.08, 0.11, 0.34, hex(0x92FE9D)},
		{5.3, 3.1, 0.10, 0.10, 0.30, hex(0xFF8A00)},
	}
	type blobNow struct {
		cx, cy, invR2 float64
		col           rgbF
	}
	now := make([]blobNow, len(blobs))
	for i, b := range blobs {
		now[i] = blobNow{
			cx:    0.5 + 0.34*math.Sin(t*b.sx*2*math.Pi+b.px),
			cy:    0.5 + 0.34*math.Cos(t*b.sy*2*math.Pi+b.py),
			invR2: 1 / (b.radius * b.radius),
			col:   b.col,
		}
	}
	aspect := float64(r.w) / float64(r.h)
	du := 1 / float64(r.w)
	for y := 0; y < r.h; y++ {
		v := (float64(y) + 0.5) / float64(r.h)
		row := r.pix[y*r.w : (y+1)*r.w]
		u := 0.5 * du
		for x := 0; x < r.w; x++ {
			cR, cG, cB := base.r, base.g, base.b
			for _, b := range now {
				dx := (u - b.cx) * aspect
				dy := v - b.cy
				if q := (dx*dx + dy*dy) * b.invR2; q < 16 {
					k := 0.62 * expNeg(q)
					cR += (b.col.r - cR) * k
					cG += (b.col.g - cG) * k
					cB += (b.col.b - cB) * k
				}
			}
			row[x] = packRGB(cR, cG, cB)
			u += du
		}
	}
}

// renderDynFrame renders one frame into a fresh buffer. Used by
// tests; the Windows loop reuses a dynRenderer instead.
func renderDynFrame(sceneID string, w, h int, t float64) []uint32 {
	scene, ok := DynSceneByID(sceneID)
	if !ok {
		return nil
	}
	r := newDynRenderer(scene, w, h)
	r.render(t)
	return r.pix
}
