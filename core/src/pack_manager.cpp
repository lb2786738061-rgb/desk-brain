#include "deskbrain/pack_manager.h"
#include <algorithm>
#include <cctype>
#include <cstdio>
namespace deskbrain::packs {
namespace {
std::string Lower(std::string value) {
    for (char& c : value)
        c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return value;
}
bool ContainsCI(const std::string& haystack, const std::string& needle) {
    return Lower(haystack).find(Lower(needle)) != std::string::npos;
}
std::string JsonEscape(const std::string& value) {
    std::string out;
    for (char c : value) {
        if (c == '"' || c == '\\') { out += '\\'; out += c; }
        else if (c == '\n') out += "\\n";
        else out += c;
    }
    return out;
}
// Minimal extractors for our own registry JSON (same approach as theme.cpp).
std::optional<std::string> StringField(const std::string& json,
                                       const std::string& key,
                                       std::size_t from) {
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
            char next = json[++i];
            out += next == 'n' ? '\n' : next;
            continue;
        }
        if (json[i] == '"') return out;
        out += json[i];
    }
    return std::nullopt;
}
std::int64_t IntField(const std::string& json, const std::string& key,
                      std::size_t from) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return 0;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return 0;
    ++pos;
    while (pos < json.size() && (json[pos] == ' ' || json[pos] == '\t')) ++pos;
    bool negative = pos < json.size() && json[pos] == '-';
    if (negative) ++pos;
    std::int64_t value = 0;
    bool any = false;
    while (pos < json.size() && std::isdigit(static_cast<unsigned char>(json[pos]))) {
        value = value * 10 + (json[pos++] - '0');
        any = true;
    }
    return any ? (negative ? -value : value) : 0;
}
} // namespace

std::optional<PackType> ParsePackType(const std::string& value) {
    if (value == "theme") return PackType::Theme;
    if (value == "wallpaper") return PackType::Wallpaper;
    if (value == "icons") return PackType::Icons;
    if (value == "widget-skin") return PackType::WidgetSkin;
    if (value == "cursor") return PackType::Cursor;
    if (value == "sound") return PackType::Sound;
    if (value == "dynamic") return PackType::Dynamic;
    if (value == "bundle") return PackType::Bundle;
    return std::nullopt;
}
std::string ToString(PackType type) {
    switch (type) {
    case PackType::Theme: return "theme";
    case PackType::Wallpaper: return "wallpaper";
    case PackType::Icons: return "icons";
    case PackType::WidgetSkin: return "widget-skin";
    case PackType::Cursor: return "cursor";
    case PackType::Sound: return "sound";
    case PackType::Dynamic: return "dynamic";
    case PackType::Bundle: return "bundle";
    }
    return "theme";
}
std::string PackTypeLabel(PackType type) {
    switch (type) {
    case PackType::Theme: return "主题";
    case PackType::Wallpaper: return "壁纸";
    case PackType::Icons: return "图标";
    case PackType::WidgetSkin: return "组件皮肤";
    case PackType::Cursor: return "光标";
    case PackType::Sound: return "音效";
    case PackType::Dynamic: return "动态壁纸";
    case PackType::Bundle: return "综合包";
    }
    return "主题";
}

bool IsSafeContentPath(const std::string& path) {
    if (path.empty() || path.size() > 512) return false;
    if (path.front() == '/' || path.front() == '\\') return false;
    if (path.size() >= 2 && std::isalpha(static_cast<unsigned char>(path[0])) &&
        path[1] == ':')
        return false; // drive letter
    std::size_t begin = 0;
    while (begin <= path.size()) {
        const auto slash = path.find('/', begin);
        const std::string part = path.substr(
            begin, slash == std::string::npos ? std::string::npos
                                              : slash - begin);
        if (part.empty() || part == "." || part == "..") return false;
        if (part.find('\\') != std::string::npos ||
            part.find('\0') != std::string::npos ||
            part.find(':') != std::string::npos)
            return false;
        if (slash == std::string::npos) break;
        begin = slash + 1;
    }
    return true;
}
bool IsSha256Hex(const std::string& value) {
    if (value.size() != 64) return false;
    for (char c : value)
        if (!std::isdigit(static_cast<unsigned char>(c)) &&
            !(c >= 'a' && c <= 'f'))
            return false;
    return true;
}

