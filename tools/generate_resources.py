#!/usr/bin/env python3
"""DeskBrain resource generator. Deterministic (fixed seed), stdlib only.

Generates, under resources/:
  wallpapers/  76 procedural SVG wallpapers (1920x1080 viewBox, 19 styles)
  icons/       96 hand-drawn-style line SVG icons
  themes/      24 theme JSON files (tokens match core theme module)
  widget-skins/ 16 widget skin JSON files
  cursors/     4 cursor sets (SVG + manifest)
  sounds/      8 WebAudio synth recipes (JSON, no binary audio)
  dynamic-wallpapers/ 12 self-contained HTML+Canvas animated scenes
  catalog.json full manifest with sha256 + byte counts, validated on write
All assets are self-generated; no third-party artwork.
"""
import hashlib, json, math, random, sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parent))
import dynamic_scenes
import resource_pack_v3 as v3

ROOT = Path(__file__).resolve().parent.parent
RES = ROOT / "resources"
rng = random.Random(20261216)

PALETTES = [
    ("#0b1020", "#7c5cff", "#2dd4bf", "#f472b6"),
    ("#071a2e", "#38bdf8", "#818cf8", "#e0f2fe"),
    ("#1a0b2e", "#e879f9", "#fb7185", "#fde68a"),
    ("#052e22", "#34d399", "#a3e635", "#fef9c3"),
    ("#2b1207", "#fb923c", "#f43f5e", "#fde68a"),
    ("#0f172a", "#facc15", "#38bdf8", "#f8fafc"),
    ("#fdf6ec", "#f59e0b", "#ef4444", "#7c3aed"),
    ("#eef4ff", "#3b82f6", "#06b6d4", "#8b5cf6"),
    ("#111827", "#f9fafb", "#9ca3af", "#f59e0b"),
]

def svg_wrap(body, defs=""):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080" '
            f'width="1920" height="1080"><defs>{defs}</defs>{body}</svg>\n')

def gradient(p, angle=45):
    return (f'<linearGradient id="g" x1="0" y1="0" x2="1" y2="1">'
            f'<stop offset="0" stop-color="{p[0]}"/><stop offset="0.55" stop-color="{p[1]}"/>'
            f'<stop offset="1" stop-color="{p[2]}"/></linearGradient>')

def w_gradient_mesh(p, r):
    blobs = "".join(
        f'<circle cx="{r.randint(-200,2120)}" cy="{r.randint(-200,1280)}" r="{r.randint(260,620)}" '
        f'fill="{p[1+i%3]}" opacity="0.45"/>'
        for i in range(9))
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>'
                    f'<g filter="url(#blur)">{blobs}</g>',
                    '<filter id="blur"><feGaussianBlur stdDeviation="120"/></filter>')

def w_aurora(p, r):
    bands = ""
    for i in range(5):
        y = 180 + i * 130
        pts = " ".join(f"{x},{y + int(90*math.sin(x/420 + i))}" for x in range(0, 1921, 160))
        bands += (f'<polyline points="{pts}" fill="none" stroke="{p[1+i%3]}" '
                  f'stroke-width="{70-i*9}" opacity="{0.55-i*0.08:.2f}" stroke-linecap="round"/>')
    stars = "".join(f'<circle cx="{r.randint(0,1920)}" cy="{r.randint(0,700)}" r="{r.choice([1,2,2,3])}" fill="#fff" opacity="{r.uniform(0.3,0.95):.2f}"/>'
                    for _ in range(160))
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{stars}'
                    f'<g filter="url(#blur)">{bands}</g>'
                    f'<path d="M0 1080 L0 900 Q480 800 960 890 T1920 860 L1920 1080 Z" fill="#000" opacity="0.35"/>',
                    '<filter id="blur"><feGaussianBlur stdDeviation="36"/></filter>')

