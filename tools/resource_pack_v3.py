#!/usr/bin/env python3
"""DeskBrain batch-3 resource expansion (self-generated, deterministic).

10 new wallpaper styles, 48 more line icons, 12 themes, 8 widget skins,
4 cursor sets (SVG) and 8 WebAudio synth sound recipes (JSON, no binaries).
Imported by generate_resources.py; old assets keep their hashes because the
generator emits batch-1/2 assets first, in the original order.
"""
import math


def _wrap(body, defs=""):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080" '
            f'width="1920" height="1080"><defs>{defs}</defs>{body}</svg>\n')


def _grad(p):
    return (f'<linearGradient id="g" x1="0" y1="0" x2="1" y2="1">'
            f'<stop offset="0" stop-color="{p[0]}"/><stop offset="0.55" stop-color="{p[1]}"/>'
            f'<stop offset="1" stop-color="{p[2]}"/></linearGradient>')


def w_watercolor(p, r):
    blobs = ""
    for i in range(26):
        x, y, rad = r.randint(0, 1920), r.randint(0, 1080), r.randint(90, 380)
        pts = []
        for a in range(0, 360, 24):
            wob = 1 + r.uniform(-0.28, 0.28)
            pts.append(f"{x + rad * wob * math.cos(math.radians(a)):.0f},"
                       f"{y + rad * 0.72 * wob * math.sin(math.radians(a)):.0f}")
        blobs += (f'<polygon points="{" ".join(pts)}" fill="{p[1 + i % 3]}" '
                  f'opacity="{r.uniform(0.10, 0.30):.2f}"/>')
    drops = "".join(
        f'<circle cx="{r.randint(0, 1920)}" cy="{r.randint(0, 1080)}" r="{r.randint(2, 9)}" '
        f'fill="{p[1 + i % 3]}" opacity="0.5"/>' for i in range(90))
    return _wrap(f'<rect width="1920" height="1080" fill="#f7f1e5"/>'
                 f'<g filter="url(#soft)">{blobs}</g>{drops}',
                 '<filter id="soft"><feGaussianBlur stdDeviation="14"/></filter>')


def w_retro_poster(p, r):
    sun_y = r.randint(360, 520)
    rays = ""
    for i in range(18):
        a = math.radians(i * 10 - 90)
        rays += (f'<line x1="{960 + 300 * math.cos(a):.0f}" y1="{sun_y + 300 * math.sin(a):.0f}" '
                 f'x2="{960 + 760 * math.cos(a):.0f}" y2="{sun_y + 760 * math.sin(a):.0f}" '
                 f'stroke="{p[3]}" stroke-width="10" opacity="0.35"/>')
    bands = "".join(
        f'<rect x="0" y="{760 + i * 64}" width="1920" height="{34 - i * 4}" '
        f'fill="{p[1 + i % 3]}" opacity="{0.95 - i * 0.13:.2f}"/>' for i in range(5))
    return _wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{rays}'
                 f'<circle cx="960" cy="{sun_y}" r="270" fill="{p[1]}"/>'
                 f'<circle cx="960" cy="{sun_y}" r="270" fill="none" stroke="{p[3]}" stroke-width="8"/>'
                 f'<path d="M0 780 L420 560 L760 740 L1120 520 L1500 730 L1920 580 L1920 1080 L0 1080 Z" '
                 f'fill="{p[2]}" opacity="0.9"/>{bands}'
                 f'<rect x="70" y="70" width="1780" height="940" fill="none" stroke="{p[3]}" '
                 f'stroke-width="6" opacity="0.8"/>')