std::vector<std::string> ValidateManifest(const PackManifest& manifest,
                                          const plugins::Version& hostVersion,
                                          const Limits& limits) {
    std::vector<std::string> problems;
    if (!plugins::IsValidPluginId(manifest.id))
        problems.push_back("id 不是合法的反域名标识: " + manifest.id);
    if (manifest.name.empty()) problems.push_back("name 不能为空");
    if (manifest.author.empty()) problems.push_back("author 不能为空");
    if (!plugins::ParseVersion(manifest.version))
        problems.push_back("version 不是 semver: " + manifest.version);
    const auto minimum = plugins::ParseVersion(manifest.minDeskBrain);
    if (!minimum)
        problems.push_back("minDeskBrain 不是 semver: " + manifest.minDeskBrain);
    else if (!plugins::VersionAtLeast(hostVersion, *minimum))
        problems.push_back("需要 DeskBrain >= " + manifest.minDeskBrain);
    if (!manifest.permissions.empty() && manifest.type != PackType::Bundle)
        problems.push_back("只有 bundle 包可以声明组件权限");
    if (manifest.contents.empty()) problems.push_back("contents 不能为空");
    if (manifest.contents.size() > limits.maxFiles)
        problems.push_back("文件数超过上限");
    std::int64_t total = 0;
    std::vector<std::string> seen;
    for (const auto& entry : manifest.contents) {
        if (!IsSafeContentPath(entry.path))
            problems.push_back("不安全的内容路径: " + entry.path);
        if (entry.path == "pack.json")
            problems.push_back("contents 不能包含 pack.json 本身");
        if (entry.isSymlink)
            problems.push_back("拒绝符号链接条目: " + entry.path);
        if (!IsSha256Hex(entry.sha256))
            problems.push_back("sha256 不合法: " + entry.path);
        if (entry.bytes < 0 || entry.bytes > limits.maxFileBytes)
            problems.push_back("单文件大小超限: " + entry.path);
        total += entry.bytes;
        if (std::find(seen.begin(), seen.end(), entry.path) != seen.end())
            problems.push_back("内容路径重复: " + entry.path);
        seen.push_back(entry.path);
    }
    if (total > limits.maxTotalBytes) problems.push_back("总大小超过上限");
    if (!manifest.preview.empty() &&
        std::find(seen.begin(), seen.end(), manifest.preview) == seen.end())
        problems.push_back("preview 不在 contents 中: " + manifest.preview);
    return problems;
}

std::string ContentDigest(const PackManifest& manifest) {
    std::vector<std::string> lines;
    for (const auto& entry : manifest.contents)
        lines.push_back(entry.path + ":" + entry.sha256);
    std::sort(lines.begin(), lines.end());
    std::uint64_t hash = 1469598103934665603ULL; // FNV-1a offset basis
    for (const auto& line : lines)
        for (char c : line + "\n") {
            hash ^= static_cast<unsigned char>(c);
            hash *= 1099511628211ULL;
        }
    char buffer[17];
    std::snprintf(buffer, sizeof(buffer), "%016llx",
                  static_cast<unsigned long long>(hash));
    return buffer;
}

std::vector<HashCheck> BuildHashPlan(const PackManifest& manifest) {
    std::vector<HashCheck> plan;
    for (const auto& entry : manifest.contents)
        plan.push_back({entry.path, entry.sha256, entry.bytes});
    std::sort(plan.begin(), plan.end(),
              [](const HashCheck& a, const HashCheck& b) {
                  return a.path < b.path;
              });
    return plan;
}
std::vector<std::string> VerifyHashes(
    const PackManifest& manifest,
    const std::map<std::string, std::string>& actualSha256ByPath) {
    std::vector<std::string> problems;
    for (const auto& check : BuildHashPlan(manifest)) {
        const auto it = actualSha256ByPath.find(check.path);
        if (it == actualSha256ByPath.end())
            problems.push_back("缺失文件: " + check.path);
        else if (Lower(it->second) != check.expectedSha256)
            problems.push_back("哈希不匹配: " + check.path);
    }
    for (const auto& [path, hash] : actualSha256ByPath) {
        (void)hash;
        const bool known = std::any_of(
            manifest.contents.begin(), manifest.contents.end(),
            [&](const ContentEntry& e) { return e.path == path; });
        if (!known && path != "pack.json")
            problems.push_back("清单外文件: " + path);
    }
    return problems;
}

InstallDecision DecideInstall(const PackManifest& manifest,
                              const std::optional<InstalledPack>& installed,
                              bool allowDowngrade) {
    if (!installed) return {InstallAction::FreshInstall, "首次安装"};
    const auto incoming = plugins::ParseVersion(manifest.version);
    const auto current = plugins::ParseVersion(installed->version);
    if (!incoming || !current)
        return {InstallAction::BlockedDowngrade, "版本号不合法，拒绝安装"};
    const int cmp = plugins::CompareVersion(*incoming, *current);
    if (cmp > 0) return {InstallAction::Upgrade, "升级到 " + manifest.version};
    if (cmp == 0) {
        if (ContentDigest(manifest) == installed->contentDigest)
            return {InstallAction::ReinstallSameVersion, "同版本同内容，幂等重装"};
        return {InstallAction::ConflictSameVersion,
                "同 id 同版本但内容不同，拒绝静默覆盖"};
    }
    if (allowDowngrade)
        return {InstallAction::Downgrade, "用户确认降级到 " + manifest.version};
    return {InstallAction::BlockedDowngrade,
            "已安装更新版本 " + installed->version + "，默认拒绝降级"};
}
InstalledPack ToInstalled(const PackManifest& manifest, std::int64_t nowUnix) {
    InstalledPack pack;
    pack.id = manifest.id;
    pack.name = manifest.name;
    pack.version = manifest.version;
    pack.type = manifest.type;
    pack.installedAt = nowUnix;
    for (const auto& entry : manifest.contents) pack.totalBytes += entry.bytes;
    pack.contentDigest = ContentDigest(manifest);
    return pack;
}

