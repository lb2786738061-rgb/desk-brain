# DeskBrain Go 外壳（当前交付形态）

不用装 Visual Studio、不用装 C++ 工具链。单个 `DeskBrain.exe`（约 2.9 MB），
双击就能跑，零安装、零运行时依赖。

## 为什么改 Go

C++ 版外壳需要 VS2022 + MSVC 才能编译，工具链几个 GB。Go 版在 Linux 上
交叉编译出单个 exe，用户侧什么都不用装。纯 Go 标准库 + `syscall` 调
Win32 API，零第三方依赖（`go.mod` 无任何 require）。

旧 C++ 代码（`core/`、`platform/windows/`、`apps/`）保留不动，作为归档参考；
可移植逻辑（任务栏策略、Dock 模型、窗口过滤）已在 Go 版 `model.go` 中
重新实现并带单元测试，规则与 C++ core 一致。

## 功能（第一版可运行外壳）

- **单实例**：重复双击不会开第二个。
- **托盘图标 + 菜单**：打开 DeskBrain 界面（`ui/index.html`）、找回任务栏、
  开机自启开关、退出。双击托盘图标打开界面。
- **全局热键**：`Ctrl+Alt+T` 找回任务栏；`Ctrl+Alt+L` 启动台占位窗口
  （完整启动台在 UI 原型里）。
- **底部 Dock**：分层窗口 + GDI 玻璃感圆角绘制；枚举已打开程序
  （含 UWP `ApplicationFrameHost` 解析到真实应用、过滤 cloaked/工具窗口）；
  真实程序图标（取不到时首字母磁贴）；运行指示点（前台为绿色）；
  悬停显示名称；点击激活、再点最小化；固定应用未运行时点击启动；
  右键菜单；1 秒刷新。
- **任务栏永不完全隐藏**：启动时确保任务栏可见；找回任务栏取消原生
  自动隐藏；退出时还原启动前的任务栏状态。策略里没有 FullyHidden，
  旧设置里的 `fully-hidden` 会被拒绝并修复为常显。
- **设置持久化**：`%APPDATA%/DeskBrain/settings.json`（开机自启、Dock
  开关、任务栏模式、固定应用列表），原子写入。
- **开机自启**：托盘菜单开关，写 HKCU Run 注册表项。

把 `DeskBrain.exe` 放在仓库根目录（与 `ui/` 文件夹同级），托盘菜单的
「打开 DeskBrain 界面」就能打开 UI 原型；单独拿 exe 也能跑 Dock/托盘/热键。

## 构建（开发者，一行命令）

在 Linux 上交叉编译 Windows exe（需要 Go 工具链）：

```bash
cd go-shell
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o DeskBrain.exe .
```

或直接 `./build.sh`。在 Windows 上装了 Go 也能同样构建。

测试与检查：

```bash
go test ./...                                   # 可移植逻辑（Linux 可跑）
GOOS=windows GOARCH=amd64 go vet ./...          # Windows 目标静态检查
```

## 未验证项（需实机确认）

本机无 Windows，以下均未实机验证：Dock 绘制与点击手感、UWP 应用
（商店/设置/计算器）枚举与图标、托盘菜单、热键冲突（被其他程序占用时
静默失败）、任务栏找回与退出还原、多显示器/DPI 下 Dock 定位、
SmartScreen 对未签名 exe 的提示（点「仍要运行」即可）。