def w_cyber_city(p, r):
    buildings, windows = "", ""
    x = -40
    while x < 1920:
        w, h = r.randint(90, 210), r.randint(300, 760)
        buildings += f'<rect x="{x}" y="{1080 - h}" width="{w}" height="{h}" fill="#05070f"/>'
        buildings += (f'<rect x="{x}" y="{1080 - h}" width="{w}" height="4" '
                      f'fill="{p[1 + (x // 97) % 3]}" opacity="0.9"/>')
        for wy in range(1080 - h + 26, 1040, 34):
            for wx in range(x + 14, x + w - 14, 26):
                if r.random() < 0.42:
                    windows += (f'<rect x="{wx}" y="{wy}" width="11" height="15" '
                                f'fill="{r.choice([p[2], p[3], "#fde68a"])}" '
                                f'opacity="{r.uniform(0.5, 1):.2f}"/>')
        x += w + r.randint(6, 30)
    signs = "".join(
        f'<rect x="{r.randint(60, 1780)}" y="{r.randint(420, 760)}" width="{r.randint(50, 130)}" '
        f'height="16" rx="8" fill="{p[1 + i % 3]}" opacity="0.95"/>' for i in range(9))
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                 f'<circle cx="{r.randint(1350, 1700)}" cy="190" r="96" fill="{p[3]}" opacity="0.9"/>'
                 f'{buildings}{windows}{signs}'
                 f'<rect x="0" y="1046" width="1920" height="34" fill="{p[1]}" opacity="0.55"/>',
                 _grad(p))


def w_forest_mist(p, r):
    layers = ""
    for i in range(6):
        base = 430 + i * 105
        trees = ""
        x = -30
        while x < 1960:
            h = r.randint(120, 260) - i * 8
            w = h * 0.42
            trees += (f'<polygon points="{x},{base} {x + w / 2:.0f},{base - h} {x + w:.0f},{base}" '
                      f'fill="{p[1 + i % 3]}" opacity="{0.30 + i * 0.13:.2f}"/>')
            x += int(w * r.uniform(0.55, 0.95))
        mist = (f'<rect x="0" y="{base - 46}" width="1920" height="70" fill="#ffffff" '
                f'opacity="{0.20 - i * 0.02:.2f}"/>')
        layers += trees + mist
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                 f'<circle cx="{r.randint(300, 620)}" cy="200" r="84" fill="{p[3]}" opacity="0.85"/>'
                 f'{layers}', _grad(p))


def w_deep_sea(p, r):
    rays = "".join(
        f'<polygon points="{x},0 {x + 130},0 {x + 420},1080 {x + 60},1080" '
        f'fill="{p[2]}" opacity="{r.uniform(0.05, 0.13):.2f}"/>'
        for x in range(-200, 1920, 330))
    bubbles = "".join(
        f'<circle cx="{r.randint(0, 1920)}" cy="{r.randint(0, 1080)}" r="{r.randint(3, 20)}" '
        f'fill="none" stroke="{p[3]}" stroke-width="2" opacity="{r.uniform(0.25, 0.8):.2f}"/>'
        for _ in range(110))
    fish = ""
    for i in range(16):
        x, y, s = r.randint(60, 1820), r.randint(180, 900), r.randint(22, 54)
        fish += (f'<path d="M{x} {y} Q{x + s} {y - s * 0.55} {x + s * 2} {y} '
                 f'Q{x + s} {y + s * 0.55} {x} {y} L{x - s * 0.55} {y - s * 0.45} '
                 f'L{x - s * 0.55} {y + s * 0.45} Z" fill="{p[1 + i % 3]}" '
                 f'opacity="{r.uniform(0.45, 0.9):.2f}"/>')
    kelp = ""
    for i in range(14):
        x = r.randint(0, 1920)
        kelp += (f'<path d="M{x} 1080 C {x - 60} 900, {x + 70} 760, {x - 20} {r.randint(520, 760)}" '
                 f'fill="none" stroke="{p[2]}" stroke-width="13" stroke-linecap="round" opacity="0.5"/>')
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>{rays}{kelp}{fish}{bubbles}',
                 _grad(p))


