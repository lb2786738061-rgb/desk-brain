# 变更记录

## 0.7.0 — 第七批音乐 + 媒体中心（未发布，未实机验证）

- core 新增 media_session + 单测：系统媒体会话模型（来源应用、曲目/
  艺人/专辑、播放状态、倍速推进、seek 钳制与能力门禁）、多会话选择
  （正在播放优先、最近活跃、Closed 忽略）、控制能力标志、系统音量
  模型（步进/静音/百分比）、灵动岛音乐活动与音乐组件数据映射。
- core 新增 lyrics + 单测：LRC 解析（[mm:ss.xx]、多标签行、offset、
  ti/ar/al/by 元数据、逐字标签占位）、当前行二分定位、下一行预告与
  行内进度、翻译行按时间戳配对占位。
- core 新增 audio_visualizer + 单测：频谱柱重采样（平均/拉伸）、
  快攻慢衰平滑、峰值保持/衰减、暂停时回落，灵动岛波形与媒体中心
  可视化共用。
- Windows media_control：GlobalSystemMediaTransportControls
  （C++/WinRT，Win10 1809+）会话枚举与当前会话、元数据/时间线/
  播放状态读取、播放/暂停/上下首/seek 控制、会话变化事件、封面流
  读取占位（限 4 MiB）；系统音量 IAudioEndpointVolume。工作线程持有
  WinRT apartment，失败优雅降级为无会话。不接任何音乐平台私有 API。
- 媒体热键接现有 hotkey 体系（播放/暂停/上下首转发当前会话、音量
  步进/静音），托盘菜单新增播放/暂停；灵动岛 ShowMusic 接真实会话
  数据（core 映射），main 正式创建灵动岛窗口。未实机验证。
- UI 原型新增「媒体中心」页：封面占位渐变、曲目信息、进度拖动、
  播放控制、音量/静音、示例 LRC 歌词滚动、频谱 canvas、来源切换
  演示；与音乐组件、灵动岛演示共用同一份媒体状态。

## 0.6.0 — 第六批主题商店 + 资源导入（未发布，未实机验证）

- 资源包格式 docs/PACK_FORMAT.md：.dbpack 为 zip 容器 + pack.json
  manifest（id/名称/版本/作者/类型 theme|wallpaper|icons|widget-skin|
  cursor|sound|dynamic|bundle、内容清单与 sha256、最低版本、bundle
  组件权限复用插件权限模型、预览图引用）；哈希校验必做，签名为可选
  占位字段。
- core 新增 pack_manager + 单测：manifest 校验、内容路径安全（拒绝
  ../、绝对路径、盘符、反斜杠、符号链接条目、单文件/总大小/文件数
  上限）、哈希校验计划与比对、安装/升级/同版本冲突/降级判定、已安装
  注册表 JSON 序列化往返、商店目录条目与搜索/筛选/排序纯函数。
- tools/pack_tool.py：pack/verify/list/extract，stored 条目确定性打包；
  store/packs/ 6 个示例包（主题/壁纸/图标/皮肤/动态/综合 bundle）
  打包+校验+列表+解包往返通过，恶意路径包被拒。
- 本地商店 store/catalog.json（tools/build_store_catalog.py 可复现
  生成）：6 示例包 + 38 精选内置资源 + 12 组件，评分/下载量标注为
  示例数据，无服务器、无真实下载。
- Windows pack_import：文件对话框与拖放、stored zip 解析、BCrypt
  SHA-256、core 安全校验、暂存区安装到 %APPDATA%/DeskBrain/packs、
  注册表持久化、干净卸载、导出当前主题为 .dbpack；未实机验证。
- UI 原型新增「商店」页：目录卡片、分类筛选、搜索、详情预览、
  安装/卸载演示、导入校验报告演示（含恶意路径被拒）。

## 0.5.0 — 第五批灵动岛 + 桌面整理（未发布，未实机验证）

- core 新增 dynamic_island 活动状态机 + 单测：活动类型（音乐/计时器/
  下载/充电/通知/通话占位/系统状态）、优先级队列与抢占、迷你/紧凑/
  展开三态、自动收起、悬停展开、多活动次徽标、全屏隐藏（来电穿透）、
  顶部居中位置与 DPI 尺寸纯函数。
- Windows island_window：顶部分层胶囊、GDI+ 波形/进度环/图标文字、
  悬停展开、点击跳转、媒体会话占位/计时器/下载进度数据源接口；
  旧 dynamic_island.cpp 骨架转为弃用桩。
- core 新增 desktop_organizer + 单测：扩展名分类与自定义规则（包含/
  前缀/扩展名/通配符占位）、分区模型（标题/位置/折叠/透明度/排序）、
  一键整理只生成计划（冲突确定性改名、系统图标跳过）、撤销记录与
  布局快照 JSON 序列化/恢复。
