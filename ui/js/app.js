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
function setIsland(kind) {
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