def w_desert(p, r):
    dunes = ""
    for i in range(6):
        y = 480 + i * 105
        dunes += (f'<path d="M0 {y} C 480 {y - r.randint(90, 210)}, 900 {y + r.randint(40, 150)}, '
                  f'1400 {y - r.randint(60, 170)} C 1650 {y - 40}, 1800 {y + 30}, 1920 {y - 30} '
                  f'L1920 1080 L0 1080 Z" fill="{p[1 + i % 3]}" opacity="{0.35 + i * 0.12:.2f}"/>')
    cacti = ""
    for i in range(7):
        x, y, h = r.randint(80, 1840), r.randint(760, 1010), r.randint(70, 150)
        cacti += (f'<path d="M{x} {y} v{-h} M{x} {y - h * 0.62:.0f} h{-h * 0.34:.0f} v{-h * 0.3:.0f} '
                  f'M{x} {y - h * 0.45:.0f} h{h * 0.34:.0f} v{-h * 0.36:.0f}" fill="none" '
                  f'stroke="#14532d" stroke-width="15" stroke-linecap="round" opacity="0.85"/>')
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                 f'<circle cx="{r.randint(1280, 1640)}" cy="230" r="118" fill="{p[3]}"/>'
                 f'{dunes}{cacti}', _grad(p))


def w_snow_peak(p, r):
    peaks, caps = "", ""
    for i in range(4):
        base = 620 + i * 120
        pts, x = [f"0,{base}"], 0
        while x < 1920:
            peak_x = min(x + r.randint(220, 420), 1920)
            peak_y = base - r.randint(280, 520)
            pts.append(f"{peak_x},{peak_y}")
            caps += (f'<polygon points="{peak_x - 62},{peak_y + 92} {peak_x},{peak_y} '
                     f'{peak_x + 62},{peak_y + 92} {peak_x + 22},{peak_y + 74} '
                     f'{peak_x},{peak_y + 96} {peak_x - 24},{peak_y + 72}" '
                     f'fill="#ffffff" opacity="{0.55 + i * 0.11:.2f}"/>')
            x = peak_x + r.randint(160, 320)
            pts.append(f"{min(x, 1920)},{base + r.randint(-30, 50)}")
        peaks += (f'<polygon points="{" ".join(pts)} 1920,1080 0,1080" '
                  f'fill="{p[1 + i % 3]}" opacity="{0.42 + i * 0.17:.2f}"/>')
    snow = "".join(
        f'<circle cx="{r.randint(0, 1920)}" cy="{r.randint(0, 1080)}" r="{r.choice([2, 3, 4])}" '
        f'fill="#fff" opacity="{r.uniform(0.35, 0.95):.2f}"/>' for _ in range(240))
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                 f'<circle cx="{r.randint(260, 560)}" cy="190" r="80" fill="{p[3]}" opacity="0.9"/>'
                 f'{peaks}{caps}{snow}', _grad(p))


def w_sakura(p, r):
    branches = ""
    for i in range(5):
        y = 90 + i * 120
        branches += (f'<path d="M-40 {y} C 420 {y + r.randint(-70, 90)}, 900 {y + r.randint(-60, 80)}, '
                     f'1500 {y - r.randint(0, 90)} C 1700 {y - 60}, 1850 {y - 30}, 1960 {y - 90}" '
                     f'fill="none" stroke="#3f2430" stroke-width="{15 - i * 2}" '
                     f'stroke-linecap="round" opacity="0.9"/>')
    blossoms = ""
    for i in range(210):
        x, y, s = r.randint(0, 1920), r.randint(0, 760), r.uniform(9, 30)
        petals = "".join(
            f'<ellipse cx="{x + s * 0.55 * math.cos(math.radians(a)):.0f}" '
            f'cy="{y + s * 0.55 * math.sin(math.radians(a)):.0f}" rx="{s * 0.52:.0f}" '
            f'ry="{s * 0.34:.0f}" fill="{r.choice([p[1], p[2], "#fff1f2"])}" '
            f'opacity="{r.uniform(0.55, 0.95):.2f}" transform="rotate({a} {x} {y})"/>'
            for a in range(0, 360, 72))
        blossoms += petals + f'<circle cx="{x}" cy="{y}" r="{max(2, s * 0.14):.0f}" fill="{p[3]}"/>'
    falling = "".join(
        f'<ellipse cx="{r.randint(0, 1920)}" cy="{r.randint(300, 1080)}" rx="{r.randint(8, 17)}" '
        f'ry="{r.randint(5, 10)}" fill="{p[1]}" opacity="0.75" '
        f'transform="rotate({r.randint(0, 180)} {r.randint(0, 1920)} {r.randint(300, 1080)})"/>'
        for _ in range(70))
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>{branches}{blossoms}{falling}',
                 _grad(p))


