"use strict";
// DeskBrain UI prototype. Sample data only; the Windows host will feed real
// apps/windows through the same shapes as core (dock_model / launchpad).
const APPS = [
  { name: "浏览器", initials: "llq", glyph: "◎", color: "linear-gradient(135deg,#38bdf8,#2563eb)", pinned: true, running: true },
  { name: "微信", initials: "wx", glyph: "✉", color: "linear-gradient(135deg,#34d399,#059669)", pinned: true, running: true },
  { name: "代码编辑器", initials: "dmbjq", glyph: "</>", color: "linear-gradient(135deg,#7c5cff,#4f46e5)", pinned: true, running: true },
  { name: "文件", initials: "wj", glyph: "▦", color: "linear-gradient(135deg,#fbbf24,#f59e0b)", pinned: true, running: false },
  { name: "音乐", initials: "yy", glyph: "♪", color: "linear-gradient(135deg,#f472b6,#e11d48)", pinned: true, running: true },
  { name: "日历", initials: "rl", glyph: "▤", color: "linear-gradient(135deg,#fb7185,#e11d48)", pinned: false, running: false },
  { name: "计算器", initials: "jsq", glyph: "＝", color: "linear-gradient(135deg,#64748b,#334155)", pinned: false, running: true, uwp: true },
  { name: "Microsoft Store", initials: "ms", glyph: "⬒", color: "linear-gradient(135deg,#06b6d4,#0369a1)", pinned: false, running: true, uwp: true },
  { name: "设置", initials: "sz", glyph: "⚙", color: "linear-gradient(135deg,#94a3b8,#475569)", pinned: false, running: false, uwp: true },
  { name: "终端", initials: "zd", glyph: ">_", color: "linear-gradient(135deg,#1f2937,#000)", pinned: true, running: false },
  { name: "照片", initials: "zp", glyph: "▣", color: "linear-gradient(135deg,#a78bfa,#7c3aed)", pinned: false, running: false },
  { name: "游戏", initials: "yx", glyph: "✦", color: "linear-gradient(135deg,#f43f5e,#9333ea)", pinned: false, running: false },
];
const WALLPAPERS = [
  ["极光", "linear-gradient(140deg,#0b1020,#134e4a 60%,#2dd4bf)"],
  ["星云", "linear-gradient(140deg,#1a0b2e,#7c5cff 60%,#f472b6)"],
  ["深海", "linear-gradient(140deg,#071a2e,#0369a1 60%,#38bdf8)"],
  ["余烬", "linear-gradient(140deg,#2b1207,#c2410c 60%,#fbbf24)"],
  ["森林", "linear-gradient(140deg,#052e22,#059669 60%,#a3e635)"],
  ["霓虹", "linear-gradient(140deg,#0a0a1f,#db2777 60%,#22d3ee)"],
  ["纸光", "linear-gradient(140deg,#fdf6ec,#f59e0b 60%,#ef4444)"],
  ["晴空", "linear-gradient(140deg,#eef4ff,#60a5fa 60%,#06b6d4)"],
];
const THEMES = [
  ["午夜极光", "#7c5cff", "#2dd4bf", "#0b1020"],
  ["深海", "#38bdf8", "#818cf8", "#071a2e"],
  ["樱花夜", "#f472b6", "#e879f9", "#1a0b2e"],
  ["森林玻璃", "#34d399", "#a3e635", "#052e22"],
  ["余烬", "#fb923c", "#f43f5e", "#2b1207"],
  ["石墨金", "#facc15", "#f59e0b", "#111827"],
  ["纸光", "#d97706", "#dc2626", "#fdf6ec"],
  ["晴空", "#2563eb", "#06b6d4", "#eef4ff"],
];


// Settings center state (batch 8): mirrors core/settings v4 defaults.
// The full catalog lives in the settings-center section at the bottom;
// Dock/island/theme read this same state so profile switches are real.
const SETTINGS_STATE = {
  themeId: "midnight-aurora", accentColor: "#7c5cff", darkMode: "auto",
  uiScalePercent: 100, cornerRadius: 18, glassOpacity: 72, fontSize: 14,
  dockEdge: "bottom", dockIconSize: 52, dockShowRunning: true,
  dockMagnification: true, dockAutoHide: false, dockOpacity: 88,
  taskbarAutoHide: false, dynamicIsland: true, islandPosition: "top-center",
  islandAutoCollapseSec: 5, islandShowMusic: true, islandFullscreenHide: true,
  widgetsEnabled: true, widgetGridSnap: true, widgetOpacity: 92,
  widgetScale: 100, wallpaperId: "aurora-01", dynamicWallpaper: false,
  dynamicFpsCap: 30, wallpaperPauseFullscreen: true,
  wallpaperPauseBattery: true, organizerEnabled: true, fenceOpacity: 64,
  fenceDoubleClickHide: true, organizerAutoClassify: true,
  mediaEnabled: true, mediaHotkeys: true, mediaShowLyrics: true,
  volumeStepPercent: 2, hotkeyLaunchpad: "Ctrl+Alt+L",
  hotkeyRescueTaskbar: "Ctrl+Alt+T", hotkeySettings: "Ctrl+Alt+S",
  hotkeyIsland: "Ctrl+Alt+I", autostart: false, performanceMode: "balanced",
  animationLevel: "full", fpsCap: 60, reduceMotion: false,
  highContrast: false, largeText: false, focusHighlight: true,
  autoBackupEnabled: true, autoBackupKeep: 7, autoBackupIntervalHours: 24,
  syncEnabled: false, syncFolder: "",
};

const $ = (s) => document.querySelector(s);

function tickClock() {
  const now = new Date();
  $("#clockTime").textContent =
    String(now.getHours()).padStart(2, "0") + ":" + String(now.getMinutes()).padStart(2, "0");
  $("#clockDate").textContent = now.toLocaleDateString("zh-CN",
    { month: "long", day: "numeric", weekday: "long" });
}
tickClock();
setInterval(tickClock, 10000);

// Launchpad search: prefix > initials > substring (mirrors core ranking).
function searchApps(query) {
  const q = query.trim().toLowerCase();
  if (!q) return APPS;
  return APPS.map((app) => {
    let score = 0;
    if (app.name.toLowerCase().startsWith(q)) score = 100;
    else if (app.initials.startsWith(q)) score = 70;
    else if (app.name.toLowerCase().includes(q)) score = 50;
    return { app, score };
  }).filter((x) => x.score > 0)
    .sort((a, b) => b.score - a.score)
    .map((x) => x.app);
}
function renderApps(list) {
  $("#appGrid").innerHTML = list.map((app) =>
    `<button class="app"><span class="tile" style="background:${app.color}">${app.glyph}</span>` +
    `<span>${app.name}</span></button>`).join("") ||
    '<p class="hint">没有找到应用</p>';
}
renderApps(APPS);
$("#search").addEventListener("input", (e) => renderApps(searchApps(e.target.value)));

// Wallpapers + themes (click to preview).
$("#wallGrid").innerHTML = WALLPAPERS.map(([name, bg], i) =>
  `<div class="wall" data-i="${i}" title="${name}" style="background:${bg}"></div>`).join("");
