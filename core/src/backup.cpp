#include "deskbrain/backup.h"
#include "deskbrain/pack_manager.h"
#include "deskbrain/plugin_registry.h"
#include <algorithm>
#include <cctype>
#include <cstdio>
#include <set>
namespace deskbrain::backup {
namespace {
std::string Lower(std::string value) {
    for (char& c : value)
        c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return value;
}
std::string Escape(const std::string& s) {
    std::string out;
    for (char c : s) {
        if (c == '"' || c == '\\') { out += '\\'; out += c; }
        else if (c == '\n') out += "\\n";
        else if (c == '\t') out += "\\t";
        else out += c;
    }
    return out;
}
std::optional<std::string> StringField(const std::string& json,
                                       const std::string& key,
                                       std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return std::nullopt;
    std::string out;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) {
            const char next = json[++i];
            out += next == 'n' ? '\n' : next == 't' ? '\t' : next;
            continue;
        }
        if (json[i] == '"') return out;
        out += json[i];
    }
    return std::nullopt;
}
std::int64_t IntField(const std::string& json, const std::string& key,
                      std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return 0;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return 0;
    try { return std::stoll(json.substr(pos + 1)); } catch (...) { return 0; }
}
bool BoolField(const std::string& json, const std::string& key,
               std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return false;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return false;
    const std::string rest = json.substr(pos + 1, 16);
    return rest.find("true") != std::string::npos &&
           rest.find("false") == std::string::npos;
}
bool StartsWith(const std::string& value, const std::string& prefix) {
    return value.rfind(prefix, 0) == 0;
}
bool IsMergeable(const std::string& path) {
    return path == "settings.json" || path == "profiles.json" ||
           StartsWith(path, "profiles/");
}
} // namespace