def w_space_station(p, r):
    stars = "".join(
        f'<circle cx="{r.randint(0, 1920)}" cy="{r.randint(0, 1080)}" r="{r.choice([1, 2, 2, 3])}" '
        f'fill="#fff" opacity="{r.uniform(0.3, 1):.2f}"/>' for _ in range(420))
    cx, cy = r.randint(760, 1160), r.randint(420, 600)
    panels = ""
    for side in (-1, 1):
        for i in range(3):
            x = cx + side * (190 + i * 190)
            panels += (f'<rect x="{min(x, x + side * 168)}" y="{cy - 74}" width="168" height="148" '
                       f'fill="{p[1]}" opacity="{0.85 - i * 0.14:.2f}" stroke="{p[3]}" stroke-width="3"/>'
                       + "".join(f'<line x1="{min(x, x + side * 168) + j * 42}" y1="{cy - 74}" '
                                 f'x2="{min(x, x + side * 168) + j * 42}" y2="{cy + 74}" '
                                 f'stroke="{p[0]}" stroke-width="3" opacity="0.6"/>' for j in range(1, 4)))
    planet = (f'<circle cx="1760" cy="1120" r="560" fill="url(#g)"/>'
              f'<path d="M1180 1010 Q1760 830 2340 1010" fill="none" stroke="{p[2]}" '
              f'stroke-width="26" opacity="0.5"/>')
    station = (f'{panels}<rect x="{cx - 640}" y="{cy - 9}" width="1280" height="18" fill="{p[3]}"/>'
               f'<rect x="{cx - 150}" y="{cy - 58}" width="300" height="116" rx="52" fill="#e8edf7"/>'
               f'<rect x="{cx - 150}" y="{cy - 58}" width="300" height="116" rx="52" fill="none" '
               f'stroke="{p[2]}" stroke-width="5"/>'
               + "".join(f'<circle cx="{cx - 96 + i * 64}" cy="{cy}" r="17" fill="{p[1]}" '
                         f'stroke="{p[3]}" stroke-width="4"/>' for i in range(4))
               + f'<line x1="{cx}" y1="{cy - 58}" x2="{cx}" y2="{cy - 190}" stroke="{p[3]}" stroke-width="6"/>'
               f'<circle cx="{cx}" cy="{cy - 205}" r="15" fill="{p[2]}"/>')
    return _wrap(f'<rect width="1920" height="1080" fill="{p[0]}"/>{stars}{planet}{station}',
                 _grad(p))


def w_abstract_sculpture(p, r):
    forms = ""
    for i in range(9):
        x, y = 240 + i * 185 + r.randint(-40, 40), r.randint(330, 760)
        s = r.randint(120, 300)
        color = p[1 + i % 3]
        forms += (f'<ellipse cx="{x}" cy="1010" rx="{s * 0.62:.0f}" ry="26" fill="#000" opacity="0.28"/>')
        kind = i % 3
        if kind == 0:
            forms += (f'<path d="M{x - s / 2:.0f} {y + s / 2:.0f} A{s / 2:.0f} {s / 2:.0f} 0 0 1 '
                      f'{x + s / 2:.0f} {y + s / 2:.0f} Z" fill="{color}" opacity="0.92"/>'
                      f'<circle cx="{x}" cy="{y - s * 0.42:.0f}" r="{s * 0.17:.0f}" fill="{p[3]}"/>')
        elif kind == 1:
            forms += (f'<rect x="{x - s * 0.24:.0f}" y="{y - s / 2:.0f}" width="{s * 0.48:.0f}" '
                      f'height="{s}" rx="{s * 0.24:.0f}" fill="{color}" opacity="0.92" '
                      f'transform="rotate({r.randint(-14, 14)} {x} {y})"/>')
        else:
            forms += (f'<polygon points="{x},{y - s / 2:.0f} {x + s / 2:.0f},{y + s / 2:.0f} '
                      f'{x - s / 2:.0f},{y + s / 2:.0f}" fill="{color}" opacity="0.92"/>'
                      f'<circle cx="{x}" cy="{y + s * 0.08:.0f}" r="{s * 0.16:.0f}" fill="{p[0]}"/>')
    return _wrap(f'<rect width="1920" height="1080" fill="url(#g)"/>'
                 f'<rect x="0" y="980" width="1920" height="100" fill="#000" opacity="0.22"/>{forms}',
                 _grad(p))


