# DeskBrain 组件插件 SDK（0.4.0）

桌面组件是**插件包**：一个文件夹，宿主在沙箱里运行它的入口页面。
内置组件（`widgets/`）和第三方插件走同一套规范、同一套权限门禁，
没有后门。示例见 `examples/plugins/`（极简时钟、自定义计数器）。

## 插件包结构

```
my-widget/
  manifest.json   # 必填，见下
  index.html      # 入口（manifest.entry 指向，可改名但必须在包内）
  assets/         # 可选，图片/样式等静态资源
```

入口页面必须**自包含、离线可用**：不引用 CDN、不加载远程脚本。
跟随主题用 CSS 变量：`--db-accent`、`--db-accent-2`、
`--db-surface-glass`、`--db-text`、`--db-text-muted`、`--db-border`、
`--db-radius`（宿主注入，浏览器预览时用页面内默认值兜底）。

## manifest.json

```json
{
  "id": "com.example.my-clock",
  "name": "我的时钟",
  "version": "1.0.0",
  "author": "Example Dev",
  "entry": "index.html",
  "minDeskBrain": "0.4.0",
  "description": "一句话说明",
  "sizes": ["small", "medium"],
  "permissions": ["storage"]
}
```

| 字段 | 规则 |
| --- | --- |
| `id` | 反域名，至少三段，小写字母/数字/连字符，如 `com.example.clock`；全局唯一 |
| `name` / `author` | 必填，安装界面展示 |
| `version` / `minDeskBrain` | semver `x.y.z`；宿主版本低于 `minDeskBrain` 时拒绝安装 |
| `entry` | 包内相对路径，禁止 `..`、绝对路径、盘符 |
| `sizes` | 尺寸档位数组，至少一个：`small` 2×2、`medium` 4×2、`large` 4×4、`wide` 6×2（网格格） |
| `permissions` | 权限声明数组，可为空（零权限） |

校验逻辑在 core `plugin_registry`（单测覆盖），离线校验脚本：
`python3 tools/validate_plugins.py`。

## 权限模型：默认零权限

不声明任何权限时，插件只能读主题、公开设置和当前时间。
每项能力必须**逐项声明**，安装时向用户展示，运行时每条桥消息
再由宿主按 core 注册表判定，未声明直接拒绝：

| 权限 | 能力 | 桥方法 |
| --- | --- | --- |
| （无） | 主题、公开设置、当前时间 | `theme.get`、`settings.get`、`system.now` |
| `storage` | 按实例隔离的键值存储 | `storage.get`、`storage.set` |
| `network` | 宿主代发网络请求（无直连 socket） | `network.fetch` |
| `system-info` | CPU/内存/网络采样（宿主平滑后下发） | `system.info` |
| `media-control` | 系统媒体会话状态与控制 | `media.state`、`media.control` |

未知桥方法一律拒绝（新宿主 API 对旧插件 fail-closed）。
禁用插件后其全部桥调用立即失效；卸载同时移除其全部实例。

## 宿主 API（页面内 `window.deskBrain`）

```js
await deskBrain.theme.get()        // {dark, accent, ...} 只读
await deskBrain.settings.get()     // 公开设置只读快照
await deskBrain.system.now()       // 宿主时钟（毫秒）
await deskBrain.storage.get(key)   // 需 storage；按实例隔离
await deskBrain.storage.set(key, value)
await deskBrain.network.fetch(url) // 需 network；宿主代发，限速限大小
await deskBrain.system.info()      // 需 system-info
await deskBrain.media.state()      // 需 media-control
await deskBrain.media.control('toggle' | 'next' | 'previous')
deskBrain.on('theme', fn)          // 主题变化事件
deskBrain.on('visibility', fn)     // 组件可见性（省电暂停动画）
```

存储隔离：键由宿主改写为 `plugin-storage/<实例id>/<键>`，
同一插件的两个实例、不同插件之间互不可见（core 单测覆盖）。

## 沙箱规则

- 无 Node、无文件系统直达、无注册表/进程访问；页面只能通过桥拿数据。
- CSP：`default-src 'self' data:; script-src 'self' 'unsafe-inline'`，
  远程资源一律拦截；`network` 权限也只能走 `network.fetch` 代发。
- 桥消息校验：宿主校验来源窗口、方法白名单与权限（core
  `Registry::CanCallBridge`），参数大小与频率受限。
- 崩溃隔离：每个组件独立窗口/WebView，单个组件崩溃只重载它自己，
  不影响桌面、Dock 与其它组件。

## 打包与本地安装

1. 按上面结构写好文件夹，跑 `python3 tools/validate_plugins.py` 自检。
2. 本地安装：把文件夹放进 `%APPDATA%/DeskBrain/plugins/`，
   或在组件画廊里选择文件夹导入；安装界面先展示名称、作者与
   声明的全部权限，用户确认后才注册。
3. 更新：同 `id` 新 `version` 覆盖，实例布局与隔离存储保留；
   降级与同版本重复安装会被拒绝（注册表冲突判定）。
4. 卸载：画廊移除或删文件夹；实例与隔离存储一并清理。

> 状态：规范、core 注册表/权限门禁、12 个内置组件与 2 个示例插件
> 已交付并通过离线校验；Windows 组件宿主（分层窗口 + WebView2 +
> 桥门禁 + 拖拽吸附）为未实机验证实现，见 README 实机清单。
