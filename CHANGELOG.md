# 变更记录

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