WALLPAPER_STYLES_V3 = [
    ("watercolor", w_watercolor), ("retro-poster", w_retro_poster),
    ("cyber-city", w_cyber_city), ("forest-mist", w_forest_mist),
    ("deep-sea", w_deep_sea), ("desert", w_desert), ("snow-peak", w_snow_peak),
    ("sakura", w_sakura), ("space-station", w_space_station),
    ("abstract-sculpture", w_abstract_sculpture),
]

# 48 more line icons (dev tools / media / social / system status / file types).
ICONS_V3 = {
 "code": '<path d="M8 6l-6 6 6 6M16 6l6 6-6 6"/>',
 "git-branch": '<circle cx="6" cy="6" r="2.5"/><circle cx="6" cy="18" r="2.5"/><circle cx="18" cy="8" r="2.5"/><path d="M6 8.5v7M18 10.5c0 4-5 3.4-8.6 4.6"/>',
 "git-commit": '<circle cx="12" cy="12" r="3.5"/><path d="M3 12h5.5M15.5 12H21"/>',
 "bug": '<rect x="8" y="8" width="8" height="11" rx="4"/><path d="M12 8V5M9 5l-2-2M15 5l2-2M8 12H4M8 16H5M16 12h4M16 16h3M12 8v11"/>',
 "package": '<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9z"/><path d="M4 7.5l8 4.5 8-4.5M12 12v9"/>',
 "wrench": '<path d="M14.5 6.5a4.5 4.5 0 0 1 5.6-4.4l-3 3 1.4 2.8 3.1-.6a4.5 4.5 0 0 1-5.9 4.2L7 20a2.1 2.1 0 0 1-3-3l8.5-8.5a4.5 4.5 0 0 1 2-2z"/>',
 "server": '<rect x="4" y="4" width="16" height="7" rx="2"/><rect x="4" y="13" width="16" height="7" rx="2"/><circle cx="8" cy="7.5" r="0.8" fill="currentColor"/><circle cx="8" cy="16.5" r="0.8" fill="currentColor"/>',
 "api": '<path d="M9 4H7a3 3 0 0 0-3 3v3a3 3 0 0 1-2 3 3 3 0 0 1 2 3v1a3 3 0 0 0 3 3h2M15 4h2a3 3 0 0 1 3 3v3a3 3 0 0 0 2 3 3 3 0 0 0-2 3v1a3 3 0 0 1-3 3h-2"/>',
 "play": '<circle cx="12" cy="12" r="9"/><path d="M10 8.5l6 3.5-6 3.5z"/>',
 "pause": '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7M14 8.5v7"/>',
 "skip-forward": '<path d="M6 6l7 6-7 6zM16 6v12"/>',
 "skip-back": '<path d="M18 6l-7 6 7 6zM8 6v12"/>',
 "headphones": '<path d="M4 15v-2a8 8 0 0 1 16 0v2"/><rect x="3" y="14" width="4" height="7" rx="2"/><rect x="17" y="14" width="4" height="7" rx="2"/>',
 "microphone": '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M6 11a6 6 0 0 0 12 0M12 17v4"/>',
 "film": '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M7 5v14M17 5v14M3 9.5h4M3 14.5h4M17 9.5h4M17 14.5h4"/>',
 "podcast": '<circle cx="12" cy="11" r="2.4"/><path d="M8.5 7.5a5 5 0 0 0 0 7M15.5 7.5a5 5 0 0 1 0 7M6 5a9 9 0 0 0 0 12M18 5a9 9 0 0 1 0 12M12 13.5V21"/>',
 "radio": '<circle cx="12" cy="12" r="1.8"/><path d="M8.8 8.8a4.5 4.5 0 0 0 0 6.4M15.2 8.8a4.5 4.5 0 0 1 0 6.4M6 6a8.5 8.5 0 0 0 0 12M18 6a8.5 8.5 0 0 1 0 12"/>',
 "thumbs-up": '<path d="M7 21H4V10h3zM7 10l4.5-6.5c1.8 0 3 1.2 3 3L13.8 10H20a2 2 0 0 1 2 2.4l-1.2 6A2 2 0 0 1 18.8 20H7"/>',
 "message": '<path d="M21 5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h3v4l5-4h6a2 2 0 0 0 2-2z"/>',
 "at-sign": '<circle cx="12" cy="12" r="4"/><path d="M16 12v1.5a2.5 2.5 0 0 0 5 0V12a9 9 0 1 0-3.4 7.3"/>',
 "hash": '<path d="M9.5 4L7.5 20M16.5 4L14.5 20M4 9h17M3 15h17"/>',
 "rss": '<path d="M5 11a8 8 0 0 1 8 8M5 5a14 14 0 0 1 14 14"/><circle cx="6" cy="18" r="1.6" fill="currentColor"/>',
 "globe": '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.7 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.7-3.8-9S9.5 5.6 12 3z"/><path d="M5 6.5h14M5 17.5h14"/>',
 "bookmark": '<path d="M6 3h12v18l-6-4.5L6 21z"/>',
 "tag": '<path d="M3 12V4a1 1 0 0 1 1-1h8l9 9-8 8z"/><circle cx="8" cy="8" r="1.6"/>',
 "bluetooth": '<path d="M7 8l10 8-5 4V4l5 4L7 16"/>',
 "airplane-mode": '<path d="M21 15.5v-2l-8-4.5V4.2a1.7 1.7 0 0 0-3.4 0V9L2 13.5v2l7.6-2.3v4.6L7 19.6V21l4.3-1L15.6 21v-1.4l-2.6-1.8v-4.6z"/>',
 "moon": '<path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z"/>',
 "sun": '<circle cx="12" cy="12" r="4.5"/><path d="M12 2.5V5M12 19v2.5M2.5 12H5M19 12h2.5M5 5l1.8 1.8M17.2 17.2L19 19M19 5l-1.8 1.8M6.8 17.2L5 19"/>',
 "flashlight": '<path d="M9 3h6l1 5H8zM9.5 8v12a1.5 1.5 0 0 0 3 0V8M12 14v2.5"/>',
 "rotate": '<path d="M20 12a8 8 0 1 1-2.3-5.6M20 3v4.5h-4.5"/>',
 "power": '<path d="M12 3v8"/><path d="M6.3 6.5a8 8 0 1 0 11.4 0"/>',
 "usb": '<path d="M12 3v11M12 8l5-3M12 11L7 8"/><circle cx="12" cy="5" r="1.6"/><path d="M9 21h6v-4H9zM17 5h.01M7 8h.01"/>',
 "printer": '<path d="M7 8V3h10v5"/><rect x="3" y="8" width="18" height="8" rx="2"/><path d="M7 13h10v8H7z"/>',
 "monitor": '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M9 20h6M12 16v4"/>',
 "keyboard": '<rect x="2.5" y="6" width="19" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 14h6"/>',
 "mouse": '<rect x="7" y="3" width="10" height="18" rx="5"/><path d="M12 7v3.5"/>',
 "file-pdf": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/><path d="M8.5 17v-4h1.8a1.6 1.6 0 0 1 0 3.2H8.5M13.5 17v-4h1.6c1.4 0 2.4.9 2.4 2s-1 2-2.4 2z"/>',
 "file-sheet": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 15.5h6M12 10.5V18"/>',
 "file-slide": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/><rect x="9" y="11" width="6" height="4.5" rx="0.8"/><path d="M12 15.5V18"/>',
 "file-zip": '<path d="M6 3h8l4 4v14H6z"/><path d="M12 3v3M10.5 8h3M10.5 11h3v3h-3z"/>',
 "file-exe": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/><rect x="9" y="11" width="6" height="6" rx="1"/><path d="M10.5 14h3"/>',
 "file-font": '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9.5 17l2.5-6 2.5 6M10.4 15h3.2"/>',
 "folder-open": '<path d="M3 8V6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v1.5M3 8h18l-1.6 10a2 2 0 0 1-2 1.7H6.4a2 2 0 0 1-2-1.7z"/>',
 "hard-drive": '<path d="M4 13l2.5-7h11L20 13v6H4z"/><path d="M4 13h5l1.2 2h3.6L15 13h5"/><circle cx="17.5" cy="16.5" r="0.7" fill="currentColor"/>',
 "memory": '<rect x="3" y="8" width="18" height="8" rx="1.5"/><path d="M7 8V5.5M12 8V5.5M17 8V5.5M6 16v2.5M10 16v2.5M14 16v2.5M18 16v2.5M7 12h.01M12 12h.01M17 12h.01"/>',
 "fan": '<circle cx="12" cy="12" r="2"/><path d="M12 10c0-3 1-6 4-7 1.4 2.6.2 6-2.2 7.4M14 12.6c2.8.8 5.4 2.4 6 5.4-2.9.8-6-1-7.2-3.8M10.6 13.8c-2.8 1-6 .8-8.2-1.2 2-2.2 5.4-2.6 8-.8"/>',
 "thermometer": '<path d="M10 4a2 2 0 0 1 4 0v9.3a4.5 4.5 0 1 1-4 0z"/><circle cx="12" cy="17.5" r="1.8"/><path d="M12 15.5V8"/>',
 "gauge": '<path d="M4 15a8.5 8.5 0 1 1 16 0"/><path d="M12 15l4.5-5.5"/><circle cx="12" cy="15" r="1.6"/><path d="M4 19h16"/>',
}

