# DeskBrain 架构

## 定位

- Windows 桌面美化应用重写版，自有品牌 **DeskBrain**，不使用原项目名称/图标。
- **离线优先**：无账号、无服务端、无在线目录；壁纸/图标/主题/皮肤全部本地打包。
- **系统覆盖**：Windows 10 22H2 与 Windows 11 全版本。只使用文档化 API，
  不依赖 Windows 11 25H2 的个性化材质接口。
- **已打开程序必须找得到**：Dock 运行区从第一天正确枚举——泛化解析
  ApplicationFrameHost（所有 UWP/商店应用，不只是设置）、保留空标题窗口、
  支持 UNC/扩展长度路径、最小化/挂起的 UWP 通过 AppUserModelID 缓存保留。

## 分层

```
ui/                  HTML/CSS/JS 设计系统与页面（Dock/启动台/设置/组件）
  │  只呈现 + 发意图；数据形状与 core 一致
core/                C++20 平台无关核心，Linux 可编译测试
  ├─ dock_model      固定区/运行区/窗口缩略图/分隔/去重/运行点
  ├─ launchpad       搜索排序（前缀>拼音首字母>子串>子序列）/最近使用
  ├─ theme           主题令牌解析、校验、CSS 变量导出
  ├─ resource_catalog 资源清单解析/校验（id 唯一、相对路径、sha256 形状）
  ├─ widget_layout   组件网格布局、碰撞检测、找空位、移动校验
  └─ settings        版本化设置（当前 v3）与显式迁移、钳制
platform/windows/    Win32 外壳（仅 Windows 构建，#ifdef _WIN32 保护）
  ├─ window_enumeration  窗口/运行应用枚举、UWP 解析、窗口激活
  ├─ dock_window         分层窗口 + GDI+ 玻璃绘制、放大镜、右键菜单
  ├─ launchpad_window    搜索 + 应用网格 + 键盘导航
  ├─ taskbar_guard       执行 core taskbar_policy：原生自动隐藏/找回/恢复
  ├─ app_services        显示器/DPI 枚举、设置持久化、开机自启
  └─ wallpaper_host / dynamic_island
apps/deskbrain/      WinMain 宿主：单实例、托盘、热键、设置窗口
resources/           离线资源包（壁纸/图标/主题/皮肤 + catalog.json）
tools/               资源生成器（固定种子，可复现）
tests/               core 单元测试（自写轻量断言框架，ctest 驱动）
```

## 边界规则

1. **core 不碰系统 API**：不 include windows.h，不读注册表，不枚举窗口。
   平台层把窗口/应用报告成 core 的数据结构（`ProgramWindow`/`RunningApp`），
   分组、去重、排序、布局决策全部在 core，因此 Linux 上可完整测试。
2. **平台层只报告与执行**：枚举、激活窗口、设壁纸、任务栏状态。
   不在平台层写业务规则，避免原项目那种逻辑散落各处、无法单测的问题。
3. **UI 只呈现**：主题令牌来自 core 主题模块（同一份 JSON），
   Dock/启动台数据形状与 core 模型一致，宿主通过桥接注入真实数据。
4. **资源是数据不是代码**：全部由生成脚本产出并写入 catalog（含 sha256），
   运行时只读清单；新增资源先改生成脚本或导入流程，不手改清单。

## 插件化组件（设计）

- 组件 = 清单（id、名称、尺寸范围、权限声明）+ Web 页面（HTML/CSS/JS）。
- 宿主按 `widget_layout` 网格排布，皮肤由 `widget-skins` 的 CSS 变量注入。
- 权限最小化：默认无文件/网络访问，系统数据（时间、媒体、通知）由宿主 API 提供。
- 第一批只交付布局引擎与皮肤格式，宿主与沙箱在路线图第 3 步。

## 主题引擎

- 主题 = 一组令牌（accent/background/surface/text/border/radius/blur/shadow…），
  定义在 `resources/themes/*.json`，core 负责解析/校验/导出 CSS 变量，
  UI 与组件皮肤共用同一套变量名（`--db-*` / `--widget-*`）。

## 设置与迁移

- 设置带显式版本号（当前 v3），`ParseAndMigrate` 逐级迁移旧版本，
  未知字段忽略、越界值钳制、非法枚举修复为默认值，永不因坏配置崩溃。

## 已知未完成

- Windows 外壳已做实但**未实机编译验证**：真实桌面行为（UWP 最小化、
  任务栏边缘唤出、多显示器、DPI、GDI+ 绘制）待 Windows 清单逐项确认。
- 任务栏透明、组件宿主、自动更新在路线图后续批次。

## 动态壁纸（第三批）

- 场景 = `resources/dynamic-wallpapers/*.html` 单文件 HTML+Canvas，
  元数据（风格/性能等级/推荐 fps）在 `manifest.json` 与 catalog 中。
- 播放策略是 core 纯函数（`dynamic_wallpaper`）：fps 上限、全屏/锁屏
  暂停、电池降帧、多显示器同步/独立/仅主屏、设备等级选择，单测覆盖。
- Windows 宿主把场景放到 WorkerW 图标层之下，WebView2 运行时探测优先，
  失败回退静态壁纸；2 秒轮询环境状态接 core 策略。未实机验证。

## 音乐与媒体中心（第七批）

- 数据源只有系统媒体会话（GlobalSystemMediaTransportControls，
  Win10 1809+）：QQ音乐/网易云/浏览器向系统发布的会话被 Windows
  宿主 `media_control` 读取，不接任何平台私有 API。
- 规则全在 core 纯函数：`media_session`（多会话选择、倍速推进、
  seek 钳制与能力门禁、音量步进、灵动岛/组件映射）、`lyrics`
  （LRC 解析与当前行定位）、`audio_visualizer`（频谱柱平滑/峰值），
  单测覆盖。
- Windows 宿主工作线程持有 WinRT apartment 与会话事件，UI 线程只读
  快照、下发传输命令；音量走 IAudioEndpointVolume；失败降级为
  无会话。媒体热键转发当前会话。未实机验证。

## 设置中心与备份同步（第八批）

- `settings` v4：一张分组目录表（11 组 53 项，类型/范围/选项/默认）
  是唯一事实源，Windows 设置中心窗口与 UI 原型都从它渲染，core
  负责校验/钳制/搜索/重置/热键冲突；v1→v4 迁移链保留。
- `backup` 纯逻辑：.dbbackup 清单校验（复用 pack 路径安全 + 哈希 +
  版本兼容 + 凭据类路径拒绝）、导出/导入计划（合并/覆盖/跳过）、
  恢复点保留、本地文件夹三方同步计划（冲突保留两份）。宿主
  `settings_window` 只做 zip 字节、SHA-256、文件对话框与窗口。
- `profiles`：方案 = 设置 + 布局 id，切换存回改动，场景规则
  （全屏/演示/省电/定时）只给建议、手动优先。无账号、无服务器，
  同步目标是用户自己的同步盘文件夹。未实机验证。
