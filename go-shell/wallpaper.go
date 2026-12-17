package main

// Procedural wallpapers, generated at runtime with the stdlib only.
// No external resource files: the exe renders a PNG into
// %APPDATA%/DeskBrain/wallpapers and points Windows at it.

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
)

type WallpaperStyle struct {
	ID   string
	Name string
}

var WallpaperStyles = []WallpaperStyle{
	{"aurora", "极光"},
	{"starfield", "星空"},
	{"sunset", "日落山峦"},
	{"ocean", "海洋波浪"},
	{"geometric", "几何拼图"},
	{"contour", "等高线"},
	{"sakura", "樱花"},
	{"snowpeak", "雪山月夜"},
	{"cybergrid", "赛博网格"},
	{"fluid", "流体渐变"},
	{"forest", "森林雾"},
	{"dunes", "沙漠丘陵"},
}

// WallpaperIndex resolves a persisted style ID; -1 when unset/unknown.
func WallpaperIndex(id string) int {
	for i, s := range WallpaperStyles {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// NextWallpaperIndex cycles; from unset it starts at the first style.
func NextWallpaperIndex(current int) int {
	if current < 0 || current >= len(WallpaperStyles) {
		return 0
	}
	return (current + 1) % len(WallpaperStyles)
}

type rgbF struct{ r, g, b float64 }

func hex(c uint32) rgbF {
	return rgbF{float64(c>>16&0xFF) / 255, float64(c>>8&0xFF) / 255, float64(c&0xFF) / 255}
}
func mix(a, b rgbF, t float64) rgbF {
	t = clamp01(t)
	return rgbF{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func add(a rgbF, s float64) rgbF { return rgbF{a.r + s, a.g + s, a.b + s} }
func scale(a rgbF, s float64) rgbF {
	return rgbF{a.r * s, a.g * s, a.b * s}
}
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
func smooth(a, b, x float64) float64 {
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}
func (c rgbF) nrgba() color.NRGBA {
	return color.NRGBA{
		uint8(clamp01(c.r) * 255), uint8(clamp01(c.g) * 255),
		uint8(clamp01(c.b) * 255), 255,
	}
}

// hash2 is a deterministic 0..1 hash of integer coords + seed.
func hash2(x, y int, seed uint32) float64 {
	h := fnv.New32a()
	var buf [12]byte
	for i, v := range []uint32{uint32(x), uint32(y), seed} {
		buf[i*4] = byte(v)
		buf[i*4+1] = byte(v >> 8)
		buf[i*4+2] = byte(v >> 16)
		buf[i*4+3] = byte(v >> 24)
	}
	_, _ = h.Write(buf[:])
	return float64(h.Sum32()%100000) / 100000
}

func vgrad(y float64, stops ...rgbF) rgbF {
	if len(stops) == 1 {
		return stops[0]
	}
	pos := clamp01(y) * float64(len(stops)-1)
	i := int(pos)
	if i >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	return mix(stops[i], stops[i+1], pos-float64(i))
}

func glow(c rgbF, dist, radius float64, tint rgbF, strength float64) rgbF {
	g := math.Exp(-dist * dist / (radius * radius))
	return mix(c, tint, clamp01(g*strength))
}

// wallpaperPixel returns the colour at normalised (u,v) in [0,1],
// aspect = width/height so circles stay round.
func wallpaperPixel(style int, u, v, aspect float64) rgbF {
	x := u * aspect
	switch style {
	case 0: // aurora
		c := vgrad(v, hex(0x030816), hex(0x0A1B33), hex(0x123524))
		for i, band := range []struct {
			base, amp, freq float64
			tint            rgbF
		}{
			{0.30, 0.10, 2.2, hex(0x2BFF9A)},
			{0.42, 0.13, 1.6, hex(0x27D8FF)},
			{0.22, 0.08, 3.1, hex(0xB06CFF)},
		} {
			center := band.base + band.amp*math.Sin(u*band.freq*math.Pi+float64(i)*1.7)
			d := math.Abs(v - center)
			c = glow(c, d, 0.10, band.tint, 0.55)
			c = glow(c, d, 0.035, hex(0xE8FFF2), 0.35)
		}
		if hash2(int(u*900), int(v*500), 7) > 0.9985 {
			c = add(c, 0.7)
		}
		ridge := 0.86 + 0.05*math.Sin(u*9.0) + 0.02*math.Sin(u*23.0)
		if v > ridge {
			c = scale(c, 0.25)
		}
		return c
	case 1: // starfield
		c := vgrad(v, hex(0x02030F), hex(0x0B1030), hex(0x1B1440))
		// Milky-way diagonal band.
		d := math.Abs((v - 0.15) - (u-0.1)*0.55)
		c = glow(c, d, 0.16, hex(0x8FA8FF), 0.28)
		c = glow(c, math.Hypot(x-1.25*aspect*0.7, v-0.3), 0.35, hex(0xFF7AD9), 0.16)
		// Stars on a jittered grid.
		gx, gy := int(u*220), int(v*130)
		if hash2(gx, gy, 11) > 0.93 {
			sx := (float64(gx)+hash2(gx, gy, 12))/220 - u
			sy := (float64(gy)+hash2(gx, gy, 13))/130 - v
			bright := math.Exp(-(sx*sx+sy*sy)*90000) * (0.4 + 0.6*hash2(gx, gy, 14))
			c = add(c, bright)
		}
		return c
	case 2: // sunset
		c := vgrad(v, hex(0x2B1055), hex(0xB83A5E), hex(0xFF8C42), hex(0xFFD166))
		sunD := math.Hypot(x-aspect*0.5, v-0.62)
		c = glow(c, sunD, 0.30, hex(0xFFE8A3), 0.65)
		if sunD < 0.11 {
			c = hex(0xFFF3C4)
		}
		layers := []struct {
			base, amp, freq float64
			col             rgbF
		}{
			{0.68, 0.045, 5, hex(0x6D2B52)},
			{0.78, 0.05, 7, hex(0x47204A)},
			{0.88, 0.04, 9, hex(0x241631)},
		}
		for i, l := range layers {
			ridge := l.base + l.amp*math.Sin(u*l.freq*math.Pi+float64(i)*2.1) +
				0.015*math.Sin(u*31+float64(i))
			if v > ridge {
				c = l.col
			}
		}
		return c
	case 3: // ocean
		c := vgrad(v, hex(0x062A4A), hex(0x0B5E7A), hex(0x12A5B4))
		for i := 0; i < 7; i++ {
			base := 0.16 + float64(i)*0.12
			wave := base + 0.035*math.Sin(u*6*math.Pi+float64(i)*1.3) +
				0.012*math.Sin(u*17*math.Pi+float64(i))
			d := math.Abs(v - wave)
			c = glow(c, d, 0.012, hex(0xCFFAFE), 0.55)
			if v > wave {
				c = mix(c, hex(0x083B5C), 0.12)
			}
		}
		c = glow(c, math.Hypot(x-aspect*0.78, v-0.2), 0.28, hex(0xFFF1B8), 0.35)
		return c
	case 4: // geometric: jittered voronoi-ish cells, flat colours
		palette := []rgbF{hex(0x264653), hex(0x2A9D8F), hex(0xE9C46A),
			hex(0xF4A261), hex(0xE76F51), hex(0x457B9D), hex(0x9B5DE5)}
		const cells = 7
		best, second, bestID := 1e9, 1e9, 0
		cx, cy := int(u*cells), int(v*cells)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				gx, gy := cx+dx, cy+dy
				px := (float64(gx) + 0.15 + 0.7*hash2(gx, gy, 21)) / cells
				py := (float64(gy) + 0.15 + 0.7*hash2(gx, gy, 22)) / cells
				d := math.Hypot((u-px)*aspect, v-py)
				if d < best {
					second, best, bestID = best, d, gx*31+gy*17
				} else if d < second {
					second = d
				}
			}
		}
		c := palette[((bestID%len(palette))+len(palette))%len(palette)]
		if second-best < 0.012 { // cell borders
			c = scale(c, 0.55)
		}
		return mix(c, hex(0x10131F), v*0.18)
	case 5: // contour lines
		c := vgrad(v, hex(0x0D1B2A), hex(0x1B3A4B))
		field := math.Sin(x*3.1+math.Sin(v*4.2)*1.4) +
			math.Cos(v*4.6+math.Sin(x*2.3)*1.2) +
			0.6*math.Sin((x+v)*5.0)
		line := math.Abs(math.Mod(field*2.2, 1.0) - 0.5)
		c = glow(c, line, 0.045, hex(0x64DFDF), 0.75)
		c = glow(c, math.Hypot(x-aspect*0.3, v-0.35), 0.4, hex(0x4361EE), 0.25)
		return c
	case 6: // sakura
		c := vgrad(v, hex(0xFFF0F3), hex(0xFFC2D4), hex(0xFF8FA3))
		c = glow(c, math.Hypot(x-aspect*0.82, v-0.18), 0.3, hex(0xFFFFFF), 0.5)
		// Falling petals: soft ellipses on a jittered grid.
		gx, gy := int(u*26), int(v*16)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				px := (float64(gx+dx) + hash2(gx+dx, gy+dy, 31)) / 26
				py := (float64(gy+dy) + hash2(gx+dx, gy+dy, 32)) / 16
				d := math.Hypot((u-px)*aspect*1.8, (v-py)*3.2)
				if hash2(gx+dx, gy+dy, 33) > 0.35 {
					c = glow(c, d, 0.035, hex(0xFF5D8F), 0.55)
				}
			}
		}
		// Branch silhouette from top-left.
		branch := math.Abs(v - (0.05 + u*0.28 + 0.03*math.Sin(u*14)))
		if u < 0.55 {
			c = glow(c, branch, 0.008, hex(0x5C374C), 0.85)
		}
		return c
	case 7: // snowpeak
		c := vgrad(v, hex(0x0B1026), hex(0x24365E), hex(0x5B7DB1))
		moonD := math.Hypot(x-aspect*0.78, v-0.2)
		c = glow(c, moonD, 0.22, hex(0xEAF2FF), 0.5)
		if moonD < 0.055 {
			c = hex(0xF4F8FF)
		}
		if hash2(int(u*800), int(v*450), 41) > 0.9988 && v < 0.5 {
			c = add(c, 0.6)
		}
		layers := []struct {
			base, amp, freq float64
			col, snow       rgbF
		}{
			{0.55, 0.16, 3, hex(0x33415C), hex(0xDCE9F7)},
			{0.68, 0.13, 4, hex(0x222E45), hex(0xC9D9EE)},
			{0.82, 0.08, 6, hex(0x141C2E), hex(0xAFC6E2)},
		}
		for i, l := range layers {
			ridge := l.base - l.amp*math.Abs(math.Sin(u*l.freq*math.Pi+float64(i)*1.9))
			if v > ridge {
				c = l.col
				if v < ridge+0.035 { // snow cap near the ridge line
					c = mix(l.snow, l.col, (v-ridge)/0.035)
				}
			}
		}
		return c
	case 8: // cybergrid
		c := vgrad(v, hex(0x05010F), hex(0x1B0533), hex(0x2D0A4E))
		c = glow(c, math.Hypot(x-aspect*0.5, v-0.52), 0.34, hex(0xFF2E97), 0.45)
		if math.Hypot(x-aspect*0.5, v-0.52) < 0.13 && v < 0.52 {
			c = mix(c, hex(0xFFB347), 0.8)
		}
		horizon := 0.55
		if v > horizon {
			t := (v - horizon) / (1 - horizon)
			// Perspective rows + converging columns.
			row := math.Abs(math.Mod(1.0/(t+0.06), 1.0) - 0.5)
			col := math.Abs(math.Mod((u-0.5)/(t+0.08)*1.4, 1.0) - 0.5)
			line := math.Min(row*0.14, col*0.05)
			c = glow(c, line, 0.012, hex(0x00F5FF), 0.8)
			c = mix(c, hex(0x0A0221), t*0.35)
		}
		return c
	case 9: // fluid blobs
		c := hex(0x0F0C29)
		blobs := []struct {
			x, y, r float64
			col     rgbF
		}{
			{0.22, 0.3, 0.42, hex(0x7B2FF7)},
			{0.75, 0.22, 0.36, hex(0xF107A3)},
			{0.55, 0.75, 0.46, hex(0x00C9FF)},
			{0.15, 0.85, 0.34, hex(0x92FE9D)},
			{0.9, 0.8, 0.3, hex(0xFF8A00)},
		}
		for _, b := range blobs {
			d := math.Hypot(x-b.x*aspect, v-b.y)
			c = glow(c, d, b.r, b.col, 0.62)
		}
		return c
	case 10: // forest fog
		c := vgrad(v, hex(0xDCE9DC), hex(0x9DB89A), hex(0x5F7D5E))
		c = glow(c, math.Hypot(x-aspect*0.5, v-0.3), 0.34, hex(0xFFF6D8), 0.55)
		for layer := 0; layer < 4; layer++ {
			base := 0.52 + float64(layer)*0.13
			col := mix(hex(0x6E8F6A), hex(0x16281A), float64(layer)/3)
			// Pine silhouettes: triangles on a jittered row.
			trees := 14 + layer*5
			tx := u * float64(trees)
			idx := int(tx)
			local := tx - float64(idx)
			hgt := 0.16 + 0.1*hash2(idx, layer, 51)
			halfW := 0.5 * (1 - (base-v)/hgt)
			if v <= base && v >= base-hgt && math.Abs(local-0.5) < halfW {
				c = col
			}
			if v > base {
				c = mix(c, col, 0.85)
			}
			// Fog band between layers.
			c = glow(c, math.Abs(v-base), 0.03, hex(0xEFF5EC), 0.35)
		}
		return c
	default: // dunes
		c := vgrad(v, hex(0xF7D08A), hex(0xF2A65A), hex(0xD97B36))
		c = glow(c, math.Hypot(x-aspect*0.24, v-0.24), 0.26, hex(0xFFF3D6), 0.6)
		layers := []struct {
			base, amp, freq float64
			col             rgbF
		}{
			{0.5, 0.07, 2.2, hex(0xE89B4C)},
			{0.64, 0.08, 1.7, hex(0xD97F35)},
			{0.78, 0.07, 2.6, hex(0xB95F26)},
			{0.9, 0.05, 3.4, hex(0x8F451C)},
		}
		for i, l := range layers {
			ridge := l.base + l.amp*math.Sin(u*l.freq*math.Pi+float64(i)*2.4)
			if v > ridge {
				shade := 0.9 + 0.1*math.Cos(u*l.freq*math.Pi+float64(i)*2.4)
				c = scale(l.col, shade)
			}
		}
		return c
	}
}

// GenerateWallpaperPNG renders a style at w*h and returns PNG bytes.
// Deterministic: same style+size always yields identical bytes.
func GenerateWallpaperPNG(style, w, h int) ([]byte, error) {
	if style < 0 || style >= len(WallpaperStyles) {
		return nil, fmt.Errorf("unknown wallpaper style %d", style)
	}
	if w < 16 || h < 16 {
		return nil, fmt.Errorf("wallpaper size too small: %dx%d", w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	aspect := float64(w) / float64(h)
	for yy := 0; yy < h; yy++ {
		v := (float64(yy) + 0.5) / float64(h)
		for xx := 0; xx < w; xx++ {
			u := (float64(xx) + 0.5) / float64(w)
			img.SetNRGBA(xx, yy, wallpaperPixel(style, u, v, aspect).nrgba())
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WallpaperFileName is the cache file name for a style at a size.
func WallpaperFileName(style, w, h int) string {
	return fmt.Sprintf("%s-%dx%d.png", WallpaperStyles[style].ID, w, h)
}