THEMES_V3 = [
 ("cyber-city", "Cyber City", True, "#22d3ee", "#f472b6", "#05070f", "#0d1226", "#ecfeff"),
 ("deep-sea", "Deep Sea", True, "#0ea5e9", "#2dd4bf", "#032636", "#07354d", "#e0f2fe"),
 ("desert-dusk", "Desert Dusk", True, "#f59e0b", "#ef4444", "#2a1608", "#42240f", "#fff7ed"),
 ("snow-peak", "Snow Peak", False, "#0284c7", "#818cf8", "#eef6fc", "#ffffff", "#0c2d42"),
 ("watercolor", "Watercolor", False, "#db2777", "#7c3aed", "#f7f1e5", "#fffdf7", "#3f2d20"),
 ("retro-poster", "Retro Poster", False, "#c2410c", "#b45309", "#f5e6c8", "#fff8e6", "#431407"),
 ("forest-mist", "Forest Mist", False, "#047857", "#65a30d", "#e8f3ec", "#ffffff", "#123528"),
 ("space-station", "Space Station", True, "#38bdf8", "#facc15", "#050816", "#101736", "#f4f6ff"),
 ("abstract-sculpture", "Abstract Sculpture", True, "#f472b6", "#38bdf8", "#141021", "#221a38", "#fdf4ff"),
 ("matcha", "Matcha", False, "#65a30d", "#059669", "#f2f7e8", "#ffffff", "#26351a"),
 ("lavender-light", "Lavender Light", False, "#7c3aed", "#db2777", "#f3efff", "#ffffff", "#2e1065"),
 ("carbon-lime", "Carbon Lime", True, "#a3e635", "#22d3ee", "#0a0f0a", "#162016", "#f7fee7"),
]