$("#wallGrid").addEventListener("click", (e) => {
  const el = e.target.closest(".wall");
  if (el) document.querySelector(".wallpaper").style.background = WALLPAPERS[+el.dataset.i][1];
});
$("#themeGrid").innerHTML = THEMES.map(([name, a, b, bg], i) =>
  `<div class="theme-card" data-i="${i}" style="background:${bg};color:${bg === "#fdf6ec" || bg === "#eef4ff" ? "#1e293b" : "#f4f6ff"}">` +
  `${name}<div class="swatches"><i style="background:${a}"></i><i style="background:${b}"></i></div></div>`).join("");
$("#themeGrid").addEventListener("click", (e) => {
  const el = e.target.closest(".theme-card");
  if (!el) return;
  const [, accent, accent2] = THEMES[+el.dataset.i];
  document.documentElement.style.setProperty("--db-accent", accent);
  document.documentElement.style.setProperty("--db-accent-2", accent2);
});

// Tabs.
document.querySelector(".panel-tabs").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-tab]");
  if (!btn) return;
  document.querySelectorAll(".panel-tabs button").forEach((b) => b.classList.toggle("active", b === btn));
  document.querySelectorAll(".tab-page").forEach((p) =>
    p.classList.toggle("active", p.id === "tab-" + btn.dataset.tab));
});

// Dock: pinned, separator, running area (incl. UWP), separator, trash.
// Running dots mark open programs; magnification follows the cursor.
function renderDock() {
  const showRunning = SETTINGS_STATE.dockShowRunning;
  const pinned = APPS.filter((a) => a.pinned);
  const running = APPS.filter((a) => a.running && !a.pinned);
  const item = (app) =>
    `<div class="dock-item${app.running ? " running" : ""}" data-name="${app.name}">` +
    `<span class="tip">${app.name}${app.uwp ? " · UWP" : ""}</span>` +
    `<span class="tile" style="background:${app.color}">${app.glyph}</span><span class="dot"></span></div>`;
  let html = `<div class="dock-item" data-name="启动台"><span class="tip">启动台</span>` +
    `<span class="tile" style="background:linear-gradient(135deg,#7c5cff,#2dd4bf)">▦</span><span class="dot"></span></div>`;
  html += pinned.map(item).join("");
  if (showRunning && running.length)
    html += `<div class="dock-sep"></div>` + running.map(item).join("");
  html += `<div class="dock-sep"></div><div class="dock-item" data-name="回收站">` +
    `<span class="tip">回收站</span><span class="tile" style="background:linear-gradient(135deg,#94a3b8,#64748b)">♻</span><span class="dot"></span></div>`;
  $("#dock").innerHTML = html;
}
renderDock();

const dock = $("#dock");
dock.addEventListener("mousemove", (e) => {
  if (!SETTINGS_STATE.dockMagnification) return;
  dock.querySelectorAll(".dock-item").forEach((el) => {
    const rect = el.getBoundingClientRect();
    const dist = Math.abs(e.clientX - (rect.left + rect.width / 2));
    const scale = Math.max(1, 1.55 - dist / 130);
    el.style.transform = `scale(${scale.toFixed(3)}) translateY(${(-(scale - 1) * 14).toFixed(1)}px)`;
  });
});
dock.addEventListener("mouseleave", () => {
  dock.querySelectorAll(".dock-item").forEach((el) => { el.style.transform = ""; });
});
dock.addEventListener("click", (e) => {
  const el = e.target.closest(".dock-item");
  if (el) $("#islandText").textContent = "DeskBrain · 已打开 " + el.dataset.name;
});

// Settings wiring lives in the settings-center section (batch 8).

