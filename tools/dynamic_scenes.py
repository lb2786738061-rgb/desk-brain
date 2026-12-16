#!/usr/bin/env python3
"""DeskBrain dynamic wallpaper scenes: 12 self-contained HTML+Canvas files.

Each scene is a single HTML file with no external dependencies. It reads an
optional `?fps=` cap, pauses when the page is hidden, and honours
prefers-reduced-motion by drawing one static frame. The Windows host feeds
the fps cap from core dynamic_wallpaper policy; the UI prototype previews
the same files in an iframe.
"""
import json

# id, display name, style, performance tier (low|medium|high), recommended fps,
# palette (bg, a, b, c), seed
SCENES = [
    ("aurora-flow", "极光流动", "aurora", "medium", 30, ("#04121f", "#2dd4bf", "#7c5cff", "#f472b6"), 11),
    ("starfield-particles", "星空粒子", "starfield", "low", 30, ("#050816", "#ffffff", "#818cf8", "#fde68a"), 23),
    ("rain-glass", "雨滴玻璃", "rain", "medium", 30, ("#0b1c2c", "#7dd3fc", "#e0f2fe", "#38bdf8"), 37),
    ("fluid-gradient", "流体渐变", "fluid", "low", 24, ("#12082b", "#7c5cff", "#2dd4bf", "#f472b6"), 41),
    ("contour-breath", "等高线呼吸", "contour", "low", 24, ("#071a12", "#34d399", "#a3e635", "#fef9c3"), 53),
    ("neon-grid", "霓虹网格", "neon", "medium", 30, ("#070714", "#f472b6", "#22d3ee", "#facc15"), 67),
    ("sakura-fall", "樱花飘落", "sakura", "medium", 30, ("#1d0f24", "#f9a8d4", "#f472b6", "#fff1f2"), 71),
    ("ocean-waves", "海洋波浪", "ocean", "low", 24, ("#032636", "#0ea5e9", "#22d3ee", "#e0f2fe"), 83),
    ("clock-orbit", "时钟星轨", "clock", "low", 30, ("#0a0f24", "#facc15", "#818cf8", "#f4f6ff"), 97),
    ("pixel-rain", "像素雨", "pixel", "high", 30, ("#03140c", "#22c55e", "#a3e635", "#ecfccb"), 103),
    ("fire-embers", "火焰余烬", "fire", "high", 30, ("#1c0703", "#f97316", "#f43f5e", "#fde68a"), 109),
    ("geometry-drift", "几何漂移", "geometry", "medium", 30, ("#0f172a", "#38bdf8", "#a78bfa", "#f472b6"), 127),
]