- Windows desktop_scan（用户+公共桌面扫描、确认后执行移动、永不覆盖、
  撤销执行）与 fence_window（分区绘制、图标网格、拖拽进出、折叠、
  双击隐藏图标不藏任务栏）。
- UI 原型：灵动岛可切换活动演示（波形/进度环/通知自动收起/次徽标）、
  桌面整理演示页（模拟分类、拖拽、折叠、一键整理预览→执行→撤销）。

## 0.4.0 — 第四批组件插件系统（未发布，未实机验证）

- 插件规范 docs/PLUGIN_SDK.md：包结构、manifest 字段、宿主 API、
  零权限默认 + 逐项声明/安装展示/运行时门禁、沙箱与打包安装流程。
- core 新增 plugin_registry（manifest 校验、注册表冲突/禁用、权限与
  桥方法门禁、实例与 widget_layout 绑定、存储隔离键）与 widget_data
  （时钟/日历/农历占位接口、天气缓存过期、待办排序、倒计时、系统
  监控平滑、音乐会话）两模块 + 单测，ctest 11/11。
- 内置 12 个组件包与 2 个第三方示例插件（manifest + 自包含 HTML，
  跟随主题变量）；tools/validate_plugins.py 离线校验通过。
- Windows widget_host：每组件分层窗口、WebView2 探测与 GDI 回退、
  桥权限门禁、崩溃单组件重载；UI 原型新增组件画廊页。

## 0.3.0 — 第三批资源翻倍 + 动态壁纸（未发布，未实机验证）

- 资源翻倍至 237 项：壁纸 36→76（新增水彩/复古海报/赛博城市/森林雾/
  深海/沙漠/雪山/樱花/太空站/抽象雕塑 10 风格）、图标 48→97、主题
  12→24、组件皮肤 8→16；新增 4 套光标主题与 8 个 WebAudio 合成音效
  参数。生成脚本固定种子可复现，旧资源哈希保持不变。
- 动态壁纸：12 个自包含 HTML+Canvas 场景（极光/星空/雨滴/流体/等高线/
  霓虹/樱花/海洋/时钟星轨/像素雨/余烬/几何漂移），带性能等级与推荐
  fps 元数据；core 新增 dynamic_wallpaper 播放策略模块 + 单测（fps 上限、
  全屏/锁屏暂停、电池降帧、多显示器模式、设备等级选择）。
- Windows 壁纸宿主做实：WorkerW 图标层之下宿主、WebView2 运行时探测、
  失败回退静态壁纸、2 秒轮询全屏/电池/锁屏接 core 策略；UI 原型新增
  动态壁纸选择与预览（性能等级徽标）。

## 0.2.0 — 第二批 Windows 外壳做实（未发布，未实机验证）

- 任务栏永不藏没：core `taskbar_policy` 策略 + 单测（默认不隐藏、Dock
  不强制隐藏、只用原生 ABS_AUTOHIDE、拒绝 fully-hidden、找回任务栏、
  退出/崩溃恢复原状态）；Windows `TaskbarGuard` 落地并写恢复文件。
- 真实 Dock 窗口（分层窗口 + GDI+ 玻璃绘制、运行点/分隔/放大镜、
  点击激活/最小化、右键菜单）、启动台窗口（搜索+网格+键盘导航）、
  应用宿主（单实例/DPI/托盘/热键/开机自启/设置窗口）。
- 设置持久化 %APPDATA%/DeskBrain/settings.json；多显示器/DPI 布局
  纯函数进 core（display_layout）并单测。
- CMake Windows 构建 desk-brain.exe；Inno Setup 安装器脚本与
  build-windows.ps1 一键构建打包。

## 0.1.0 — 第一批基础（未发布）

- C++20 平台无关 core：Dock 模型、启动台搜索、主题引擎、资源目录、
  组件网格布局、版本化设置与迁移，附 ctest 单元测试。
- 离线资源包：36 张程序化 SVG 壁纸、48 个线框图标、12 个主题、
  8 套组件皮肤与带 sha256 的 catalog.json，生成脚本固定种子可复现。
- UI 原型：玻璃拟态桌面、灵动岛、组件、启动台（拼音首字母搜索）、
  壁纸/主题切换、Dock 运行点与放大镜，浏览器直接打开。
- Windows 外壳骨架：窗口枚举（含 UWP/ApplicationFrameHost 泛化解析、
  空标题、UNC）、Dock 窗口、任务栏、壁纸宿主、灵动岛；未实机验证。
- CI（Linux core 测试 + Windows 构建骨架）与项目文档。