void InstalledRegistry::Add(const InstalledPack& pack) { packs_[pack.id] = pack; }
bool InstalledRegistry::Remove(const std::string& packId) {
    return packs_.erase(packId) > 0;
}
const InstalledPack* InstalledRegistry::Find(const std::string& packId) const {
    const auto it = packs_.find(packId);
    return it == packs_.end() ? nullptr : &it->second;
}
std::vector<InstalledPack> InstalledRegistry::List() const {
    std::vector<InstalledPack> out;
    for (const auto& [id, pack] : packs_) { (void)id; out.push_back(pack); }
    return out;
}
std::string InstalledRegistry::Serialize() const {
    std::string out = "{\"version\":1,\"packs\":[";
    bool first = true;
    for (const auto& pack : List()) {
        if (!first) out += ",";
        first = false;
        out += "{\"id\":\"" + JsonEscape(pack.id) + "\",\"name\":\"" +
               JsonEscape(pack.name) + "\",\"version\":\"" +
               JsonEscape(pack.version) + "\",\"type\":\"" +
               ToString(pack.type) + "\",\"installedAt\":" +
               std::to_string(pack.installedAt) + ",\"totalBytes\":" +
               std::to_string(pack.totalBytes) + ",\"contentDigest\":\"" +
               JsonEscape(pack.contentDigest) + "\"}";
    }
    out += "]}";
    return out;
}
std::optional<InstalledRegistry> InstalledRegistry::Parse(
    const std::string& json) {
    if (json.find("\"packs\"") == std::string::npos) return std::nullopt;
    InstalledRegistry registry;
    std::size_t from = 0;
    while (true) {
        const auto id = StringField(json, "id", from);
        if (!id) break;
        // Anchor the remaining fields after this id occurrence.
        const auto anchor = json.find("\"" + *id + "\"", from);
        InstalledPack pack;
        pack.id = *id;
        pack.name = StringField(json, "name", anchor).value_or("");
        pack.version = StringField(json, "version", anchor).value_or("");
        pack.type = ParsePackType(
                        StringField(json, "type", anchor).value_or("theme"))
                        .value_or(PackType::Theme);
        pack.installedAt = IntField(json, "installedAt", anchor);
        pack.totalBytes = IntField(json, "totalBytes", anchor);
        pack.contentDigest =
            StringField(json, "contentDigest", anchor).value_or("");
        if (!plugins::IsValidPluginId(pack.id) ||
            !plugins::ParseVersion(pack.version))
            return std::nullopt;
        registry.Add(pack);
        from = anchor + id->size() + 2;
    }
    return registry;
}

std::vector<StoreEntry> SearchStore(const std::vector<StoreEntry>& entries,
                                    const std::string& query,
                                    std::optional<PackType> type,
                                    const std::string& category) {
    std::vector<StoreEntry> out;
    for (const auto& entry : entries) {
        if (type && entry.type != *type) continue;
        if (!category.empty() && entry.category != category) continue;
        if (!query.empty()) {
            bool hit = ContainsCI(entry.name, query) ||
                       ContainsCI(entry.author, query) ||
                       ContainsCI(entry.description, query) ||
                       ContainsCI(entry.category, query);
            for (const auto& tag : entry.tags)
                hit = hit || ContainsCI(tag, query);
            if (!hit) continue;
        }
        out.push_back(entry);
    }
    return out;
}
std::vector<StoreEntry> SortStore(std::vector<StoreEntry> entries,
                                  StoreSort sort) {
    std::sort(entries.begin(), entries.end(),
              [sort](const StoreEntry& a, const StoreEntry& b) {
                  switch (sort) {
                  case StoreSort::Featured:
                      if (a.featured != b.featured) return a.featured;
                      if (a.rating != b.rating) return a.rating > b.rating;
                      break;
                  case StoreSort::Rating:
                      if (a.rating != b.rating) return a.rating > b.rating;
                      break;
                  case StoreSort::Downloads:
                      if (a.downloads != b.downloads)
                          return a.downloads > b.downloads;
                      break;
                  case StoreSort::Size:
                      if (a.sizeBytes != b.sizeBytes)
                          return a.sizeBytes < b.sizeBytes;
                      break;
                  case StoreSort::Name:
                      break;
                  }
                  return Lower(a.name) < Lower(b.name);
              });
    return entries;
}
} // namespace deskbrain::packs