// Media center (batch 7): one shared media state drives the media tab,
// the music widget and the island music activity. Demo data only -- the
// Windows host feeds real OS media sessions (GSMTC) in this same shape;
// no music-platform API is involved. Mirrors core media_session
// (session selection, seek clamp, volume), lyrics (LRC parse/current
// line) and audio_visualizer (attack/decay/peak) rules.
function makeLrc(title, artist, lines, duration) {
  const step = duration / (lines.length + 1);
  const stamp = (s) => {
    const m = Math.floor(s / 60), sec = s - m * 60;
    return `[${String(m).padStart(2, "0")}:${sec.toFixed(2).padStart(5, "0")}]`;
  };
  return `[ti:${title}]\n[ar:${artist}]\n` +
    lines.map((line, i) => stamp(step * (i + 1)) + line).join("\n");
}
function parseLrc(text) { // mirrors core lyrics::ParseLrc (subset)
  const lines = [];
  for (const row of text.split("\n")) {
    const tags = [...row.matchAll(/\[(\d+):(\d+(?:\.\d+)?)\]/g)];
    if (!tags.length) continue;
    const body = row.replace(/(\[[^\]]*\])+/g, "").trim();
    for (const tag of tags)
      lines.push({ time: +tag[1] * 60 + +tag[2], text: body });
  }
  return lines.sort((a, b) => a.time - b.time);
}
const MEDIA_SOURCES = [
  { id: "radio", app: "DeskBrain Radio", badge: "示例会话", tracks: [
    { title: "Lo-fi Beats", artist: "DeskBrain Radio", album: "桌面电台", duration: 180,
      cover: "linear-gradient(140deg,#7c5cff,#2dd4bf)",
      lyrics: ["午后的光落在键盘上", "节拍轻轻推着窗", "代码和咖啡都刚刚好", "桌面安静得像海港", "把烦恼调成静音", "让旋律陪我们远航"] },
    { title: "Aurora Sketch", artist: "DeskBrain Radio", album: "桌面电台", duration: 204,
      cover: "linear-gradient(140deg,#0f766e,#312e81)",
      lyrics: ["极光在屏幕上醒来", "绿色的河漫过夜空", "我们把愿望写进便签", "贴在星星够得着的地方", "风把云吹成薄荷糖", "天亮之前再听一遍"] },
  ]},
  { id: "qqmusic", app: "QQ音乐", badge: "系统会话演示", tracks: [
    { title: "极光之夜", artist: "示例歌手", album: "夜空专辑", duration: 214,
      cover: "linear-gradient(140deg,#134e4a,#2dd4bf)",
      lyrics: ["城市的灯一盏盏熄灭", "极光在窗外慢慢展开", "你说今晚的风很轻", "轻得能托起所有梦", "我们数着星星回家", "把夜色装进口袋"] },
    { title: "城市微光", artist: "示例歌手", album: "夜空专辑", duration: 196,
      cover: "linear-gradient(140deg,#1e3a8a,#f472b6)",
      lyrics: ["霓虹在雨里开花", "地铁穿过凌晨的站", "你的消息亮了一下", "像一颗小小的太阳", "城市再大也不怕", "微光会找到方向"] },
  ]},
  { id: "netease", app: "网易云音乐", badge: "系统会话演示", tracks: [
    { title: "海边信件", artist: "示例乐队", album: "潮汐", duration: 187,
      cover: "linear-gradient(140deg,#0369a1,#7dd3fc)",
      lyrics: ["把信折成一只小船", "放进退潮的海湾", "浪花替我读完它", "再把回音寄回岸边", "贝壳里藏着夏天", "风一吹就沙沙响"] },
    { title: "山间电台", artist: "示例乐队", album: "潮汐", duration: 223,
      cover: "linear-gradient(140deg,#065f46,#a3e635)",
      lyrics: ["山间的电台开播了", "松涛是它的开场白", "云朵飘过信号塔", "把歌声带到山外", "我们在山顶生火", "听星星慢慢落下来"] },
  ]},
  { id: "browser", app: "浏览器", badge: "系统会话演示", tracks: [
    { title: "Lo-fi Beats (Live)", artist: "网页播放器", album: "直播", duration: 3600,
      cover: "linear-gradient(140deg,#334155,#0ea5e9)",
      lyrics: ["直播间的灯还亮着", "节拍陪着深夜的人", "弹幕飘过像流星", "愿你今晚好梦"] },
  ]},
];
let islandKind = "music"; // shared with the island demo below
const media = {
  source: 0, playing: false, volume: 0.5, muted: false, seeking: false,
  perSource: MEDIA_SOURCES.map(() => ({ track: 0, position: 42 })),
};
const mediaSource = () => MEDIA_SOURCES[media.source];
const mediaState = () => media.perSource[media.source];
const mediaTrack = () => mediaSource().tracks[mediaState().track];
let mediaLyrics = [];
const fmtTime = (s) => {
  s = Math.max(0, Math.floor(s));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
  return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" +
    String(sec).padStart(2, "0");
};
function renderMediaSources() {
  $("#mediaSources").innerHTML = MEDIA_SOURCES.map((source, i) =>
    `<button data-source="${i}" class="${i === media.source ? "active" : ""}">` +
    `${source.app}<span class="dyn-badge">${i === media.source
      ? (media.playing ? "正在播放" : "已暂停") : source.badge}</span></button>`).join("");
}
function renderMediaTrack() {
  const track = mediaTrack(), source = mediaSource();
  $("#mediaTitle").textContent = track.title;
  $("#mediaArtist").textContent = track.artist;
  $("#mediaAlbum").textContent = `${track.album} · 来源：${source.app}（${source.badge}）`;
  $("#mediaCover").style.background = track.cover;
  $("#musicCover").style.background = track.cover;
  $("#musicTitle").textContent = track.title;
  $("#musicArtist").textContent = track.artist;
  $("#mediaDur").textContent = fmtTime(track.duration);
  mediaLyrics = parseLrc(makeLrc(track.title, track.artist,
                                 track.lyrics, track.duration));
  $("#mediaLyrics").innerHTML = mediaLyrics.map((line, i) =>
    `<li data-i="${i}">${line.text}</li>`).join("");
  renderMediaSources();
  syncMediaProgress();
  syncIslandMusic();
}
function syncMediaProgress() {
  const track = mediaTrack(), pos = mediaState().position;
  if (!media.seeking) $("#mediaSeek").value = String(Math.round(pos / track.duration * 1000));
  $("#mediaPos").textContent = fmtTime(pos);
  $("#progressBar").style.width = (pos / track.duration * 100) + "%";
  let current = -1;
  mediaLyrics.forEach((line, i) => { if (pos >= line.time) current = i; });
  document.querySelectorAll("#mediaLyrics li").forEach((li, i) => {
    const active = i === current;
    if (active && !li.classList.contains("active"))
      li.scrollIntoView({ block: "nearest", behavior: "smooth" });
    li.classList.toggle("active", active);
    li.classList.toggle("next", i === current + 1);
  });
}
function syncMediaButtons() {
  $("#mediaPlay").textContent = media.playing ? "❚❚" : "▶";
  $("#playBtn").textContent = media.playing ? "❚❚" : "▶";
  $("#mediaMute").textContent = media.muted || media.volume === 0 ? "🔇" : "🔊";
  $("#mediaVolume").value = String(Math.round(media.volume * 100));
  $("#mediaVolumeLabel").textContent =
    (media.muted ? "静音 · " : "") + Math.round(media.volume * 100) + "%";
  renderMediaSources();
  syncIslandMusic();
}
function mediaToggle() { media.playing = !media.playing; syncMediaButtons(); }
function mediaStep(delta) {
  const state = mediaState(), count = mediaSource().tracks.length;
  state.track = (state.track + delta + count) % count;
  state.position = 0;
  renderMediaTrack();
}
$("#mediaPlay").addEventListener("click", mediaToggle);
$("#playBtn").addEventListener("click", mediaToggle);
$("#mediaNext").addEventListener("click", () => mediaStep(1));
$("#mediaPrev").addEventListener("click", () => mediaStep(-1));
$("#mediaSources").addEventListener("click", (e) => {
  const btn = e.target.closest("[data-source]");
  if (!btn) return;
  media.source = +btn.dataset.source; // session switch, position kept per source
  renderMediaTrack();
  syncMediaButtons();
});
$("#mediaSeek").addEventListener("pointerdown", () => { media.seeking = true; });
$("#mediaSeek").addEventListener("pointerup", () => { media.seeking = false; });
$("#mediaSeek").addEventListener("input", (e) => {
  mediaState().position = +e.target.value / 1000 * mediaTrack().duration;
  syncMediaProgress();
});
$("#mediaVolume").addEventListener("input", (e) => {
  media.volume = +e.target.value / 100;
  if (media.volume > 0) media.muted = false;
  syncMediaButtons();
});
$("#mediaMute").addEventListener("click", () => {
  media.muted = !media.muted;
  syncMediaButtons();
});
setInterval(() => {
  if (!media.playing) return;
  const state = mediaState();
  state.position += 0.25;
  if (state.position >= mediaTrack().duration) { mediaStep(1); return; }
  syncMediaProgress();
}, 250);
// Spectrum demo: sine-mixture levels through core-style smoothing
// (attack 0.65 / decay 0.14 / peak decay 0.012, 32 bars).
const spectrum = { heights: new Array(32).fill(0), peaks: new Array(32).fill(0) };
function drawSpectrum(now) {
  requestAnimationFrame(drawSpectrum);
  const canvas = $("#mediaSpectrum");
  if (!$("#tab-media").classList.contains("active")) return;
  const ctx = canvas.getContext("2d");
  const { width, height } = canvas;
  ctx.clearRect(0, 0, width, height);
  const barWidth = width / 32;
  for (let i = 0; i < 32; i++) {
    const t = now / 1000;
    const level = media.playing
      ? Math.max(0.02, Math.min(1,
          0.45 + 0.35 * Math.sin(t * 2.1 + i * 0.55) *
                 Math.sin(t * 0.7 + i * 0.13) +
          0.2 * Math.sin(t * 5.3 + i * 1.7) * (1 - i / 40)))
      : 0;
    const rate = level > spectrum.heights[i] ? 0.65 : 0.14;
    spectrum.heights[i] += (level - spectrum.heights[i]) * rate;
    spectrum.peaks[i] = Math.max(spectrum.heights[i],
                                 spectrum.peaks[i] - 0.012);
    const h = spectrum.heights[i] * (height - 8);
    const gradient = ctx.createLinearGradient(0, height, 0, 0);
    gradient.addColorStop(0, "#7c5cff");
    gradient.addColorStop(1, "#2dd4bf");
    ctx.fillStyle = gradient;
    ctx.fillRect(i * barWidth + 2, height - h, barWidth - 4, h);
    ctx.fillStyle = "rgba(244,114,182,.9)";
    ctx.fillRect(i * barWidth + 2,
                 height - spectrum.peaks[i] * (height - 8) - 2, barWidth - 4, 2);
  }
}
requestAnimationFrame(drawSpectrum);
renderMediaTrack();
syncMediaButtons();