def w_mountains(p, r):
    layers = ""
    for i in range(5):
        base = 520 + i * 120
        pts = [f"0,{base + r.randint(-40,60)}"]
        x = 0
        while x < 1920:
            x += r.randint(180, 380)
            pts.append(f"{min(x,1920)},{base - r.randint(60,260)}")
            x += r.randint(120, 260)
            pts.append(f"{min(x,1920)},{base + r.randint(-30,70)}")
        layers += (f'<polygon points="{" ".join(pts)} 1920,1080 0,1080" '
                   f'fill="{p[1+i%3]}" opacity="{0.28+i*0.16:.2f}"/>')
    return svg_wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                    f'<circle cx="{r.randint(1250,1650)}" cy="{r.randint(160,300)}" r="90" fill="{p[3]}" opacity="0.9"/>'
                    f'{layers}', gradient(p))

def w_starfield(p, r):
    stars = ""
    for _ in range(700):
        x, y = r.randint(0, 1920), r.randint(0, 1080)
        stars += (f'<circle cx="{x}" cy="{y}" r="{r.choice([1,1,2,2,3])}" '
                  f'fill="{r.choice(["#ffffff", p[2], p[3]])}" opacity="{r.uniform(0.25,1):.2f}"/>')
    nebula = "".join(f'<ellipse cx="{r.randint(200,1720)}" cy="{r.randint(150,930)}" '
                     f'rx="{r.randint(280,560)}" ry="{r.randint(120,260)}" fill="{p[1+i%3]}" opacity="0.20"/>'
                     for i in range(4))
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>'
                    f'<g filter="url(#blur)">{nebula}</g>{stars}',
                    '<filter id="blur"><feGaussianBlur stdDeviation="80"/></filter>')

def w_fluid(p, r):
    paths = ""
    for i in range(6):
        y = 140 + i * 160
        d = f"M-80 {y} C 420 {y + r.randint(-260,260)}, 900 {y + r.randint(-260,260)}, 2000 {y + r.randint(-160,160)} L2000 1160 L-80 1160 Z"
        paths += f'<path d="{d}" fill="{p[1+i%3]}" opacity="{0.16+i*0.11:.2f}"/>'
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{paths}')