_ENGINE = r"""
const M = window.__MANIFEST__;
const cv = document.getElementById('c'), ctx = cv.getContext('2d');
let W = 0, H = 0, parts = [];
let seed = M.seed;
const rnd = () => (seed = (seed * 1664525 + 1013904223) >>> 0) / 4294967296;
function resize() {
  W = cv.width = innerWidth; H = cv.height = innerHeight;
  seed = M.seed; parts = [];
  const n = {low: 90, medium: 160, high: 260}[M.tier] || 120;
  for (let i = 0; i < n; i++) parts.push({
    x: rnd() * W, y: rnd() * H, s: 0.4 + rnd() * 1.8, r: 1 + rnd() * 3,
    a: rnd() * Math.PI * 2, v: 0.2 + rnd() * 1.1, c: M.palette[1 + (i % 3)]});
}
addEventListener('resize', resize); resize();
const P = M.palette;
function bg() { ctx.fillStyle = P[0]; ctx.fillRect(0, 0, W, H); }
function glow(x, y, r, color, alpha) {
  const g = ctx.createRadialGradient(x, y, 0, x, y, r);
  g.addColorStop(0, color); g.addColorStop(1, 'transparent');
  ctx.globalAlpha = alpha; ctx.fillStyle = g;
  ctx.fillRect(x - r, y - r, r * 2, r * 2); ctx.globalAlpha = 1;
}
const draw = {
  aurora(t) { bg();
    for (let i = 0; i < 5; i++) { ctx.beginPath();
      for (let x = 0; x <= W; x += 24) {
        const y = H * (0.22 + i * 0.11) + Math.sin(x / 340 + t / 1600 + i) * 70;
        x === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y); }
      ctx.strokeStyle = P[1 + i % 3]; ctx.globalAlpha = 0.32;
      ctx.lineWidth = 64 - i * 9; ctx.lineCap = 'round'; ctx.stroke(); }
    ctx.globalAlpha = 1;
    for (const p of parts) { ctx.fillStyle = '#fff'; ctx.globalAlpha = 0.35 + 0.6 * Math.abs(Math.sin(t / 900 + p.a));
      ctx.fillRect(p.x, p.y * 0.7, p.r, p.r); }
    ctx.globalAlpha = 1; },
  starfield(t) { bg(); glow(W * 0.72, H * 0.3, W * 0.42, P[2], 0.20);
    glow(W * 0.25, H * 0.75, W * 0.36, P[3], 0.12);
    for (const p of parts) { p.x -= p.v * 0.35; if (p.x < 0) p.x = W;
      ctx.fillStyle = p.c; ctx.globalAlpha = 0.3 + 0.7 * Math.abs(Math.sin(t / 700 + p.a));
      ctx.beginPath(); ctx.arc(p.x, p.y, p.r, 0, 7); ctx.fill(); }
    ctx.globalAlpha = 1; },
  rain(t) { const g = ctx.createLinearGradient(0, 0, 0, H);
    g.addColorStop(0, P[0]); g.addColorStop(1, '#123a52');
    ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
    glow(W * 0.8, H * 0.18, W * 0.3, P[1], 0.25);
    for (const p of parts) { p.y += p.v * 2.4; p.x += Math.sin(t / 500 + p.a) * 0.3;
      if (p.y > H + 12) { p.y = -12; p.x = Math.random() * W; }
      ctx.strokeStyle = P[2]; ctx.globalAlpha = 0.5; ctx.lineWidth = 1.4;
      ctx.beginPath(); ctx.moveTo(p.x, p.y);
      ctx.quadraticCurveTo(p.x + 2, p.y + 9, p.x, p.y + 16 + p.s * 8); ctx.stroke();
      ctx.beginPath(); ctx.arc(p.x, p.y, 2.2, 0, 7); ctx.stroke(); }
    ctx.globalAlpha = 1; },
  fluid(t) { bg();
    for (let i = 0; i < 6; i++) {
      const x = W * (0.18 + 0.14 * i) + Math.sin(t / 2600 + i * 1.7) * W * 0.09;
      const y = H * (0.3 + 0.11 * i) + Math.cos(t / 3100 + i) * H * 0.13;
      glow(x, y, W * 0.34, P[1 + i % 3], 0.42); } },
  contour(t) { bg(); const cx = W / 2, cy = H / 2;
    for (let i = 26; i > 0; i--) { ctx.beginPath();
      for (let a = 0; a <= 360; a += 6) {
        const w = 1 + 0.16 * Math.sin(a * Math.PI / 60 + i * 0.4 + t / 2400);
        const x = cx + i * 34 * w * Math.cos(a * Math.PI / 180);
        const y = cy + i * 24 * w * Math.sin(a * Math.PI / 180);
        a === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y); }
      ctx.strokeStyle = P[1 + i % 3]; ctx.globalAlpha = 0.22 + 0.55 * (1 - i / 27);
      ctx.lineWidth = 2; ctx.stroke(); }
    ctx.globalAlpha = 1; },
  neon(t) { bg();
    const sun = ctx.createLinearGradient(0, H * 0.18, 0, H * 0.62);
    sun.addColorStop(0, P[3]); sun.addColorStop(1, P[1]);
    ctx.fillStyle = sun; ctx.beginPath(); ctx.arc(W / 2, H * 0.52, H * 0.24, 0, 7); ctx.fill();
    ctx.fillStyle = P[0]; ctx.fillRect(0, H * 0.58, W, H * 0.42);
    ctx.strokeStyle = P[2]; ctx.globalAlpha = 0.65; ctx.lineWidth = 2;
    const off = (t / 28) % 44;
    for (let i = 0; i < 16; i++) { const y = H * 0.58 + (i * i * 2.1) + off * i / 8;
      if (y > H) continue;
      ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(W, y); ctx.stroke(); }
    for (let i = -12; i <= 12; i++) { ctx.beginPath();
      ctx.moveTo(W / 2 + i * 64, H * 0.58); ctx.lineTo(W / 2 + i * 320, H); ctx.stroke(); }
    ctx.globalAlpha = 1; },
  sakura(t) { const g = ctx.createLinearGradient(0, 0, 0, H);
    g.addColorStop(0, P[0]); g.addColorStop(1, '#3b1530');
    ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
    glow(W * 0.82, H * 0.2, W * 0.26, P[3], 0.35);
    for (const p of parts) { p.y += p.v * 1.1; p.x += Math.sin(t / 620 + p.a) * 1.1;
      p.a += 0.012; if (p.y > H + 16) { p.y = -16; p.x = Math.random() * W; }
      ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(p.a);
      ctx.fillStyle = p.c; ctx.globalAlpha = 0.85;
      ctx.beginPath(); ctx.ellipse(0, 0, 7 * p.s, 4 * p.s, 0, 0, 7); ctx.fill();
      ctx.restore(); }
    ctx.globalAlpha = 1; },
  ocean(t) { const g = ctx.createLinearGradient(0, 0, 0, H);
    g.addColorStop(0, '#062f47'); g.addColorStop(1, P[0]);
    ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
    glow(W * 0.78, H * 0.16, W * 0.22, P[3], 0.4);
    for (let i = 0; i < 6; i++) { ctx.beginPath(); ctx.moveTo(0, H);
      for (let x = 0; x <= W; x += 20) {
        const y = H * (0.42 + i * 0.1) + Math.sin(x / 260 + t / 1300 + i * 1.3) * 22;
        ctx.lineTo(x, y); }
      ctx.lineTo(W, H); ctx.closePath();
      ctx.fillStyle = P[1 + i % 2]; ctx.globalAlpha = 0.16 + i * 0.11; ctx.fill(); }
    ctx.globalAlpha = 1; },
  clock(t) { bg(); const cx = W / 2, cy = H / 2, R = Math.min(W, H) * 0.36;
    for (const p of parts) { ctx.fillStyle = '#fff'; ctx.globalAlpha = 0.5;
      ctx.fillRect(p.x, p.y, p.r, p.r); }
    ctx.globalAlpha = 1;
    for (let ring = 1; ring <= 3; ring++) { ctx.beginPath();
      ctx.arc(cx, cy, R * ring / 3, 0, 7);
      ctx.strokeStyle = P[2]; ctx.globalAlpha = 0.35; ctx.stroke(); }
    ctx.globalAlpha = 1;
    const now = new Date();
    const hands = [[now.getHours() % 12 + now.getMinutes() / 60, 12, 0.5, P[3], 7],
                   [now.getMinutes() + now.getSeconds() / 60, 60, 0.74, P[3], 5],
                   [now.getSeconds() + now.getMilliseconds() / 1000, 60, 0.86, P[1], 2.5]];
    for (const [v, div, len, color, w] of hands) {
      const a = v / div * Math.PI * 2 - Math.PI / 2;
      ctx.beginPath(); ctx.moveTo(cx, cy);
      ctx.lineTo(cx + Math.cos(a) * R * len, cy + Math.sin(a) * R * len);
      ctx.strokeStyle = color; ctx.lineWidth = w; ctx.lineCap = 'round'; ctx.stroke(); }
    for (let i = 0; i < 12; i++) { const a = i / 12 * Math.PI * 2;
      const x = cx + Math.cos(a + t / 9000) * R, y = cy + Math.sin(a + t / 9000) * R;
      glow(x, y, 26, P[1], 0.5); }
    ctx.fillStyle = P[1]; ctx.beginPath(); ctx.arc(cx, cy, 7, 0, 7); ctx.fill(); },
  pixel(t) { ctx.fillStyle = 'rgba(3,20,12,0.22)'; ctx.fillRect(0, 0, W, H);
    ctx.font = '18px monospace';
    for (const p of parts) { p.y += p.v * 3.2; if (p.y > H + 20) { p.y = -20; p.x = Math.random() * W; }
      ctx.fillStyle = p.c; ctx.globalAlpha = 0.35 + 0.65 * Math.abs(Math.sin(t / 300 + p.a));
      ctx.fillText('01<>/\\{}[]#$'[Math.floor(p.a * 10) % 12], p.x, p.y); }
    ctx.globalAlpha = 1; },
  fire(t) { bg(); glow(W / 2, H * 1.02, W * 0.55, P[1], 0.5);
    for (const p of parts) { p.y -= p.v * 2.0; p.x += Math.sin(t / 420 + p.a) * 0.9;
      if (p.y < -14) { p.y = H + 14; p.x = W * 0.2 + Math.random() * W * 0.6; }
      const life = Math.max(0, p.y / H);
      ctx.fillStyle = life > 0.55 ? P[3] : (life > 0.25 ? P[1] : P[2]);
      ctx.globalAlpha = 0.25 + 0.75 * life;
      ctx.beginPath(); ctx.arc(p.x, p.y, p.r * (0.5 + life), 0, 7); ctx.fill(); }
    ctx.globalAlpha = 1; },
  geometry(t) { const g = ctx.createLinearGradient(0, 0, W, H);
    g.addColorStop(0, P[0]); g.addColorStop(1, '#1e1b4b');
    ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
    parts.forEach((p, i) => { p.y -= p.v * 0.45; p.a += 0.0035 * p.s;
      if (p.y < -70) { p.y = H + 70; p.x = Math.random() * W; }
      ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(p.a);
      ctx.strokeStyle = p.c; ctx.globalAlpha = 0.55; ctx.lineWidth = 2.4;
      const s = 16 + p.s * 22;
      if (i % 3 === 0) { ctx.beginPath(); ctx.arc(0, 0, s / 2, 0, 7); ctx.stroke(); }
      else if (i % 3 === 1) ctx.strokeRect(-s / 2, -s / 2, s, s);
      else { ctx.beginPath(); ctx.moveTo(0, -s / 2); ctx.lineTo(s / 2, s / 2);
        ctx.lineTo(-s / 2, s / 2); ctx.closePath(); ctx.stroke(); }
      ctx.restore(); });
    ctx.globalAlpha = 1; },
};
const render = draw[M.style] || draw.fluid;
const fpsCap = Math.min(60, Math.max(1,
  parseInt(new URLSearchParams(location.search).get('fps') || M.fps, 10) || M.fps));
let last = 0, running = true;
function frame(t) {
  if (!running) return;
  if (t - last >= 1000 / fpsCap) { render(t); last = t; }
  requestAnimationFrame(frame);
}
document.addEventListener('visibilitychange', () => {
  running = !document.hidden;
  if (running) requestAnimationFrame(frame);
});
if (matchMedia('(prefers-reduced-motion: reduce)').matches) render(0);
else requestAnimationFrame(frame);
"""


def scene_manifest(scene):
    sid, name, style, tier, fps, palette, seed = scene
    return {"id": sid, "name": name, "style": style, "tier": tier,
            "fps": fps, "palette": list(palette), "seed": seed,
            "file": f"{sid}.html"}


def scene_html(scene):
    manifest = scene_manifest(scene)
    return (
        "<!DOCTYPE html>\n"
        f"<!-- DeskBrain dynamic wallpaper: {json.dumps(manifest, ensure_ascii=False)} -->\n"
        '<html lang="zh-CN"><head><meta charset="utf-8">'
        f"<title>{manifest['name']} · DeskBrain 动态壁纸</title>"
        "<style>html,body{margin:0;height:100%;overflow:hidden;background:"
        f"{manifest['palette'][0]}}}"
        "canvas{display:block;width:100vw;height:100vh}</style></head><body>"
        '<canvas id="c"></canvas>'
        f"<script>window.__MANIFEST__={json.dumps(manifest, ensure_ascii=False)};"
        f"{_ENGINE}</script></body></html>\n"
    )
