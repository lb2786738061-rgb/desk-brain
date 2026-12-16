# DeskBrain

Windows 桌面美化应用的**离线优先重写版**：Dock、启动台、桌面组件、主题引擎与本地资源包，自有品牌，不依赖任何服务端。

> 状态：第二批 Windows 外壳已做实（真实 Dock/启动台/托盘/热键/任务栏守卫 + 打包脚本）。Windows 代码尚未实机编译验证，见下方实机验证清单。

## 为什么重写

原项目（Lume Desktop 1.1.7 源码快照）功能很多，但有几个结构性问题，DeskBrain 从第一天就避开：

| 维度 | 原项目 | DeskBrain |
| --- | --- | --- |
| 系统支持 | 个性化材质仅 Windows 11 25H2+ | Windows 10 22H2 + Windows 11 全版本（只用文档化 API） |
| 服务端依赖 | 账号/壁纸目录/更新依赖未开源服务端 | 离线优先，零服务端，资源全部本地打包 |
| 已打开程序 | Dock 运行区曾漏显 UWP/空标题/UNC 程序；任务栏被完全隐藏后找不到已打开程序 | 窗口枚举泛化解析 UWP/空标题/UNC；**任务栏永不完全隐藏**（见下） |
| 品牌/许可 | AGPL-3.0 + 商标保留，改版需换名换图标 | 自有品牌 DeskBrain，MIT，资源全部自生成 |
| 资源量 | 壁纸/图标依赖在线目录 | 内置 36 壁纸 + 48 图标 + 12 主题 + 8 组件皮肤，全部可离线使用 |
| 架构 | 大型单体，平台与逻辑耦合 | C++20 平台无关 core（Linux 可测）+ Windows 外壳 + Web UI 分层 |
| 测试 | UI 测试曾 15 项失败、打包门禁缺失 | core 单元测试 ctest 全过，CI 从第一天存在 |

## 任务栏原则：永不藏没

原项目的问题之一是任务栏隐藏后找不到已打开程序。DeskBrain 把防线写进 core 策略模块并单测覆盖：

- 默认不自动隐藏任务栏；**Dock 启用不强制任务栏自动隐藏**。
- 用户显式开启自动隐藏时，也只用 Windows 原生 `ABS_AUTOHIDE`（鼠标到屏幕边缘必现），代码中不存在 FullyHidden 模式，`ShowWindow(SW_HIDE)` 藏任务栏被禁止，旧设置里的 `fully-hidden` 会被拒绝解析。
- **找回任务栏**：热键 `Ctrl+Alt+T`、托盘菜单、Dock 右键菜单、设置页按钮，一键恢复任务栏可见并取消自动隐藏。
- 退出时还原用户原任务栏状态；改动前写入 `%APPDATA%/DeskBrain/taskbar-recovery.json`，崩溃后下次启动自动恢复。

## Windows 外壳（第二批）

- `apps/deskbrain/main.cpp`：单实例、Per-Monitor DPI、托盘菜单、全局热键（`Ctrl+Alt+L` 启动台 / `Ctrl+Alt+T` 找回任务栏）、开机自启、设置窗口。
- Dock：真实 Win32 分层窗口 + GDI+ 玻璃绘制（选它因为零额外运行时依赖），运行点/分隔/放大镜，点击激活或最小化，右键固定/关闭/找回任务栏，1 秒定时刷新枚举。
- 启动台：搜索框 + 应用网格（开始菜单索引 + 固定 + 运行中），键盘导航，core 排序。
- 设置持久化 `%APPDATA%/DeskBrain/settings.json`；多显示器/DPI 定位纯函数在 core 并单测。
- 打包：`packaging/build-windows.ps1` 一键构建测试，`packaging/desk-brain.iss` Inno Setup 安装器。

### 实机验证清单（待 Windows 上执行）

1. `packaging/build-windows.ps1` 能否用 MSVC+Ninja 编出 `desk-brain.exe`，ctest 是否全过。
2. Dock 是否出现在正确显示器/边缘，图标、运行点、放大镜、点击激活/最小化、右键菜单是否正常；打开商店/设置/计算器等 UWP 后运行区是否出现、最小化不消失。
3. 任务栏：默认保持可见；开启自动隐藏后鼠标到边缘必现；`Ctrl+Alt+T` 能否一键找回；退出 DeskBrain 后任务栏恢复原状；强杀进程后重启能否自动恢复。
4. 启动台搜索/键盘导航/回车启动；托盘菜单；开机自启开关；多显示器与不同 DPI 下 Dock 定位。

## 快速开始

### 预览 UI 原型（任意系统）

直接用浏览器打开 `ui/index.html`：玻璃拟态桌面、灵动岛、组件、启动台搜索（支持拼音首字母）、壁纸/主题切换、Dock 运行指示点与放大镜效果，全部内置示例数据，无第三方依赖。

### 构建并测试 core（Linux / Windows）

```bash
cmake -S . -B build
cmake --build build
ctest --test-dir build --output-on-failure
```

### 重新生成资源包

```bash
python3 tools/generate_resources.py   # 固定种子，可复现；产出并校验 catalog.json
```

### Windows 外壳

`platform/windows/` + `apps/deskbrain/` 是真实 Win32 外壳（Dock/启动台/托盘/热键/任务栏守卫），仅在 Windows 构建。**尚未在真实 Windows 桌面编译验证**，清单见上。

## 资源说明

全部资源由 `tools/generate_resources.py` 程序化生成（固定种子），UTF-8 文本，可直接推送与再分发：

- `resources/wallpapers/`：36 张 SVG 壁纸（1920×1080，9 种风格：渐变网格、极光、几何山水、星空、流体、像素、等高线、霓虹、几何）
- `resources/icons/`：48 个统一描边风格 SVG 图标（应用/系统/文件类型）
- `resources/themes/`：12 个主题 JSON（深/浅/多彩），字段与 core 主题模块一致
- `resources/widget-skins/`：8 套组件皮肤 JSON（CSS 变量）
- `resources/catalog.json`：全部 104 项资源清单（id、类型、路径、风格、配色、sha256、字节数）

## 架构一览

见 [ARCHITECTURE.md](ARCHITECTURE.md)。一句话：`core/` 管逻辑（Dock 模型、启动台排序、主题、资源目录、组件布局、版本化设置），`platform/windows/` 只报告窗口与系统状态，`ui/` 只管呈现，`resources/` 是离线资源包。

## 路线图

1. 第一批：core + 测试、资源包、UI 原型、Windows 外壳骨架、CI、文档。✅
2. **第二批（本批）**：Windows 外壳做实（Dock/启动台/托盘/热键/任务栏守卫/设置持久化/打包脚本），待实机验证。
3. 桌面组件宿主与插件接口（时钟/天气/待办/音乐先行，第三方组件沙箱）。
4. 动态壁纸宿主（视频/网页壁纸，Win10/Win11 通用路径）、任务栏透明实机打磨。
5. 打包发布：自动更新（本地/自托管源）、资源包导入导出、资源继续扩充。

## 贡献与安全

见 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [SECURITY.md](SECURITY.md)。变更记录见 [CHANGELOG.md](CHANGELOG.md)。

## 许可

MIT，见 [LICENSE](LICENSE)。仓库内全部壁纸、图标、主题与皮肤均为程序化自生成，不含第三方素材。