SKINS_V3 = [
 ("ocean-wave", "Ocean Wave", "linear-gradient(160deg,rgba(3,105,161,.6),rgba(34,211,238,.4))", "#e0f2fe", "26px", "20px"),
 ("sakura-petal", "Sakura Petal", "linear-gradient(135deg,rgba(249,168,212,.55),rgba(255,241,242,.45))", "#500724", "22px", "26px"),
 ("cyber-grid", "Cyber Grid", "rgba(5,7,15,0.86)", "#ecfeff", "14px", "10px"),
 ("desert-sand", "Desert Sand", "linear-gradient(150deg,rgba(245,158,11,.5),rgba(239,68,68,.35))", "#431407", "18px", "18px"),
 ("snow-frost", "Snow Frost", "rgba(238,246,252,0.62)", "#0c2d42", "30px", "22px"),
 ("watercolor-wash", "Watercolor Wash", "linear-gradient(135deg,rgba(219,39,119,.32),rgba(124,58,237,.32))", "#3f2d20", "20px", "28px"),
 ("retro-print", "Retro Print", "#f5e6c8", "#431407", "0px", "6px"),
 ("matcha-cream", "Matcha Cream", "rgba(242,247,232,0.72)", "#26351a", "24px", "20px"),
]

# Cursor sets: id, name, fill, stroke, accent. Each set ships arrow, pointer,
# text, busy and move SVGs plus a manifest.json (the catalog entry).
CURSOR_SETS = [
 ("glass-arrow", "Glass Arrow", "#ffffff", "#1e293b", "#7c5cff"),
 ("neon-pointer", "Neon Pointer", "#0a0a1f", "#22d3ee", "#f472b6"),
 ("sakura-cursor", "Sakura Cursor", "#fff1f2", "#be185d", "#f9a8d4"),
 ("carbon-cursor", "Carbon Cursor", "#111827", "#f9fafb", "#a3e635"),
]