def w_pixel(p, r):
    cell = 60
    rects = ""
    for gy in range(1080 // cell):
        for gx in range(1920 // cell):
            t = (gx + gy) / (1920 // cell + 1080 // cell)
            color = p[1] if r.random() < t else p[2]
            if r.random() < 0.06:
                color = p[3]
            rects += (f'<rect x="{gx*cell}" y="{gy*cell}" width="{cell}" height="{cell}" '
                      f'fill="{color}" opacity="{0.25 + 0.65*t:.2f}"/>')
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{rects}')

def w_contour(p, r):
    cx, cy = r.randint(500, 1420), r.randint(320, 760)
    rings = ""
    for i in range(26, 0, -1):
        radius = i * 46
        pts = []
        for a in range(0, 360, 10):
            wobble = 1 + 0.16 * math.sin(math.radians(a * 3 + i * 24))
            pts.append(f"{cx + radius*wobble*math.cos(math.radians(a)):.0f},"
                       f"{cy + radius*0.72*wobble*math.sin(math.radians(a)):.0f}")
        rings += (f'<polygon points="{" ".join(pts)}" fill="none" '
                  f'stroke="{p[1+i%3]}" stroke-width="2.5" opacity="{0.25+0.6*(1-i/27):.2f}"/>')
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{rings}')

def w_neon(p, r):
    lines = ""
    for i in range(14):
        y = 620 + i * i * 2.4
        lines += f'<line x1="0" y1="{y:.0f}" x2="1920" y2="{y:.0f}" stroke="{p[2]}" stroke-width="2" opacity="0.55"/>'
    for i in range(-12, 13):
        lines += f'<line x1="{960+i*70}" y1="620" x2="{960+i*330}" y2="1080" stroke="{p[1]}" stroke-width="2" opacity="0.55"/>'
    return svg_wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>'
                    f'<circle cx="960" cy="560" r="250" fill="url(#g)"/>'
                    f'<rect x="0" y="620" width="1920" height="460" fill="{p[0]}" opacity="0.72"/>{lines}',
                    gradient(p))

def w_geometry(p, r):
    shapes = ""
    for i in range(46):
        x, y, s = r.randint(-80, 1920), r.randint(-80, 1080), r.randint(40, 260)
        color, op = p[1 + i % 3], f"{r.uniform(0.14, 0.6):.2f}"
        kind = i % 3
        if kind == 0:
            shapes += f'<circle cx="{x}" cy="{y}" r="{s//2}" fill="none" stroke="{color}" stroke-width="3" opacity="{op}"/>'
        elif kind == 1:
            shapes += f'<rect x="{x}" y="{y}" width="{s}" height="{s}" fill="{color}" opacity="{op}" transform="rotate({r.randint(0,45)} {x} {y})"/>'
        else:
            shapes += f'<polygon points="{x},{y} {x+s},{y} {x+s//2},{y-s}" fill="{color}" opacity="{op}"/>'
    return svg_wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>{shapes}', gradient(p))

WALLPAPER_STYLES = [
    ("gradient-mesh", w_gradient_mesh), ("aurora", w_aurora), ("mountains", w_mountains),
    ("starfield", w_starfield), ("fluid", w_fluid), ("pixel", w_pixel),
    ("contour", w_contour), ("neon", w_neon), ("geometry", w_geometry),
]

# 48 line icons: name -> inner SVG (24x24, stroke=currentColor, width 1.8)
ICONS = {
 "browser": '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.7 3.8 9S14.5 18.4 12 21c-2.5-2.6-3.8-5.7-3.8-9S9.5 5.6 12 3z"/>',
 "mail": '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
 "chat": '<path d="M21 12a8 8 0 0 1-8 8H4l2-3a8 8 0 1 1 15-5z"/><path d="M8.5 11h7M8.5 14h4"/>',
 "music": '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>',
 "video": '<rect x="3" y="6" width="13" height="12" rx="2"/><path d="M16 10l5-3v10l-5-3"/>',
 "photo": '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="M21 16l-5-5-9 9"/>',
 "camera": '<path d="M4 8h3l2-3h6l2 3h3v11H4z"/><circle cx="12" cy="13" r="3.5"/>',
 "calendar": '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>',
 "clock": '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
 "weather": '<circle cx="8" cy="8" r="3"/><path d="M8 2v2M2 8h2M4 4l1.5 1.5M12 4l-1.5 1.5"/><path d="M10 20h8a4 4 0 0 0 0-8 6 6 0 0 0-11 2"/>',
 "notes": '<path d="M6 3h9l4 4v14H6z"/><path d="M15 3v4h4M9 12h6M9 16h6"/>',
 "todo": '<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M8 12l3 3 5-6"/>',
 "folder": '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
 "file": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/>',
 "file-text": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 16h6"/>',
 "file-image": '<path d="M6 3h8l4 4v14H6z"/><circle cx="10" cy="12" r="1.6"/><path d="M6 18l4-4 3 3 2-2 3 3"/>',
 "file-audio": '<path d="M6 3h8l4 4v14H6z"/><path d="M10 16v-5l4-1v5"/><circle cx="9" cy="16" r="1.4"/><circle cx="13" cy="15" r="1.4"/>',
 "file-video": '<path d="M6 3h8l4 4v14H6z"/><path d="M10.5 10l5 3-5 3z"/>',
 "file-archive": '<path d="M6 3h8l4 4v14H6z"/><path d="M12 3v4M10 9h4M10 12h4v3h-4z"/>',
 "file-code": '<path d="M6 3h8l4 4v14H6z"/><path d="M10 11l-2 2 2 2M14 11l2 2-2 2"/>',
 "terminal": '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M12 15h5"/>',
 "settings": '<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.5 4.5l2 2M17.5 17.5l2 2M19.5 4.5l-2 2M6.5 17.5l-2 2"/>',
 "search": '<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.5-4.5"/>',
 "home": '<path d="M4 11l8-7 8 7v9H14v-6h-4v6H4z"/>',
 "trash": '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',
 "download": '<path d="M12 4v11M7 11l5 5 5-5M4 20h16"/>',
 "upload": '<path d="M12 15V4M7 8l5-5 5 5M4 20h16"/>',
 "share": '<circle cx="6" cy="12" r="3"/><circle cx="18" cy="6" r="3"/><circle cx="18" cy="18" r="3"/><path d="M8.5 10.5l7-3M8.5 13.5l7 3"/>',
 "heart": '<path d="M12 20s-7-4.5-9-9a5 5 0 0 1 9-3 5 5 0 0 1 9 3c-2 4.5-9 9-9 9z"/>',
 "star": '<path d="M12 3l2.7 5.6 6.1.8-4.4 4.3 1 6.1-5.4-2.9-5.4 2.9 1-6.1L3.2 9.4l6.1-.8z"/>',
 "bell": '<path d="M6 16v-5a6 6 0 1 1 12 0v5l2 3H4z"/><path d="M10 21a2 2 0 0 0 4 0"/>',
 "wifi": '<path d="M3 10a13 13 0 0 1 18 0M6.5 13.5a8 8 0 0 1 11 0M10 17a3.5 3.5 0 0 1 4 0"/><circle cx="12" cy="20" r="1" fill="currentColor"/>',
 "battery": '<rect x="3" y="8" width="15" height="8" rx="2"/><path d="M21 11v2M6 11v2M9.5 11v2M13 11v2"/>',
 "volume": '<path d="M4 10v4h4l5 4V6l-5 4z"/><path d="M16.5 9a4.5 4.5 0 0 1 0 6M19 6.5a8 8 0 0 1 0 11"/>',
 "brightness": '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.5 4.5l1.5 1.5M18 18l1.5 1.5M19.5 4.5L18 6M6 18l-1.5 1.5"/>',
 "lock": '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/><circle cx="12" cy="15.5" r="1.4"/>',
 "user": '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
 "users": '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c1.2-3.4 3.8-5 6.5-5s5.3 1.6 6.5 5"/><path d="M16 5a3.5 3.5 0 0 1 0 6.6M18.5 15.4c1.4.8 2.4 2.3 3 4.6"/>',
 "game": '<path d="M7 8h10a5 5 0 0 1 5 5c0 2.8-2.2 5-5 5-1.6 0-3-.8-3.8-2H10.8C10 17.2 8.6 18 7 18c-2.8 0-5-2.2-5-5a5 5 0 0 1 5-5z"/><path d="M8 11v4M6 13h4"/><circle cx="16" cy="11.5" r="1" fill="currentColor"/><circle cx="18.5" cy="14" r="1" fill="currentColor"/>',
 "map": '<path d="M9 4L3 6v14l6-2 6 2 6-2V4l-6 2-6-2z"/><path d="M9 4v14M15 6v14"/>',
 "compass": '<circle cx="12" cy="12" r="9"/><path d="M15.5 8.5l-2 5-5 2 2-5z"/>',
 "calculator": '<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M8.5 7h7"/><circle cx="8.5" cy="12" r="0.6" fill="currentColor"/><circle cx="12" cy="12" r="0.6" fill="currentColor"/><circle cx="15.5" cy="12" r="0.6" fill="currentColor"/><circle cx="8.5" cy="16" r="0.6" fill="currentColor"/><circle cx="12" cy="16" r="0.6" fill="currentColor"/><circle cx="15.5" cy="16" r="0.6" fill="currentColor"/>',
 "palette": '<path d="M12 3a9 9 0 1 0 0 18c1.4 0 2-1 2-2s-.6-1.6.4-2.6c.7-.7 1.8-.4 2.6-.4A4.6 4.6 0 0 0 21 11.4C20.7 6.7 16.8 3 12 3z"/><circle cx="7.5" cy="10" r="1.2"/><circle cx="12" cy="7" r="1.2"/><circle cx="16.5" cy="10" r="1.2"/>',
 "shield": '<path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z"/><path d="M9 12l2 2 4-4"/>',
 "cloud": '<path d="M7 19h10a4.5 4.5 0 0 0 .9-8.9A6 6 0 0 0 6.2 12 3.8 3.8 0 0 0 7 19z"/>',
 "cpu": '<rect x="7" y="7" width="10" height="10" rx="2"/><rect x="10.5" y="10.5" width="3" height="3"/><path d="M9 7V4M15 7V4M9 20v-3M15 20v-3M7 9H4M7 15H4M20 9h-3M20 15h-3"/>',
 "database": '<ellipse cx="12" cy="5.5" rx="7" ry="2.8"/><path d="M5 5.5v13c0 1.5 3.1 2.8 7 2.8s7-1.3 7-2.8v-13"/><path d="M5 12c0 1.5 3.1 2.8 7 2.8s7-1.3 7-2.8"/>',
 "grid": '<rect x="4" y="4" width="7" height="7" rx="2"/><rect x="13" y="4" width="7" height="7" rx="2"/><rect x="4" y="13" width="7" height="7" rx="2"/><rect x="13" y="13" width="7" height="7" rx="2"/>',
}

THEMES = [
 ("midnight-aurora", "Midnight Aurora", True, "#7c5cff", "#2dd4bf", "#0b1020", "#151b31", "#f4f6ff"),
 ("deep-ocean", "Deep Ocean", True, "#38bdf8", "#818cf8", "#071a2e", "#0e2a47", "#e0f2fe"),
 ("sakura-night", "Sakura Night", True, "#f472b6", "#e879f9", "#1a0b2e", "#2b1547", "#fdf4ff"),
 ("forest-glass", "Forest Glass", True, "#34d399", "#a3e635", "#052e22", "#0b4231", "#ecfdf5"),
 ("ember", "Ember", True, "#fb923c", "#f43f5e", "#2b1207", "#431d0c", "#fff7ed"),
 ("graphite-gold", "Graphite Gold", True, "#facc15", "#f59e0b", "#111827", "#1f2937", "#f9fafb"),
 ("neon-tokyo", "Neon Tokyo", True, "#22d3ee", "#f472b6", "#0a0a1f", "#171733", "#ecfeff"),
 ("violet-dusk", "Violet Dusk", True, "#a78bfa", "#fb7185", "#170f2e", "#251847", "#f5f3ff"),
 ("paper-light", "Paper Light", False, "#d97706", "#dc2626", "#fdf6ec", "#ffffff", "#292524"),
 ("sky-light", "Sky Light", False, "#2563eb", "#06b6d4", "#eef4ff", "#ffffff", "#1e293b"),
 ("mint-light", "Mint Light", False, "#059669", "#65a30d", "#ecfdf5", "#ffffff", "#134e4a"),
 ("rose-light", "Rose Light", False, "#e11d48", "#9333ea", "#fff1f2", "#ffffff", "#3b0764"),
]

SKINS = [
 ("glass-dark", "Glass Dark", "rgba(21,27,49,0.55)", "#f4f6ff", "24px", "18px"),
 ("glass-light", "Glass Light", "rgba(255,255,255,0.55)", "#1e293b", "24px", "18px"),
 ("aurora", "Aurora", "linear-gradient(135deg,rgba(124,92,255,.55),rgba(45,212,191,.45))", "#ffffff", "28px", "22px"),
 ("neon", "Neon", "rgba(10,10,31,0.82)", "#ecfeff", "16px", "14px"),
 ("paper", "Paper", "#fffaf0", "#292524", "0px", "10px"),
 ("graphite", "Graphite", "rgba(31,41,55,0.88)", "#f9fafb", "18px", "16px"),
 ("candy", "Candy", "linear-gradient(135deg,rgba(244,114,182,.5),rgba(251,191,36,.5))", "#3b0764", "22px", "24px"),
 ("minimal", "Minimal", "rgba(255,255,255,0.08)", "#f4f6ff", "12px", "12px"),
]

def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")

def main():
    entries = []
    def add(entry_id, kind, rel, style, palette):
        data = (RES / rel).read_bytes()
        entries.append({"id": entry_id, "kind": kind, "path": rel, "style": style,
                        "palette": palette, "sha256": hashlib.sha256(data).hexdigest(),
                        "bytes": len(data)})

    for si, (style, fn) in enumerate(WALLPAPER_STYLES):
        for variant in range(4):
            palette = PALETTES[(si * 4 + variant) % len(PALETTES)]
            name = f"{style}-{variant+1:02d}"
            write(RES / "wallpapers" / f"{name}.svg", fn(palette, random.Random(rng.random())))
            add(name, "wallpaper", f"wallpapers/{name}.svg", style, ",".join(palette))

    for name, inner in ICONS.items():
        svg = (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" '
               f'fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" '
               f'stroke-linejoin="round">{inner}</svg>\n')
        write(RES / "icons" / f"{name}.svg", svg)
        add(f"icon-{name}", "icon", f"icons/{name}.svg", "line", "currentColor")

    for tid, name, dark, accent, accent2, bg, surface, text in THEMES:
        theme = {"id": tid, "name": name, "dark": dark, "tokens": {
            "accent": accent, "accent-2": accent2, "background": bg, "surface": surface,
            "surface-glass": "rgba(21,27,49,0.55)" if dark else "rgba(255,255,255,0.6)",
            "text": text, "text-muted": "#9aa4c7" if dark else "#64748b",
            "border": "#2a3357" if dark else "#e2e8f0",
            "success": "#34d399", "warning": "#fbbf24", "danger": "#f87171",
            "radius": "18px", "blur": "24px",
            "shadow": "0 18px 50px rgba(0,0,0,0.45)" if dark else "0 18px 50px rgba(15,23,42,0.16)"}}
        write(RES / "themes" / f"{tid}.json", json.dumps(theme, indent=2, ensure_ascii=False) + "\n")
        add(f"theme-{tid}", "theme", f"themes/{tid}.json", "dark" if dark else "light",
            f"{accent},{accent2},{bg}")

    for sid, name, bg, text, blur, radius in SKINS:
        skin = {"id": sid, "name": name, "variables": {
            "--widget-bg": bg, "--widget-text": text, "--widget-blur": blur,
            "--widget-radius": radius, "--widget-border": "rgba(255,255,255,0.18)",
            "--widget-shadow": "0 16px 44px rgba(0,0,0,0.35)"}}
        write(RES / "widget-skins" / f"{sid}.json", json.dumps(skin, indent=2, ensure_ascii=False) + "\n")
        add(f"skin-{sid}", "widget-skin", f"widget-skins/{sid}.json", "glass", bg)


    # ---- Batch 3 expansion (appended after batch-1/2 assets so their
    # hashes stay stable; new assets use their own fixed-seed streams). ----
    rng3 = random.Random(20261217)
    for si, (style, fn) in enumerate(v3.WALLPAPER_STYLES_V3):
        for variant in range(4):
            palette = PALETTES[(si * 4 + variant + 3) % len(PALETTES)]
            name = f"{style}-{variant+1:02d}"
            write(RES / "wallpapers" / f"{name}.svg",
                  fn(palette, random.Random(rng3.random())))
            add(name, "wallpaper", f"wallpapers/{name}.svg", style, ",".join(palette))

    for name, inner in v3.ICONS_V3.items():
        svg = (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" '
               f'fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" '
               f'stroke-linejoin="round">{inner}</svg>\n')
        write(RES / "icons" / f"{name}.svg", svg)
        add(f"icon-{name}", "icon", f"icons/{name}.svg", "line", "currentColor")

    for tid, name, dark, accent, accent2, bg, surface, text in v3.THEMES_V3:
        theme = {"id": tid, "name": name, "dark": dark, "tokens": {
            "accent": accent, "accent-2": accent2, "background": bg, "surface": surface,
            "surface-glass": "rgba(21,27,49,0.55)" if dark else "rgba(255,255,255,0.6)",
            "text": text, "text-muted": "#9aa4c7" if dark else "#64748b",
            "border": "#2a3357" if dark else "#e2e8f0",
            "success": "#34d399", "warning": "#fbbf24", "danger": "#f87171",
            "radius": "18px", "blur": "24px",
            "shadow": "0 18px 50px rgba(0,0,0,0.45)" if dark else "0 18px 50px rgba(15,23,42,0.16)"}}
        write(RES / "themes" / f"{tid}.json", json.dumps(theme, indent=2, ensure_ascii=False) + "\n")
        add(f"theme-{tid}", "theme", f"themes/{tid}.json", "dark" if dark else "light",
            f"{accent},{accent2},{bg}")

    for sid, name, bg, text, blur, radius in v3.SKINS_V3:
        skin = {"id": sid, "name": name, "variables": {
            "--widget-bg": bg, "--widget-text": text, "--widget-blur": blur,
            "--widget-radius": radius, "--widget-border": "rgba(255,255,255,0.18)",
            "--widget-shadow": "0 16px 44px rgba(0,0,0,0.35)"}}
        write(RES / "widget-skins" / f"{sid}.json", json.dumps(skin, indent=2, ensure_ascii=False) + "\n")
        add(f"skin-{sid}", "widget-skin", f"widget-skins/{sid}.json", "glass", bg)

    for cid, name, fill, stroke, accent in v3.CURSOR_SETS:
        files = []
        for shape, body in v3.CURSOR_SHAPES.items():
            svg = ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" '
                   'width="32" height="32">'
                   + body.format(fill=fill, stroke=stroke, accent=accent) + "</svg>\n")
            write(RES / "cursors" / cid / f"{shape}.svg", svg)
            files.append({"role": shape, "path": f"cursors/{cid}/{shape}.svg",
                          "hotspot": [4, 3] if shape == "arrow" else [12, 12]})
        manifest = {"id": cid, "name": name, "kind": "cursor-set",
                    "colors": {"fill": fill, "stroke": stroke, "accent": accent},
                    "cursors": files}
        write(RES / "cursors" / cid / "manifest.json",
              json.dumps(manifest, indent=2, ensure_ascii=False) + "\n")
        add(f"cursor-{cid}", "cursor", f"cursors/{cid}/manifest.json", "cursor-set",
            f"{fill},{stroke},{accent}")

    for sid, name, style, notes in v3.SOUNDS:
        recipe = {"id": sid, "name": name, "kind": "sound", "style": style,
                  "render": "webaudio-oscillator",
                  "notes": [{"waveform": w, "frequencyHz": f, "startSec": t,
                             "durationSec": d, "gain": g} for w, f, t, d, g in notes]}
        write(RES / "sounds" / f"{sid}.json",
              json.dumps(recipe, indent=2, ensure_ascii=False) + "\n")
        add(f"sound-{sid}", "sound", f"sounds/{sid}.json", style, "webaudio")

    scene_manifests = []
    for scene in dynamic_scenes.SCENES:
        manifest = dynamic_scenes.scene_manifest(scene)
        scene_manifests.append(manifest)
        write(RES / "dynamic-wallpapers" / manifest["file"],
              dynamic_scenes.scene_html(scene))
        add(f"dynamic-{manifest['id']}", "dynamic-wallpaper",
            f"dynamic-wallpapers/{manifest['file']}", manifest["style"],
            ",".join(manifest["palette"]))
    write(RES / "dynamic-wallpapers" / "manifest.json",
          json.dumps({"version": 1, "scenes": scene_manifests},
                     indent=2, ensure_ascii=False) + "\n")

    entries.sort(key=lambda e: (e["kind"], e["id"]))
    catalog = {"version": 1, "generatedBy": "tools/generate_resources.py", "entries": entries}
    write(RES / "catalog.json", json.dumps(catalog, indent=2, ensure_ascii=False) + "\n")

    # Validate: files exist, hashes match, ids unique.
    ids = set()
    for e in entries:
        assert e["id"] not in ids, e["id"]
        ids.add(e["id"])
        data = (RES / e["path"]).read_bytes()
        assert hashlib.sha256(data).hexdigest() == e["sha256"], e["path"]
        assert len(data) == e["bytes"], e["path"]
        if e["path"].endswith(".json"):
            json.loads(data.decode("utf-8"))
    counts = {}
    for e in entries:
        counts[e["kind"]] = counts.get(e["kind"], 0) + 1
    print("catalog ok:", counts, "total", len(entries))

if __name__ == "__main__":
    main()