// Dynamic wallpapers: 12 self-contained scenes under
// resources/dynamic-wallpapers/ (manifest mirrors core policy tiers).
const DYNAMIC_SCENES = [
  ["aurora-flow", "极光流动", "medium", 30, "linear-gradient(140deg,#04121f,#134e4a 60%,#2dd4bf)"],
  ["starfield-particles", "星空粒子", "low", 30, "linear-gradient(140deg,#050816,#312e81 60%,#818cf8)"],
  ["rain-glass", "雨滴玻璃", "medium", 30, "linear-gradient(140deg,#0b1c2c,#075985 60%,#7dd3fc)"],
  ["fluid-gradient", "流体渐变", "low", 24, "linear-gradient(140deg,#12082b,#7c5cff 60%,#f472b6)"],
  ["contour-breath", "等高线呼吸", "low", 24, "linear-gradient(140deg,#071a12,#065f46 60%,#a3e635)"],
  ["neon-grid", "霓虹网格", "medium", 30, "linear-gradient(140deg,#070714,#9d174d 60%,#22d3ee)"],
  ["sakura-fall", "樱花飘落", "medium", 30, "linear-gradient(140deg,#1d0f24,#9d174d 60%,#f9a8d4)"],
  ["ocean-waves", "海洋波浪", "low", 24, "linear-gradient(140deg,#032636,#0369a1 60%,#22d3ee)"],
  ["clock-orbit", "时钟星轨", "low", 30, "linear-gradient(140deg,#0a0f24,#3730a3 60%,#facc15)"],
  ["pixel-rain", "像素雨", "high", 30, "linear-gradient(140deg,#03140c,#14532d 60%,#22c55e)"],
  ["fire-embers", "火焰余烬", "high", 30, "linear-gradient(140deg,#1c0703,#9a3412 60%,#f97316)"],
  ["geometry-drift", "几何漂移", "medium", 30, "linear-gradient(140deg,#0f172a,#1e3a8a 60%,#a78bfa)"],
];
const TIER_LABEL = { low: "低功耗", medium: "均衡", high: "高性能" };
$("#dynGrid").innerHTML = DYNAMIC_SCENES.map(([id, name, tier, fps, bg], i) =>
  `<div class="dyn-card${i === 0 ? " active" : ""}" data-i="${i}" style="background:${bg}">` +
  `<div class="dyn-name">${name}</div>` +
  `<span class="dyn-badge tier-${tier}">${TIER_LABEL[tier]}</span>` +
  `<span class="dyn-badge">${fps} fps</span></div>`).join("");
$("#dynGrid").addEventListener("click", (e) => {
  const el = e.target.closest(".dyn-card");
  if (!el) return;
  const [id, name, , fps] = DYNAMIC_SCENES[+el.dataset.i];
  document.querySelectorAll(".dyn-card").forEach((c) =>
    c.classList.toggle("active", c === el));
  $("#dynFrame").src = `../resources/dynamic-wallpapers/${id}.html?fps=${fps}`;
  $("#islandText").textContent = "DeskBrain · 动态壁纸 " + name;
});

// Widget gallery (batch 4): 12 built-in plugin packages, live iframe
// previews, permission badges, add/remove onto a layout grid with drag.
// Mirrors core plugin_registry (permissions) + widget_layout (placement).
const WIDGETS = [
  ["clock", "时钟", []], ["calendar", "日历", []],
  ["weather", "天气", ["network", "storage"]], ["todo", "待办", ["storage"]],
  ["countdown", "倒计时", ["storage"]], ["music", "音乐", ["media-control"]],
  ["system-monitor", "系统监控", ["system-info"]], ["notes", "便签", ["storage"]],
  ["photos", "相册", []], ["quick-launch", "快捷启动", []],
  ["pomodoro", "番茄钟", []], ["hot-list", "热搜", ["network"]],
];
const placed = new Set();
function renderWidgetGallery() {
  $("#widgetGrid").innerHTML = WIDGETS.map(([id, name, perms]) =>
    `<div class="widget-card"><div class="widget-name">${name}</div>` +
    `<iframe title="${name} 预览" src="../widgets/${id}/index.html"></iframe>` +
    `<div>${perms.length ? perms.map((p) => `<span class="dyn-badge">${p}</span>`).join("")
                          : '<span class="dyn-badge tier-low">零权限</span>'}</div>` +
    `<button class="widget-add" data-id="${id}">${placed.has(id) ? "移除" : "添加"}</button></div>`
  ).join("");
}
function renderWidgetStage() {
  $("#widgetStage").innerHTML = [...placed].map((id) => {
    const name = WIDGETS.find((w) => w[0] === id)[1];
    return `<div class="stage-item" draggable="true" data-id="${id}">${name}` +
      `<button class="stage-x" data-id="${id}" aria-label="移除">×</button></div>`;
  }).join("") || '<span class="hint">布局网格为空，从下方添加组件</span>';
}
renderWidgetGallery(); renderWidgetStage();
$("#widgetGrid").addEventListener("click", (e) => {
  const btn = e.target.closest(".widget-add"); if (!btn) return;
  placed.has(btn.dataset.id) ? placed.delete(btn.dataset.id) : placed.add(btn.dataset.id);
  renderWidgetGallery(); renderWidgetStage();
});
$("#widgetStage").addEventListener("click", (e) => {
  const x = e.target.closest(".stage-x"); if (!x) return;
  placed.delete(x.dataset.id); renderWidgetGallery(); renderWidgetStage();
});
let dragId = null;
$("#widgetStage").addEventListener("dragstart", (e) => {
  dragId = e.target.closest(".stage-item")?.dataset.id || null;
});
$("#widgetStage").addEventListener("dragover", (e) => e.preventDefault());
$("#widgetStage").addEventListener("drop", (e) => {
  e.preventDefault();
  const target = e.target.closest(".stage-item");
  if (!dragId || !target || target.dataset.id === dragId) return;
  const order = [...placed].filter((id) => id !== dragId);
  order.splice(order.indexOf(target.dataset.id), 0, dragId);
  placed.clear(); order.forEach((id) => placed.add(id));
  renderWidgetStage();
});