CURSOR_SHAPES = {
 "arrow": '<path d="M6 3l13 9-7.5 1.2L15 21l-3.2 1.4-3.4-7.6L4 19z" fill="{fill}" stroke="{stroke}" stroke-width="1.6" stroke-linejoin="round"/>',
 "pointer": '<path d="M9 21V9.5a1.8 1.8 0 0 1 3.6 0V5a1.8 1.8 0 0 1 3.6 0v4.2a1.8 1.8 0 0 1 3.3 1.2l1.6 4.6A7 7 0 0 1 14.5 21z" fill="{fill}" stroke="{stroke}" stroke-width="1.6" stroke-linejoin="round"/><circle cx="12.8" cy="5" r="1.3" fill="{accent}"/>',
 "text": '<path d="M8 4h8M12 4v16M8 20h8" fill="none" stroke="{stroke}" stroke-width="2.4" stroke-linecap="round"/><path d="M8 4h8M12 4v16M8 20h8" fill="none" stroke="{accent}" stroke-width="0.9" stroke-linecap="round"/>',
 "busy": '<circle cx="12" cy="12" r="8" fill="{fill}" stroke="{stroke}" stroke-width="1.6"/><path d="M12 7v5l3.5 2" fill="none" stroke="{accent}" stroke-width="2.2" stroke-linecap="round"/>',
 "move": '<path d="M12 3l3 3h-2v4h4V8l3 3-3 3v-2h-4v4h2l-3 3-3-3h2v-4H7v2L4 11l3-3v2h4V6H9z" fill="{fill}" stroke="{stroke}" stroke-width="1.4" stroke-linejoin="round"/>',
}

# WebAudio synth recipes: no binary audio. Each note: freq Hz, start offset s,
# duration s, waveform, gain envelope peak. Host renders via OscillatorNode.
SOUNDS = [
 ("ui-click", "UI Click", "ui", [("sine", 880, 0.0, 0.07, 0.18)]),
 ("ui-confirm", "UI Confirm", "ui", [("sine", 659, 0.0, 0.10, 0.20), ("sine", 988, 0.08, 0.14, 0.20)]),
 ("ui-cancel", "UI Cancel", "ui", [("sine", 523, 0.0, 0.10, 0.18), ("sine", 392, 0.08, 0.14, 0.18)]),
 ("notify-soft", "Notify Soft", "notify", [("triangle", 784, 0.0, 0.18, 0.22), ("triangle", 1175, 0.12, 0.24, 0.16)]),
 ("notify-chime", "Notify Chime", "notify", [("sine", 1319, 0.0, 0.30, 0.16), ("sine", 1760, 0.10, 0.36, 0.12)]),
 ("dock-pop", "Dock Pop", "dock", [("sine", 440, 0.0, 0.06, 0.16), ("sine", 660, 0.05, 0.08, 0.14)]),
 ("screenshot", "Screenshot", "system", [("square", 1568, 0.0, 0.05, 0.10), ("square", 2093, 0.05, 0.07, 0.10)]),
 ("taskbar-rescue", "Taskbar Rescue", "system", [("triangle", 523, 0.0, 0.12, 0.20), ("triangle", 659, 0.10, 0.12, 0.20), ("triangle", 784, 0.20, 0.20, 0.22)]),
]
