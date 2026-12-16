# 备份与同步（第八批）

DeskBrain 离线优先：**没有账号、没有服务器**。备份是一个你自己保管的
`.dbbackup` 文件；同步是把设置同步到一个你已经在用的同步盘文件夹
（OneDrive、坚果云、NAS 共享等），由那个同步盘负责搬运，DeskBrain
只负责判断「哪边改了、冲突怎么办」。

## .dbbackup 备份格式

`.dbbackup` 是 zip 容器（stored 条目，与 `.dbpack` 相同规则），根目录
放 `backup.json` 清单：

```json
{
  "formatVersion": 1,
  "appVersion": "0.8.0",
  "createdAt": 1797410940,
  "deviceName": "brain-pc",
  "restorePoint": false,
  "items": ["settings", "layouts", "pack-list", "plugin-list", "profiles"],
  "entries": [
    {"path": "settings.json", "sha256": "…", "bytes": 1234, "symlink": false}
  ],
  "note": ""
}
```

包含项与归档内路径一一对应，清单外的路径一律拒绝：

| 包含项 | 归档路径 | 本机来源 |
| --- | --- | --- |
| settings 设置 | `settings.json` | `%APPDATA%/DeskBrain/settings.json` |
| layouts 布局 | `layouts/**` | `%APPDATA%/DeskBrain/layouts/` |
| pack-list 资源包清单 | `manifests/packs.json` | `%APPDATA%/DeskBrain/packs/registry.json` |
| plugin-list 插件清单 | `manifests/plugins.json` | `%APPDATA%/DeskBrain/plugins.json` |
| profiles 方案 | `profiles.json` | `%APPDATA%/DeskBrain/profiles.json` |

注意只备份**清单**（装了哪些包/插件），不备份包本体：换机恢复后按
清单从本地商店/资源包重新安装即可，备份文件保持小巧。

## 导入校验（先校验，后写入）

恢复前 core `backup::ValidateManifest` + 哈希校验全部通过才写任何
文件，规则与资源包导入一致并额外加严：

- 路径安全：拒绝 `../`、绝对路径、盘符、反斜杠、符号链接条目
  （复用 `pack_manager::IsSafeContentPath`，防 zip-slip）；
- 每个文件 SHA-256 与清单比对，缺失/多余/不匹配整包拒绝；
- 格式版本比当前新、或备份来自更新版本的 DeskBrain，拒绝恢复并
  提示先升级（新版设置旧版可能读不懂）；
- 文件数/单文件/总大小上限（5000 / 64 MiB / 512 MiB）；
- **隐私边界**：路径看起来像凭据的文件（`password`、`token`、
  `credential`、`secret`、`.pem`、`.key`、`id_rsa` 等）导出时被
  排除并报告，导入时整包拒绝。备份里永远不该有密码和 token——
  DeskBrain 本身也不保存任何账号凭据。

## 冲突策略

恢复时与现有文件冲突（内容不同）三选一，设置中心导入时选择：

- **合并**（默认）：`settings.json` / `profiles.json` 按项合并，
  备份值优先、本地独有项（如固定应用、本地方案）保留；不可合并的
  文件保留为 `*.from-backup-<时间戳>` 副本，不覆盖。
- **覆盖**：备份内容直接替换现有文件。
- **跳过**：冲突文件保留现有版本，只恢复缺失文件。

内容相同的文件始终跳过。

## 自动备份与恢复点

设置中心「备份与同步」组可调：自动备份开关、间隔（小时）、保留
份数。恢复点写到 `%APPDATA%/DeskBrain/backups/`，文件名为
`deskbrain-restore-YYYYMMDD-HHMMSS.dbbackup`（UTC）。保留策略由
core `PlanRetention` 决定：只保留最新 N 份恢复点，**手动导出的
备份永不自动删除**，最新一份恢复点即使 N=0 也保留。

## 本地文件夹同步

在设置里开启同步并选择一个文件夹（建议指向 OneDrive/坚果云等
同步盘里的专用文件夹）。每次同步做三方比对：本地、同步文件夹、
上次同步时双方一致的哈希（存在本机 `sync-state.json`）。

- 只改了一边 → 传播到另一边；
- 两边都改了且内容不同 → **冲突保留两份**：本地版占正式名，
  对方版存为 `<文件>.conflict-<设备名>`，两边各一份，绝不静默
  覆盖；
- 一边删除、另一边没改 → 同步删除；
- 一边删除、另一边改过 → 保留改过的文件。

同步范围与备份相同（设置/方案/布局）。同步盘负责把文件夹搬到
另一台电脑，DeskBrain 不联网、不登录任何账号。

## 方案（profiles）

方案 = 一整套设置 + 组件/分区布局 id，内置日常/工作/游戏/极简
四套，可复制、重命名、删除（当前方案与内置方案不可删）。切换时
先把当前设置的改动存回原方案，再应用目标方案。场景规则可自动
切换（如全屏游戏 → 游戏方案、定时 → 工作方案），优先级
全屏 > 演示 > 省电 > 定时；手动切换永远优先，规则只是建议。