// Dynamic island demo (batch 5): switchable activities mirroring core
// island::Controller — priority preemption, transient auto-expire back to
// ambient music (mini), secondary badge, progress ring, hover expand.
const ISLAND_ACTIVITIES = {
  music:        { icon: "♪", title: "Lo-fi Beats", sub: "DeskBrain Radio · 正在播放", progress: -1 },
  timer:        { icon: "◷", title: "番茄钟 18:24", sub: "专注中 · 还剩 18 分 24 秒", progress: 0.26 },
  download:     { icon: "↓", title: "DeskBrain-Setup.exe", sub: "下载中 · 12.4 MB/s", progress: 0.62 },
  charging:     { icon: "⚡", title: "充电中 78%", sub: "约 24 分钟充满", progress: 0.78 },
  notification: { icon: "✉", title: "微信 · brain", sub: "第五批做好了吗？", progress: -1, transient: 4000 },
  call:         { icon: "☎", title: "来电 · brain", sub: "全屏时也会穿透显示", progress: -1 },
};
let islandTimer = null, islandProgressTimer = null;
function syncIslandMusic() {
  if (islandKind !== "music") return;
  const track = mediaTrack();
  $("#islandText").textContent = track.title;
  $("#islandSub").textContent = track.artist + " · " +
    (media.playing ? "正在播放" : "已暂停") + " · " + mediaSource().app;
}
function setIsland(kind) {
  islandKind = kind;
  const a = ISLAND_ACTIVITIES[kind];
  const island = $("#island");
  $("#islandIcon").textContent = a.icon;
  $("#islandText").textContent = a.title;
  $("#islandSub").textContent = a.sub;
  island.classList.toggle("has-progress", a.progress >= 0);
  island.classList.toggle("expanded", kind === "call" || kind === "notification");
  // Secondary badge: music keeps playing behind higher-priority activities.
  $("#islandBadge").hidden = kind === "music";
  if (a.progress >= 0)
    $("#islandArc").style.strokeDashoffset = String(94.2 * (1 - a.progress));
  document.querySelectorAll("#islandSwitch button").forEach((b) =>
    b.classList.toggle("active", b.dataset.kind === kind));
  if (kind === "music") syncIslandMusic();
  clearTimeout(islandTimer); clearInterval(islandProgressTimer);
  if (a.transient) // notification expires -> back to ambient music
    islandTimer = setTimeout(() => setIsland("music"), a.transient);
  if (kind === "download") { // progress ring advances, then lingers/expires
    let p = a.progress;
    islandProgressTimer = setInterval(() => {
      p = Math.min(1, p + 0.04);
      $("#islandArc").style.strokeDashoffset = String(94.2 * (1 - p));
      if (p >= 1) {
        clearInterval(islandProgressTimer);
        $("#islandSub").textContent = "下载完成";
        islandTimer = setTimeout(() => setIsland("music"), 3000);
      }
    }, 400);
  }
}
$("#islandSwitch").innerHTML = Object.entries(ISLAND_ACTIVITIES).map(([kind, a]) =>
  `<button data-kind="${kind}"${kind === "music" ? ' class="active"' : ""}>${a.icon} ${a.title.split(" ")[0]}</button>`).join("");
$("#islandSwitch").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-kind]");
  if (btn) setIsland(btn.dataset.kind);
});
$("#island").addEventListener("click", () => {
  $("#islandSub").textContent = "已跳转到当前活动（演示）";
});

// Desktop organizer demo (batch 5): mock icons classify into fences,
// drag between fences, collapse, one-click organize = preview -> confirm
// -> undo. System icons never move; conflicts rename, never overwrite.
const ORG_CATEGORIES = { documents: "文档", images: "图片", programs: "程序",
                         shortcuts: "快捷方式", other: "其他" };
const ORG_EXT = { docx: "documents", pdf: "documents", xlsx: "documents",
  png: "images", jpg: "images", exe: "programs", lnk: "shortcuts" };
let orgIcons = [
  { name: "报告.docx", fence: null }, { name: "预算.xlsx", fence: null },
  { name: "截图.png", fence: null }, { name: "壁纸.jpg", fence: null },
  { name: "setup.exe", fence: null }, { name: "微信.lnk", fence: null },
  { name: "备忘.xyz", fence: null },
  { name: "报告.docx", fence: "documents" }, // pre-existing: conflict demo
  { name: "回收站", fence: null, system: true },
];
const orgCollapsed = new Set();
let orgPlan = null, orgUndoState = null;
const orgClassify = (name) =>
  ORG_EXT[name.split(".").pop().toLowerCase()] || "other";
function orgTile(name, system) {
  const glyph = system ? "♻" : { documents: "▤", images: "▣", programs: "⚙",
    shortcuts: "↗", other: "▦" }[orgClassify(name)];
  const color = { documents: "#2563eb", images: "#db2777", programs: "#475569",
    shortcuts: "#059669", other: "#d97706" }[orgClassify(name)];
  return `<span class="tile" style="background:${system ? "#64748b" : color}">${glyph}</span>`;
}
function renderOrganizer() {
  const fenceHtml = Object.entries(ORG_CATEGORIES).map(([id, label]) => {
    const members = orgIcons.map((icon, i) => ({ icon, i }))
      .filter(({ icon }) => icon.fence === id);
    const collapsed = orgCollapsed.has(id);
    return `<div class="org-fence" data-fence="${id}">
      <div class="org-fence-title" data-collapse="${id}"><span>${label} (${members.length})</span><span>${collapsed ? "▸" : "▾"}</span></div>
      ${collapsed ? "" : `<div class="org-icons">${members.map(({ icon, i }) =>
        `<div class="org-icon" draggable="true" data-i="${i}">${orgTile(icon.name)}<span>${icon.name}</span></div>`).join("")}</div>`}
    </div>`;
  }).join("");
  const loose = orgIcons.map((icon, i) => ({ icon, i })).filter(({ icon }) => !icon.fence);
  $("#orgStage").innerHTML = fenceHtml +
    `<div class="org-loose" data-fence=""><div class="org-fence-title"><span>桌面散落 (${loose.length})</span></div>
     <div class="org-icons">${loose.map(({ icon, i }) =>
       `<div class="org-icon${icon.system ? " system" : ""}" draggable="${!icon.system}" data-i="${i}">${orgTile(icon.name, icon.system)}<span>${icon.name}</span></div>`).join("")}</div></div>`;
}
renderOrganizer();
$("#orgStage").addEventListener("click", (e) => {
  const title = e.target.closest("[data-collapse]");
  if (!title) return;
  const id = title.dataset.collapse;
  orgCollapsed.has(id) ? orgCollapsed.delete(id) : orgCollapsed.add(id);
  renderOrganizer();
});
$("#orgStage").addEventListener("dblclick", (e) => {
  if (!e.target.closest(".org-icon"))
    $("#orgStage").classList.toggle("icons-hidden"); // fences only, taskbar untouched
});
let orgDrag = null;
$("#orgStage").addEventListener("dragstart", (e) => {
  orgDrag = e.target.closest(".org-icon")?.dataset.i ?? null;
});
$("#orgStage").addEventListener("dragover", (e) => e.preventDefault());
$("#orgStage").addEventListener("drop", (e) => {
  e.preventDefault();
  const zone = e.target.closest("[data-fence]");
  if (orgDrag === null || !zone) return;
  const icon = orgIcons[+orgDrag];
  if (!icon.system) icon.fence = zone.dataset.fence || null;
  orgDrag = null;
  renderOrganizer();
});
$("#orgPreview").addEventListener("click", () => {
  const taken = orgIcons.filter((i) => i.fence).map((i) => i.name.toLowerCase());
  orgPlan = [];
  orgIcons.forEach((icon, i) => {
    if (icon.system || icon.fence) return; // skipped, like core PlanOrganize
    const target = orgClassify(icon.name);
    let name = icon.name, n = 2;
    while (taken.includes(name.toLowerCase())) {
      const dot = icon.name.lastIndexOf(".");
      name = icon.name.slice(0, dot) + ` (${n++})` + icon.name.slice(dot);
    }
    taken.push(name.toLowerCase());
    orgPlan.push({ i, target, name });
  });
  $("#orgPlan").innerHTML = orgPlan.length
    ? "<strong>整理计划（预览，未移动任何文件）：</strong><ul>" + orgPlan.map((step) =>
        `<li><code>桌面\\${orgIcons[step.i].name}</code> → <code>桌面\\${ORG_CATEGORIES[step.target]}\\${step.name}</code></li>`).join("") +
      "</ul><span class=\"hint\">回收站为系统图标，已跳过。</span>"
    : "<span class=\"hint\">桌面已整理完毕，无需移动。</span>";
  $("#orgApply").disabled = !orgPlan.length;
});
$("#orgApply").addEventListener("click", () => {
  if (!orgPlan) return;
  orgUndoState = JSON.stringify(orgIcons); // undo record before moving
  orgPlan.forEach((step) => {
    orgIcons[step.i].name = step.name;
    orgIcons[step.i].fence = step.target;
  });
  orgPlan = null;
  $("#orgApply").disabled = true;
  $("#orgUndo").disabled = false;
  $("#orgPlan").innerHTML = "<span class=\"hint\">已执行整理，可点「撤销整理」还原。</span>";
  renderOrganizer();
});
$("#orgUndo").addEventListener("click", () => {
  if (!orgUndoState) return;
  orgIcons = JSON.parse(orgUndoState);
  orgUndoState = null;
  $("#orgUndo").disabled = true;
  $("#orgPlan").innerHTML = "<span class=\"hint\">已撤销，桌面恢复整理前状态。</span>";
  renderOrganizer();
});

