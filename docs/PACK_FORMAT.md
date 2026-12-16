# DeskBrain 资源包格式（.dbpack）

离线优先：资源包是一个普通文件，可以拷给朋友、放进本地商店目录，
不需要任何服务器。主题、壁纸、图标、组件皮肤、光标、音效、动态壁纸
和综合包（bundle）共用同一格式，校验规则写死在 core `pack_manager`
并单测覆盖，`tools/pack_tool.py` 是参考实现。

## 容器

`.dbpack` 是 **zip 容器**，根目录必须有 `pack.json`，其余条目都是内容
文件。`pack_tool.py` 写出的是 **stored（不压缩）** 条目：资源本来就是
文本/SVG，体积可接受，且 Windows 导入器因此零第三方依赖即可解析；
校验工具同时接受 deflate 条目，但 Windows 导入器会明确拒绝不支持的
压缩方式（不会假装成功）。

## pack.json manifest

```json
{
  "id": "com.deskbrain.carbon-lime",
  "name": "碳黑青柠主题",
  "version": "1.0.0",
  "author": "DeskBrain",
  "type": "theme",
  "minDeskBrain": "0.6.0",
  "description": "深色碳黑底 + 青柠强调色",
  "preview": "preview.svg",
  "permissions": [],
  "contents": [
    {"path": "theme.json", "sha256": "<64 位小写 hex>", "bytes": 1234},
    {"path": "preview.svg", "sha256": "<64 位小写 hex>", "bytes": 567}
  ],
  "signature": ""
}
```

| 字段 | 规则 |
| --- | --- |
| `id` | 反域名标识，与插件 id 同规则（如 `com.example.my-theme`） |
| `name` / `author` | 非空，安装与商店列表展示 |
| `version` | semver `x.y.z`，升级/降级判定依据 |
| `type` | `theme` \| `wallpaper` \| `icons` \| `widget-skin` \| `cursor` \| `sound` \| `dynamic` \| `bundle` |
| `minDeskBrain` | semver，宿主版本不足时拒绝安装并说明 |
| `preview` | 可选，必须是 `contents` 里的一个路径（预览图引用） |
| `permissions` | 仅 `bundle`（可内嵌组件插件）可声明，取值与插件权限一致：`network` / `storage` / `system-info` / `media-control`，默认零权限，安装前逐项展示 |
| `contents` | 内容清单：相对路径 + sha256 + 字节数，打包工具自动生成 |
| `signature` | 签名占位：哈希校验必做；签名可选携带，当前版本不做密码学验证，未来接入后在此字段放分离签名 |

源目录里的 `pack.json` 可以省略 `contents`，`pack_tool.py pack`
会扫描目录、计算哈希并生成最终清单。

## 导入安全规则（全部拒绝即整包拒绝）

1. **路径安全**：内容路径必须是普通相对路径。拒绝绝对路径、盘符
   （`C:/...`）、反斜杠、`..` / `.` 组件、空组件——杜绝 zip-slip
   写出安装目录之外。
2. **符号链接**：zip 条目被标记为 Unix 符号链接时整包拒绝。
3. **大小上限**：默认最多 2000 个文件、单文件 64 MiB、总计 256 MiB
   （core `pack_manager::Limits`）。
4. **哈希校验必做**：解压后逐文件算 SHA-256 与清单比对；缺失、清单外
   文件、哈希不匹配都拒绝安装。
5. **权限展示**：bundle 声明的组件权限在安装确认前逐项展示，运行时
   仍由插件权限门禁逐条判定（见 `docs/PLUGIN_SDK.md`）。
6. **冲突判定**：同 id 更高版本 = 升级；同版本同内容 = 幂等重装；
   同版本不同内容 = 冲突拒绝（防静默篡改）；更低版本默认拒绝降级，
   用户显式确认才允许。

## 安装布局

```
%APPDATA%/DeskBrain/packs/
  registry.json          # 已安装注册表（core InstalledRegistry 序列化）
  <pack-id>/             # 每个包一个目录，内容原样展开 + pack.json
```

安装先解压到同目录下的暂存区、校验通过后再整体换入，失败不留半成品；
卸载删除该包目录并更新注册表，不动其他包与用户设置。导出当前主题
即把当前主题 JSON + 预览图打成一个 theme 型 `.dbpack`。

## 本地商店

`store/catalog.json` 是**本地目录**（精选内置 237 项资源与 12 个组件，
加 `store/packs/` 的示例包），不是在线商店：没有服务器、没有账号、
没有真实下载。目录里的评分/下载量是明确标注的示例数据
（`sampleData: true`）。条目模型与搜索/筛选/排序在 core
`pack_manager`（`StoreEntry` / `SearchStore` / `SortStore`）。

## 工具

```bash
python3 tools/pack_tool.py pack   store/packs/carbon-lime-theme out.dbpack
python3 tools/pack_tool.py verify out.dbpack     # 全量校验，输出报告
python3 tools/pack_tool.py list   out.dbpack     # 清单预览，不解压
python3 tools/pack_tool.py extract out.dbpack dir # 校验通过后安全解包
```
