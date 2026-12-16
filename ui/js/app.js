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
  const showRunning = $("#setRunning").checked;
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
  if (!$("#setMagnify").checked) return;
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

// Settings wiring.
$("#setRunning").addEventListener("change", renderDock);
$("#setDark").addEventListener("change", (e) => {
  document.documentElement.dataset.theme = e.target.checked ? "dark" : "light";
});
$("#setIconSize").addEventListener("input", (e) => {
  document.documentElement.style.setProperty("--icon-size", e.target.value + "px");
});

// Music widget fake progress.
let playing = false, progress = 32;
$("#playBtn").addEventListener("click", () => {
  playing = !playing;
  $("#playBtn").textContent = playing ? "❚❚" : "▶";
});
setInterval(() => {
  if (!playing) return;
  progress = (progress + 1) % 100;
  $("#progressBar").style.width = progress + "%";
}, 500);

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