// Local store (batch 6): offline catalog demo mirroring store/catalog.json
// and core pack_manager search/filter. Ratings/downloads are sample data.
const STORE = [
  { id: "com.deskbrain.carbon-lime", name: "碳黑青柠主题", author: "DeskBrain", type: "theme", typeLabel: "主题", category: "精选包", tags: ["深色", "青柠"], rating: 4.8, downloads: 8200, size: "1.8 KB", desc: "深色碳黑底 + 青柠强调色，DeskBrain 标志性配色。", color: "linear-gradient(140deg,#111827,#3f6212)", permissions: [] },
  { id: "com.deskbrain.aurora-walls", name: "极光壁纸包", author: "DeskBrain", type: "wallpaper", typeLabel: "壁纸", category: "精选包", tags: ["极光", "自然"], rating: 4.9, downloads: 9100, size: "46 KB", desc: "4 张极光风格 SVG 壁纸（1920×1080）。", color: "linear-gradient(140deg,#0f766e,#312e81)", permissions: [] },
  { id: "com.deskbrain.essential-icons", name: "常用图标包", author: "DeskBrain", type: "icons", typeLabel: "图标", category: "精选包", tags: ["描边", "常用"], rating: 4.6, downloads: 5400, size: "7.8 KB", desc: "12 个统一描边风格常用图标。", color: "linear-gradient(140deg,#1e293b,#7c5cff)", permissions: [] },
  { id: "com.deskbrain.glass-skins", name: "玻璃组件皮肤包", author: "DeskBrain", type: "widget-skin", typeLabel: "组件皮肤", category: "精选包", tags: ["玻璃", "极光"], rating: 4.7, downloads: 4300, size: "2.9 KB", desc: "极光、糖果、赛博网格 3 套组件皮肤。", color: "linear-gradient(140deg,#164e63,#be185d)", permissions: [] },
  { id: "com.deskbrain.living-sky", name: "活天空动态壁纸包", author: "DeskBrain", type: "dynamic", typeLabel: "动态壁纸", category: "精选包", tags: ["极光", "樱花"], rating: 4.9, downloads: 7600, size: "21 KB", desc: "极光流动 + 樱花飘落 2 个动态场景。", color: "linear-gradient(140deg,#134e4a,#9d174d)", permissions: [] },
  { id: "com.deskbrain.desk-starter", name: "桌面入门综合包", author: "DeskBrain", type: "bundle", typeLabel: "综合包", category: "精选包", tags: ["主题", "壁纸", "组件"], rating: 4.8, downloads: 6800, size: "18 KB", desc: "主题 + 壁纸 + 图标 + 时钟组件，一包配齐。", color: "linear-gradient(140deg,#111827,#0f766e)", permissions: [] },
  { id: "com.deskbrain.clock", name: "时钟组件", author: "DeskBrain", type: "bundle", typeLabel: "综合包", category: "组件", tags: ["widget", "时钟"], rating: 4.7, downloads: 3900, size: "6 KB", desc: "内置组件插件，大字时钟与日期。", color: "linear-gradient(140deg,#334155,#0ea5e9)", permissions: [] },
  { id: "builtin.theme-deep-ocean", name: "深海主题", author: "DeskBrain", type: "theme", typeLabel: "主题", category: "主题", tags: ["深海", "蓝色"], rating: 4.5, downloads: 2100, size: "1.2 KB", desc: "内置主题，离线可用。", color: "linear-gradient(140deg,#071a2e,#38bdf8)", permissions: [] },
];
const STORE_FILTERS = [["", "全部"], ["theme", "主题"], ["wallpaper", "壁纸"],
  ["icons", "图标"], ["widget-skin", "组件皮肤"], ["dynamic", "动态壁纸"],
  ["bundle", "综合包"]];
let storeFilter = "";
const storeInstalled = new Set();
function renderStore() {
  const query = $("#storeSearch").value.trim().toLowerCase();
  $("#storeFilters").innerHTML = STORE_FILTERS.map(([value, label]) =>
    `<button class="store-filter${storeFilter === value ? " active" : ""}" data-filter="${value}">${label}</button>`).join("");
  const hits = STORE.filter((item) =>
    (!storeFilter || item.type === storeFilter) &&
    (!query || [item.name, item.author, item.desc, ...item.tags]
      .some((text) => text.toLowerCase().includes(query))));
  $("#storeGrid").innerHTML = hits.length ? hits.map((item) => `
    <article class="store-card" data-id="${item.id}">
      <div class="store-preview" style="background:${item.color}">${item.typeLabel}</div>
      <strong>${item.name}</strong>
      <span class="hint">${item.author} · ★ ${item.rating} · 下载 ${item.downloads}（示例）· ${item.size}</span>
      <span class="hint">${item.permissions.length ? "权限：" + item.permissions.join("、") : "零权限"}</span>
      <div class="store-actions">
        <button class="widget-add" data-detail="${item.id}">详情</button>
        <button class="widget-add" data-install="${item.id}">${storeInstalled.has(item.id) ? "卸载" : "安装"}</button>
      </div>
    </article>`).join("")
    : "<p class=\"hint\">没有匹配的条目。</p>";
}
$("#storeSearch").addEventListener("input", renderStore);
$("#storeFilters").addEventListener("click", (e) => {
  const btn = e.target.closest("[data-filter]");
  if (!btn) return;
  storeFilter = btn.dataset.filter;
  renderStore();
});
$("#storeGrid").addEventListener("click", (e) => {
  const detail = e.target.closest("[data-detail]");
  const install = e.target.closest("[data-install]");
  if (detail) {
    const item = STORE.find((x) => x.id === detail.dataset.detail);
    $("#storeDetail").innerHTML =
      `<strong>${item.name}</strong>（${item.id}）<p>${item.desc}</p>` +
      `<span class="hint">分类 ${item.category} · 标签 ${item.tags.join("、")} · ` +
      `${item.permissions.length ? "声明权限：" + item.permissions.join("、") : "零权限"} · 本地包，无服务器下载</span>`;
  }
  if (install) {
    const id = install.dataset.install;
    if (storeInstalled.has(id)) storeInstalled.delete(id);
    else storeInstalled.add(id);
    renderStore();
  }
});
renderStore();
// Import validation demo: same verdicts core pack_manager would give.
$("#importGood").addEventListener("click", () => {
  $("#importReport").innerHTML =
    "<strong>校验报告：碳黑青柠主题 v1.0.0</strong><ul>" +
    "<li>路径安全：2 个内容文件均为相对路径 ✓</li>" +
    "<li>SHA-256：全部匹配 ✓</li><li>权限：零权限 ✓</li>" +
    "<li>判定：首次安装 → 已安装到 packs/com.deskbrain.carbon-lime（演示）</li></ul>";
});
$("#importEvil").addEventListener("click", () => {
  $("#importReport").innerHTML =
    "<strong>校验报告：evil.dbpack</strong><ul>" +
    "<li>拒绝：不安全的内容路径: ../evil.txt</li>" +
    "<li>拒绝：不安全的内容路径: C:/Windows/evil.dll</li>" +
    "<li>判定：整包拒绝，未写入任何文件</li></ul>";
});
$("#exportTheme").addEventListener("click", () => {
  $("#importReport").innerHTML =
    "<span class=\"hint\">已导出当前主题为 carbon-lime-theme.dbpack（演示）；" +
    "正式版由 pack_import 写出 stored zip，可用 tools/pack_tool.py verify 校验。</span>";
});

