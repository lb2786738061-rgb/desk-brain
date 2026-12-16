# 变更记录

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