std::string ToString(ItemKind kind) {
    switch (kind) {
    case ItemKind::Settings: return "settings";
    case ItemKind::Layouts: return "layouts";
    case ItemKind::PackList: return "pack-list";
    case ItemKind::PluginList: return "plugin-list";
    case ItemKind::Profiles: return "profiles";
    }
    return "settings";
}
std::optional<ItemKind> ParseItemKind(const std::string& value) {
    if (value == "settings") return ItemKind::Settings;
    if (value == "layouts") return ItemKind::Layouts;
    if (value == "pack-list") return ItemKind::PackList;
    if (value == "plugin-list") return ItemKind::PluginList;
    if (value == "profiles") return ItemKind::Profiles;
    return std::nullopt;
}
std::string ItemRoot(ItemKind kind) {
    switch (kind) {
    case ItemKind::Settings: return "settings.json";
    case ItemKind::Layouts: return "layouts/";
    case ItemKind::PackList: return "manifests/packs.json";
    case ItemKind::PluginList: return "manifests/plugins.json";
    case ItemKind::Profiles: return "profiles.json";
    }
    return "settings.json";
}
bool IsSecretLikePath(const std::string& path) {
    const std::string lower = Lower(path);
    static const char* kNeedles[] = {"password", "passwd", "token",
                                     "credential", "secret", ".pem",
                                     ".key", "id_rsa", "private-key"};
    for (const char* needle : kNeedles)
        if (lower.find(needle) != std::string::npos) return true;
    return false;
}
std::vector<std::string> ValidateManifest(const BackupManifest& manifest,
                                          const std::string& hostAppVersion,
                                          const Limits& limits) {
    std::vector<std::string> problems;
    if (manifest.formatVersion < 1 ||
        manifest.formatVersion > kBackupFormatVersion)
        problems.push_back("备份格式版本不受支持: " +
                           std::to_string(manifest.formatVersion));
    const auto app = plugins::ParseVersion(manifest.appVersion);
    const auto host = plugins::ParseVersion(hostAppVersion);
    if (!app) problems.push_back("备份缺少有效的应用版本");
    else if (host && plugins::CompareVersion(*app, *host) > 0)
        problems.push_back("备份来自更新版本的 DeskBrain (" +
                           manifest.appVersion + " > " + hostAppVersion +
                           ")，请先升级再恢复");
    if (manifest.createdAt <= 0) problems.push_back("备份缺少创建时间");
    if (manifest.items.empty()) problems.push_back("备份未声明包含项");
    if (manifest.entries.empty()) problems.push_back("备份内容为空");
    if (manifest.entries.size() > limits.maxFiles)
        problems.push_back("备份文件数超过上限");
    std::set<std::string> seen;
    std::int64_t total = 0;
    for (const auto& entry : manifest.entries) {
        if (!packs::IsSafeContentPath(entry.path))
            problems.push_back("不安全的路径: " + entry.path);
        if (entry.isSymlink)
            problems.push_back("拒绝符号链接条目: " + entry.path);
        if (IsSecretLikePath(entry.path))
            problems.push_back("备份不应包含凭据类文件: " + entry.path);
        if (!packs::IsSha256Hex(entry.sha256))
            problems.push_back("缺少有效 sha256: " + entry.path);
        if (entry.bytes < 0 || entry.bytes > limits.maxFileBytes)
            problems.push_back("文件大小不合法: " + entry.path);
        if (!seen.insert(entry.path).second)
            problems.push_back("重复条目: " + entry.path);
        bool underDeclaredRoot = false;
        for (const auto kind : manifest.items) {
            const std::string root = ItemRoot(kind);
            if (entry.path == root ||
                (root.back() == '/' && StartsWith(entry.path, root)))
                underDeclaredRoot = true;
        }
        if (!underDeclaredRoot)
            problems.push_back("条目不在声明的包含项内: " + entry.path);
        total += entry.bytes;
    }
    if (total > limits.maxTotalBytes) problems.push_back("备份总大小超过上限");
    return problems;
}
std::string SerializeManifest(const BackupManifest& m) {
    std::string out = "{\n";
    out += "  \"formatVersion\": " + std::to_string(m.formatVersion) + ",\n";
    out += "  \"appVersion\": \"" + Escape(m.appVersion) + "\",\n";
    out += "  \"createdAt\": " + std::to_string(m.createdAt) + ",\n";
    out += "  \"deviceName\": \"" + Escape(m.deviceName) + "\",\n";
    out += std::string("  \"restorePoint\": ") +
           (m.restorePoint ? "true" : "false") + ",\n";
    out += "  \"items\": [";
    for (std::size_t i = 0; i < m.items.size(); ++i) {
        if (i) out += ", ";
        out += "\"" + ToString(m.items[i]) + "\"";
    }
    out += "],\n  \"entries\": [";
    for (std::size_t i = 0; i < m.entries.size(); ++i) {
        const auto& e = m.entries[i];
        if (i) out += ",";
        out += "\n    {\"path\": \"" + Escape(e.path) + "\", \"sha256\": \"" +
               e.sha256 + "\", \"bytes\": " + std::to_string(e.bytes) +
               ", \"symlink\": " + (e.isSymlink ? "true" : "false") + "}";
    }
    out += m.entries.empty() ? "],\n" : "\n  ],\n";
    out += "  \"note\": \"" + Escape(m.note) + "\"\n}\n";
    return out;
}
std::optional<BackupManifest> ParseManifest(const std::string& json) {
    if (json.find("\"formatVersion\"") == std::string::npos)
        return std::nullopt;
    BackupManifest m;
    m.formatVersion = static_cast<int>(IntField(json, "formatVersion"));
    m.appVersion = StringField(json, "appVersion").value_or("");
    m.createdAt = IntField(json, "createdAt");
    m.deviceName = StringField(json, "deviceName").value_or("");
    m.restorePoint = BoolField(json, "restorePoint");
    m.note = StringField(json, "note").value_or("");
    // items: string array
    if (const auto begin = json.find("\"items\""); begin != std::string::npos) {
        const auto open = json.find('[', begin);
        const auto close = json.find(']', begin);
        if (open != std::string::npos && close != std::string::npos) {
            std::size_t pos = open;
            while (true) {
                const auto q1 = json.find('"', pos);
                if (q1 == std::string::npos || q1 > close) break;
                const auto q2 = json.find('"', q1 + 1);
                if (q2 == std::string::npos || q2 > close) break;
                if (const auto kind =
                        ParseItemKind(json.substr(q1 + 1, q2 - q1 - 1)))
                    m.items.push_back(*kind);
                pos = q2 + 1;
            }
        }
    }
    // entries: array of flat objects, walked by brace matching
    if (const auto begin = json.find("\"entries\"");
        begin != std::string::npos) {
        std::size_t pos = json.find('[', begin);
        if (pos != std::string::npos) {
            while (true) {
                const auto open = json.find('{', pos);
                const auto closeBracket = json.find(']', pos);
                if (open == std::string::npos ||
                    (closeBracket != std::string::npos && closeBracket < open))
                    break;
                int depth = 0;
                std::size_t end = open;
                for (; end < json.size(); ++end) {
                    if (json[end] == '{') ++depth;
                    else if (json[end] == '}' && --depth == 0) break;
                }
                if (end >= json.size()) break;
                const std::string object = json.substr(open, end - open + 1);
                BackupEntry entry;
                entry.path = StringField(object, "path").value_or("");
                entry.sha256 = StringField(object, "sha256").value_or("");
                entry.bytes = IntField(object, "bytes");
                entry.isSymlink = BoolField(object, "symlink");
                m.entries.push_back(entry);
                pos = end + 1;
            }
        }
    }
    return m;
}
ExportPlan PlanExport(const Selection& selection,
                      const std::vector<SourceFile>& candidates,
                      const std::string& appVersion, std::int64_t createdAt,
                      const std::string& deviceName, bool restorePoint) {
    ExportPlan plan;
    plan.manifest.appVersion = appVersion;
    plan.manifest.createdAt = createdAt;
    plan.manifest.deviceName = deviceName;
    plan.manifest.restorePoint = restorePoint;
    const auto selected = [&](ItemKind kind) {
        switch (kind) {
        case ItemKind::Settings: return selection.settings;
        case ItemKind::Layouts: return selection.layouts;
        case ItemKind::PackList: return selection.packList;
        case ItemKind::PluginList: return selection.pluginList;
        case ItemKind::Profiles: return selection.profiles;
        }
        return false;
    };
    for (const auto kind : {ItemKind::Settings, ItemKind::Layouts,
                            ItemKind::PackList, ItemKind::PluginList,
                            ItemKind::Profiles})
        if (selected(kind)) plan.manifest.items.push_back(kind);
    std::set<std::string> seen;
    for (const auto& file : candidates) {
        if (!selected(file.kind)) continue;
        if (IsSecretLikePath(file.path)) {
            plan.problems.push_back("凭据类文件不进入备份: " + file.path);
            continue;
        }
        if (!packs::IsSafeContentPath(file.path) || file.isSymlink) {
            plan.problems.push_back("不安全的文件不进入备份: " + file.path);
            continue;
        }
        if (!seen.insert(file.path).second) continue; // de-duplicate
        plan.manifest.entries.push_back(
            {file.path, file.sha256, file.bytes, file.isSymlink});
    }
    std::sort(plan.manifest.entries.begin(), plan.manifest.entries.end(),
              [](const BackupEntry& a, const BackupEntry& b) {
                  return a.path < b.path;
              });
    const auto validation = ValidateManifest(plan.manifest, appVersion);
    plan.problems.insert(plan.problems.end(), validation.begin(),
                         validation.end());
    return plan;
}
std::vector<std::string> VerifyHashes(
    const BackupManifest& manifest,
    const std::map<std::string, std::string>& actualSha256ByPath) {
    std::vector<std::string> problems;
    std::set<std::string> declared;
    for (const auto& entry : manifest.entries) {
        declared.insert(entry.path);
        const auto found = actualSha256ByPath.find(entry.path);
        if (found == actualSha256ByPath.end())
            problems.push_back("备份缺少文件: " + entry.path);
        else if (found->second != entry.sha256)
            problems.push_back("哈希不匹配（文件已损坏或被改动）: " + entry.path);
    }
    for (const auto& [path, hash] : actualSha256ByPath)
        if (!declared.count(path))
            problems.push_back("备份含有清单外文件: " + path);
    return problems;
}
std::vector<ImportStep> PlanImport(
    const BackupManifest& manifest,
    const std::map<std::string, std::string>& existingSha256ByPath,
    ConflictPolicy policy) {
    std::vector<ImportStep> steps;
    for (const auto& entry : manifest.entries) {
        ImportStep step;
        step.path = entry.path;
        step.targetPath = entry.path;
        const auto existing = existingSha256ByPath.find(entry.path);
        if (existing == existingSha256ByPath.end()) {
            step.action = ImportAction::Write;
            step.reason = "新文件";
        } else if (existing->second == entry.sha256) {
            step.action = ImportAction::KeepExisting;
            step.reason = "内容相同，无需恢复";
        } else if (policy == ConflictPolicy::Overwrite) {
            step.action = ImportAction::Write;
            step.reason = "覆盖现有文件";
        } else if (policy == ConflictPolicy::Skip) {
            step.action = ImportAction::KeepExisting;
            step.reason = "跳过冲突，保留现有文件";
        } else if (IsMergeable(entry.path)) {
            step.action = ImportAction::Merge;
            step.reason = "合并设置（备份值优先，本地独有项保留）";
        } else {
            step.action = ImportAction::WriteConflictCopy;
            step.targetPath = entry.path + ".from-backup-" +
                              std::to_string(manifest.createdAt);
            step.reason = "不可合并，保留副本不覆盖";
        }
        steps.push_back(step);
    }
    return steps;
}
std::string BackupFileName(std::int64_t createdAtUnix, bool restorePoint) {
    // Civil-from-days conversion (Howard Hinnant's algorithm), UTC.
    const std::int64_t days = createdAtUnix / 86400;
    const std::int64_t secs = createdAtUnix % 86400;
    const std::int64_t z = days + 719468;
    const std::int64_t era = (z >= 0 ? z : z - 146096) / 146097;
    const unsigned doe = static_cast<unsigned>(z - era * 146097);
    const unsigned yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
    const std::int64_t year =
        static_cast<std::int64_t>(yoe) + era * 400;
    const unsigned doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    const unsigned mp = (5 * doy + 2) / 153;
    const unsigned day = doy - (153 * mp + 2) / 5 + 1;
    const unsigned month = mp + (mp < 10 ? 3 : -9);
    const std::int64_t fullYear = year + (month <= 2 ? 1 : 0);
    char buffer[64];
    std::snprintf(buffer, sizeof(buffer),
                  "deskbrain-%s-%04lld%02u%02u-%02lld%02lld%02lld.dbbackup",
                  restorePoint ? "restore" : "backup",
                  static_cast<long long>(fullYear), month, day,
                  static_cast<long long>(secs / 3600),
                  static_cast<long long>((secs % 3600) / 60),
                  static_cast<long long>(secs % 60));
    return buffer;
}
std::vector<BackupFile> PlanRetention(std::vector<BackupFile> files, int keep) {
    std::vector<BackupFile> points;
    for (const auto& file : files)
        if (file.restorePoint) points.push_back(file);
    std::sort(points.begin(), points.end(),
              [](const BackupFile& a, const BackupFile& b) {
                  if (a.createdAt != b.createdAt)
                      return a.createdAt > b.createdAt;
                  return a.path < b.path;
              });
    const std::size_t keepCount =
        static_cast<std::size_t>(std::max(keep, 1)); // newest always kept
    if (points.size() <= keepCount) return {};
    return std::vector<BackupFile>(points.begin() + keepCount, points.end());
}
std::vector<SyncStep> PlanSync(
    const std::map<std::string, SyncFileState>& local,
    const std::map<std::string, SyncFileState>& remote,
    const std::map<std::string, std::string>& lastSyncedSha256,
    const std::string& deviceName) {
    std::set<std::string> paths;
    for (const auto& [path, state] : local) paths.insert(path);
    for (const auto& [path, state] : remote) paths.insert(path);
    for (const auto& [path, hash] : lastSyncedSha256) paths.insert(path);
    std::vector<SyncStep> steps;
    for (const auto& path : paths) {
        const auto l = local.find(path);
        const auto r = remote.find(path);
        const auto base = lastSyncedSha256.find(path);
        const bool hasLocal = l != local.end();
        const bool hasRemote = r != remote.end();
        const bool localChanged =
            hasLocal && (base == lastSyncedSha256.end() ||
                         l->second.sha256 != base->second);
        const bool remoteChanged =
            hasRemote && (base == lastSyncedSha256.end() ||
                          r->second.sha256 != base->second);
        SyncStep step;
        step.path = path;
        if (hasLocal && hasRemote && l->second.sha256 == r->second.sha256) {
            step.action = SyncAction::InSync;
            step.reason = "两边一致";
        } else if (hasLocal && hasRemote && localChanged && remoteChanged) {
            step.action = SyncAction::ConflictKeepBoth;
            step.conflictCopyPath =
                path + ".conflict-" + (deviceName.empty() ? "device" : deviceName);
            step.reason = "两边都改过，保留两份不覆盖";
        } else if (!hasLocal && hasRemote) {
            if (base == lastSyncedSha256.end()) {
                step.action = SyncAction::Download;
                step.reason = "同步文件夹新增，拉回本地";
            } else if (remoteChanged) {
                step.action = SyncAction::KeepModified;
                step.reason = "本地删除但对方改过，保留改过的文件";
            } else {
                step.action = SyncAction::DeleteRemote;
                step.reason = "本地已删且对方未改，同步删除";
            }
        } else if (hasLocal && !hasRemote) {
            if (base == lastSyncedSha256.end()) {
                step.action = SyncAction::Upload;
                step.reason = "本地新增，写入同步文件夹";
            } else if (localChanged) {
                step.action = SyncAction::KeepModified;
                step.reason = "对方删除但本地改过，保留改过的文件";
            } else {
                step.action = SyncAction::DeleteLocal;
                step.reason = "对方已删且本地未改，同步删除";
            }
        } else if (hasLocal && localChanged) {
            step.action = SyncAction::Upload;
            step.reason = "本地已改，写入同步文件夹";
        } else if (hasRemote && remoteChanged) {
            step.action = SyncAction::Download;
            step.reason = "同步文件夹已改，拉回本地";
        } else {
            step.action = SyncAction::InSync;
            step.reason = "无变化";
        }
        steps.push_back(step);
    }
    return steps;
}
} // namespace deskbrain::backup