// Settings center (batch 8): grouped catalog mirroring core/settings v4
// (same keys/groups/types/ranges; core validates, this renders), search
// filter, profile switching with real theme/Dock/island effects, and
// backup export/import/restore-point demos mirroring core/backup
// verdicts. No account, no server: backup is a local file, sync points
// at the user's own sync-drive folder.
const SETTING_GROUPS = [
  ["appearance", "外观"], ["dock", "Dock"], ["island", "灵动岛"],
  ["widgets", "组件"], ["wallpaper", "壁纸"], ["organizer", "桌面整理"],
  ["media", "媒体"], ["hotkeys", "热键"], ["performance", "性能"],
  ["accessibility", "无障碍"], ["backup", "备份与同步"],
];
// [key, group, label, type, min/max or choices]
const SETTING_CATALOG = [
  ["themeId", "appearance", "主题", "s"], ["accentColor", "appearance", "强调色", "s"],
  ["darkMode", "appearance", "深色模式", "e", ["auto", "light", "dark"]],
  ["uiScalePercent", "appearance", "界面缩放 %", "i", [80, 150]],
  ["cornerRadius", "appearance", "圆角半径", "i", [0, 32]],
  ["glassOpacity", "appearance", "玻璃不透明度 %", "i", [20, 100]],
  ["fontSize", "appearance", "字体大小", "i", [11, 20]],
  ["dockEdge", "dock", "Dock 位置", "e", ["bottom", "left", "right"]],
  ["dockIconSize", "dock", "图标大小", "i", [32, 96]],
  ["dockShowRunning", "dock", "显示运行区（已打开程序）", "b"],
  ["dockMagnification", "dock", "放大镜效果", "b"],
  ["dockAutoHide", "dock", "Dock 自动隐藏", "b"],
  ["dockOpacity", "dock", "Dock 不透明度 %", "i", [20, 100]],
  ["taskbarAutoHide", "dock", "任务栏自动隐藏（原生边缘唤出）", "b"],
  ["dynamicIsland", "island", "启用灵动岛", "b"],
  ["islandPosition", "island", "灵动岛位置", "e", ["top-center", "top-left", "top-right"]],
  ["islandAutoCollapseSec", "island", "自动收起秒数", "i", [2, 30]],
  ["islandShowMusic", "island", "音乐上岛", "b"],
  ["islandFullscreenHide", "island", "全屏时隐藏", "b"],
  ["widgetsEnabled", "widgets", "启用桌面组件", "b"],
  ["widgetGridSnap", "widgets", "拖拽网格吸附", "b"],
  ["widgetOpacity", "widgets", "组件不透明度 %", "i", [20, 100]],
  ["widgetScale", "widgets", "组件缩放 %", "i", [80, 150]],
  ["wallpaperId", "wallpaper", "壁纸", "s"],
  ["dynamicWallpaper", "wallpaper", "动态壁纸", "b"],
  ["dynamicFpsCap", "wallpaper", "动态壁纸帧率上限", "i", [15, 60]],
  ["wallpaperPauseFullscreen", "wallpaper", "全屏应用时暂停", "b"],
  ["wallpaperPauseBattery", "wallpaper", "电池供电时降帧", "b"],
  ["organizerEnabled", "organizer", "启用桌面分区", "b"],
  ["fenceOpacity", "organizer", "分区不透明度 %", "i", [0, 100]],
  ["fenceDoubleClickHide", "organizer", "双击隐藏图标（不藏任务栏）", "b"],
  ["organizerAutoClassify", "organizer", "新文件自动分类", "b"],
  ["mediaEnabled", "media", "启用媒体中心", "b"],
  ["mediaHotkeys", "media", "媒体键控制", "b"],
  ["mediaShowLyrics", "media", "显示歌词", "b"],
  ["volumeStepPercent", "media", "音量步进 %", "i", [1, 10]],
  ["hotkeyLaunchpad", "hotkeys", "启动台", "s"],
  ["hotkeyRescueTaskbar", "hotkeys", "找回任务栏", "s"],
  ["hotkeySettings", "hotkeys", "设置中心", "s"],
  ["hotkeyIsland", "hotkeys", "灵动岛展开/收起", "s"],
  ["autostart", "performance", "开机自启", "b"],
  ["performanceMode", "performance", "性能模式", "e", ["balanced", "performance", "battery"]],
  ["animationLevel", "performance", "动画等级", "e", ["full", "reduced", "off"]],
  ["fpsCap", "performance", "界面帧率上限", "i", [30, 144]],
  ["reduceMotion", "accessibility", "减少动态效果", "b"],
  ["highContrast", "accessibility", "高对比度", "b"],
  ["largeText", "accessibility", "大字体", "b"],
  ["focusHighlight", "accessibility", "焦点高亮", "b"],
  ["autoBackupEnabled", "backup", "自动备份", "b"],
  ["autoBackupKeep", "backup", "保留恢复点份数", "i", [1, 30]],
  ["autoBackupIntervalHours", "backup", "自动备份间隔（小时）", "i", [1, 168]],
  ["syncEnabled", "backup", "同步到本地文件夹", "b"],
  ["syncFolder", "backup", "同步文件夹", "s"],
];
const SETTINGS_DEFAULTS = { ...SETTINGS_STATE };
let settingsGroup = "appearance";
const PROFILES = [
  { id: "daily", name: "日常", theme: 0, overrides: {} },
  { id: "work", name: "工作", theme: 5,
    overrides: { themeId: "graphite-gold", animationLevel: "reduced", mediaShowLyrics: false } },
  { id: "game", name: "游戏", theme: 2,
    overrides: { themeId: "neon-night", performanceMode: "performance", fpsCap: 144,
                 widgetsEnabled: false, islandShowMusic: false, dockIconSize: 44 } },
  { id: "minimal", name: "极简", theme: 6,
    overrides: { themeId: "paper-light", darkMode: "light", dockShowRunning: false,
                 dockMagnification: false, widgetsEnabled: false,
                 organizerEnabled: false, dynamicIsland: false,
                 animationLevel: "off", reduceMotion: true } },
];
let activeProfile = "daily";
const profileStates = {};
for (const p of PROFILES)
  profileStates[p.id] = { ...SETTINGS_DEFAULTS, ...p.overrides };

function applySettingsEffects() {
  const s = SETTINGS_STATE;
  document.documentElement.dataset.theme =
    s.darkMode === "light" ? "light" : "dark";
  document.documentElement.style.setProperty("--icon-size", s.dockIconSize + "px");
  document.documentElement.style.setProperty("--db-accent", s.accentColor);
  document.documentElement.style.setProperty("--db-radius", s.cornerRadius + "px");
  document.body.style.fontSize = s.fontSize + "px";
  $("#island").style.display = s.dynamicIsland ? "" : "none";
  renderDock();
}
function renderProfiles() {
  $("#profileBar").innerHTML = "<span class=\"hint\">方案</span>" +
    PROFILES.map((p) =>
      `<button class="island-btn${p.id === activeProfile ? " active" : ""}" ` +
      `data-profile="${p.id}">${p.name}</button>`).join("") +
    "<span class=\"hint\">切换真实改变主题/Dock/灵动岛；改动存回原方案</span>";
}
function renderSettingsGroups() {
  $("#settingsGroups").innerHTML = SETTING_GROUPS.map(([id, label]) =>
    `<button data-group="${id}" class="${id === settingsGroup ? "active" : ""}">${label}</button>`).join("");
}
function settingControl([key, , , type, extra]) {
  const value = SETTINGS_STATE[key];
  if (type === "b")
    return `<input type="checkbox" data-key="${key}" ${value ? "checked" : ""}>`;
  if (type === "e")
    return `<select data-key="${key}">` + extra.map((choice) =>
      `<option ${choice === value ? "selected" : ""}>${choice}</option>`).join("") + "</select>";
  if (type === "i")
    return `<span class="setting-range"><input type="range" data-key="${key}" ` +
      `min="${extra[0]}" max="${extra[1]}" value="${value}">` +
      `<span>${value}</span></span>`;
  return `<input type="text" data-key="${key}" value="${value}" size="16">`;
}
function renderSettingsItems() {
  const query = $("#settingsSearch").value.trim().toLowerCase();
  const groupLabel = Object.fromEntries(SETTING_GROUPS);
  const visible = SETTING_CATALOG.filter(([key, group, label]) =>
    query
      ? key.toLowerCase().includes(query) || label.includes(query) ||
        group.includes(query) || groupLabel[group].includes(query)
      : group === settingsGroup);
  $("#settingsItems").innerHTML = visible.map((item) =>
    `<label class="setting"><span>${query ? groupLabel[item[1]] + " · " : ""}${item[2]}` +
    `<span class="hint"> ${item[0]}</span></span>${settingControl(item)}</label>`).join("") ||
    "<p class=\"hint\">没有匹配的设置</p>";
}
function renderSettingsCenter() {
  renderProfiles(); renderSettingsGroups(); renderSettingsItems();
}
$("#profileBar").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-profile]");
  if (!btn || btn.dataset.profile === activeProfile) return;
  profileStates[activeProfile] = { ...SETTINGS_STATE }; // save outgoing
  activeProfile = btn.dataset.profile;
  Object.assign(SETTINGS_STATE, profileStates[activeProfile]);
  const profile = PROFILES.find((p) => p.id === activeProfile);
  const [, accent, accent2] = THEMES[profile.theme];
  SETTINGS_STATE.accentColor = accent;
  document.documentElement.style.setProperty("--db-accent-2", accent2);
  applySettingsEffects();
  renderSettingsCenter();
});
$("#settingsGroups").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-group]");
  if (!btn) return;
  settingsGroup = btn.dataset.group;
  $("#settingsSearch").value = "";
  renderSettingsGroups(); renderSettingsItems();
});
$("#settingsSearch").addEventListener("input", renderSettingsItems);
$("#settingsItems").addEventListener("change", (e) => {
  const el = e.target.closest("[data-key]");
  if (!el) return;
  const key = el.dataset.key;
  const item = SETTING_CATALOG.find((entry) => entry[0] === key);
  if (item[3] === "b") SETTINGS_STATE[key] = el.checked;
  else if (item[3] === "i") SETTINGS_STATE[key] = +el.value;
  else SETTINGS_STATE[key] = el.value;
  applySettingsEffects();
  if (item[3] === "i") renderSettingsItems(); // refresh the value label
});
$("#settingsReset").addEventListener("click", () => {
  Object.assign(SETTINGS_STATE, SETTINGS_DEFAULTS);
  profileStates[activeProfile] = { ...SETTINGS_STATE };
  applySettingsEffects();
  renderSettingsCenter();
  $("#backupReport").innerHTML =
    "<span class=\"hint\">全部设置已恢复默认（固定应用保留，演示）。</span>";
});
// Backup demos: same verdicts core/backup would give.
const restorePoints = [];
$("#backupExport").addEventListener("click", () => {
  const manifest = {
    formatVersion: 1, appVersion: "0.8.0",
    createdAt: Math.floor(Date.now() / 1000), deviceName: "prototype",
    restorePoint: false,
    items: ["settings", "layouts", "pack-list", "plugin-list", "profiles"],
    entries: [
      { path: "settings.json", sha256: "(演示哈希)", bytes: 1234 },
      { path: "profiles.json", sha256: "(演示哈希)", bytes: 2400 },
      { path: "layouts/widgets.json", sha256: "(演示哈希)", bytes: 800 },
    ],
    settings: { version: 4, ...SETTINGS_STATE },
  };
  const blob = new Blob([JSON.stringify(manifest, null, 2)],
                        { type: "application/json" });
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = "deskbrain-backup-demo.dbbackup.json";
  link.click();
  URL.revokeObjectURL(link.href);
  $("#backupReport").innerHTML =
    "<strong>导出报告（演示）</strong><ul>" +
    "<li>包含 settings/layouts/pack-list/plugin-list/profiles，共 3 个文件</li>" +
    "<li>凭据类文件（password/token/…）不进入备份 ✓</li>" +
    "<li>正式版写出 .dbbackup（stored zip + SHA-256 清单），此处下载清单 JSON 演示</li></ul>";
});
$("#backupImport").addEventListener("click", () => {
  const policy = $("#backupPolicy").value;
  const rows = {
    merge: ["settings.json：合并（备份值优先，固定应用保留）",
            "profiles.json：合并（本地方案保留）",
            "layouts/widgets.json：不可合并 → 保留 .from-backup 副本"],
    overwrite: ["settings.json：覆盖", "profiles.json：覆盖",
                "layouts/widgets.json：覆盖"],
    skip: ["settings.json：跳过冲突，保留现有", "profiles.json：跳过冲突",
           "layouts/widgets.json：跳过冲突"],
  }[policy];
  $("#backupReport").innerHTML =
    "<strong>导入校验报告（演示）</strong><ul>" +
    "<li>格式 v1 / 应用 0.8.0，路径安全与 SHA-256 全部通过 ✓</li>" +
    rows.map((row) => `<li>${row}</li>`).join("") + "</ul>";
});
$("#backupRestorePoint").addEventListener("click", () => {
  restorePoints.unshift(new Date().toLocaleTimeString("zh-CN"));
  const keep = SETTINGS_STATE.autoBackupKeep;
  const pruned = Math.max(0, restorePoints.length - keep);
  restorePoints.length = Math.min(restorePoints.length, keep);
  $("#backupReport").innerHTML =
    `<span class="hint">恢复点已创建（演示）。现有 ${restorePoints.length} 份` +
    `（${restorePoints.join("、")}），保留上限 ${keep} 份` +
    (pruned ? `，已清理最旧 ${pruned} 份` : "") +
    "；手动导出的备份永不自动删除。</span>";
});
renderSettingsCenter();
applySettingsEffects();
