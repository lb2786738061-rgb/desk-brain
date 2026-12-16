#include "deskbrain/desktop_organizer.h"
#include <algorithm>
#include <cctype>
#include <cstdio>
#include <set>
namespace deskbrain::organizer {
namespace {
std::string LowerAscii(std::string s) {
    for (char& c : s) c = static_cast<char>(std::tolower((unsigned char)c));
    return s;
}
bool ContainsCI(const std::string& haystack, const std::string& needle) {
    if (needle.empty()) return false;
    return LowerAscii(haystack).find(LowerAscii(needle)) != std::string::npos;
}
bool StartsWithCI(const std::string& s, const std::string& prefix) {
    if (prefix.empty() || s.size() < prefix.size()) return false;
    return LowerAscii(s.substr(0, prefix.size())) == LowerAscii(prefix);
}
// Glob with '*' (any run) and '?' (one byte); ASCII case-insensitive.
// Placeholder for a host-injected regex engine (see header).
bool WildcardMatch(const std::string& pattern, const std::string& text) {
    const std::string p = LowerAscii(pattern), t = LowerAscii(text);
    std::size_t pi = 0, ti = 0, star = std::string::npos, mark = 0;
    while (ti < t.size()) {
        if (pi < p.size() && (p[pi] == '?' || p[pi] == t[ti])) { ++pi; ++ti; }
        else if (pi < p.size() && p[pi] == '*') { star = pi++; mark = ti; }
        else if (star != std::string::npos) { pi = star + 1; ti = ++mark; }
        else return false;
    }
    while (pi < p.size() && p[pi] == '*') ++pi;
    return pi == p.size();
}
std::string JsonEscape(const std::string& s) {
    std::string out;
    for (char c : s) {
        switch (c) {
            case '"': out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\n': out += "\\n"; break;
            case '\r': out += "\\r"; break;
            case '\t': out += "\\t"; break;
            default: out += c;
        }
    }
    return out;
}
std::string Q(const std::string& s) { return "\"" + JsonEscape(s) + "\""; }
// Minimal tolerant field extraction for our own serialized JSON.
std::optional<std::string> JsonString(const std::string& json,
                                      const std::string& key,
                                      std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    std::size_t pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return std::nullopt;
    std::string out;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) {
            const char e = json[++i];
            out += e == 'n' ? '\n' : e == 'r' ? '\r' : e == 't' ? '\t' : e;
        } else if (json[i] == '"') return out;
        else out += json[i];
    }
    return std::nullopt;
}
std::optional<double> JsonNumber(const std::string& json, const std::string& key,
                                 std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    std::size_t pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    try { return std::stod(json.substr(pos + 1)); } catch (...) { return std::nullopt; }
}
bool JsonBool(const std::string& json, const std::string& key, bool fallback,
              std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    std::size_t pos = json.find(needle, from);
    if (pos == std::string::npos) return fallback;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return fallback;
    const std::string rest = json.substr(pos + 1, 8);
    if (rest.find("true") != std::string::npos) return true;
    if (rest.find("false") != std::string::npos) return false;
    return fallback;
}
// Split a JSON array of objects by top-level braces (strings respected).
std::vector<std::string> JsonObjects(const std::string& json,
                                     const std::string& arrayKey) {
    std::vector<std::string> objects;
    const std::string needle = "\"" + arrayKey + "\"";
    std::size_t pos = json.find(needle);
    if (pos == std::string::npos) return objects;
    pos = json.find('[', pos);
    if (pos == std::string::npos) return objects;
    int depth = 0; bool inString = false; std::size_t start = 0;
    for (std::size_t i = pos; i < json.size(); ++i) {
        const char c = json[i];
        if (inString) {
            if (c == '\\') ++i;
            else if (c == '"') inString = false;
            continue;
        }
        if (c == '"') inString = true;
        else if (c == '{') { if (depth++ == 0) start = i; }
        else if (c == '}') {
            if (--depth == 0) objects.push_back(json.substr(start, i - start + 1));
        } else if (c == ']' && depth == 0) break;
    }
    return objects;
}
std::vector<std::string> JsonStringArray(const std::string& json,
                                         const std::string& key) {
    std::vector<std::string> values;
    const std::string needle = "\"" + key + "\"";
    std::size_t pos = json.find(needle);
    if (pos == std::string::npos) return values;
    pos = json.find('[', pos);
    if (pos == std::string::npos) return values;
    bool inString = false; std::string current;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        const char c = json[i];
        if (inString) {
            if (c == '\\' && i + 1 < json.size()) {
                const char e = json[++i];
                current += e == 'n' ? '\n' : e == 'r' ? '\r' : e == 't' ? '\t' : e;
            } else if (c == '"') { inString = false; values.push_back(current); current.clear(); }
            else current += c;
        } else if (c == '"') inString = true;
        else if (c == ']') break;
    }
    return values;
}
std::string ParentDir(const std::string& path) {
    const std::size_t pos = path.find_last_of("/\\");
    return pos == std::string::npos ? std::string{} : path.substr(0, pos);
}
std::string JoinPath(const std::string& dir, const std::string& name) {
    if (dir.empty()) return name;
    const char sep = dir.find('\\') != std::string::npos ? '\\' : '/';
    if (dir.back() == '/' || dir.back() == '\\') return dir + name;
    return dir + sep + name;
}
bool SamePathCI(const std::string& a, const std::string& b) {
    std::string x = LowerAscii(a), y = LowerAscii(b);
    std::replace(x.begin(), x.end(), '/', '\\');
    std::replace(y.begin(), y.end(), '/', '\\');
    return x == y;
}
} // namespace

std::string ToString(Category category) {
    switch (category) {
        case Category::Documents: return "documents";
        case Category::Images: return "images";
        case Category::Videos: return "videos";
        case Category::Audio: return "audio";
        case Category::Archives: return "archives";
        case Category::Programs: return "programs";
        case Category::Shortcuts: return "shortcuts";
        case Category::Folders: return "folders";
        case Category::Other: return "other";
    }
    return "other";
}
std::string CategoryLabel(Category category) {
    switch (category) {
        case Category::Documents: return "文档";
        case Category::Images: return "图片";
        case Category::Videos: return "视频";
        case Category::Audio: return "音频";
        case Category::Archives: return "压缩包";
        case Category::Programs: return "程序";
        case Category::Shortcuts: return "快捷方式";
        case Category::Folders: return "文件夹";
        case Category::Other: return "其他";
    }
    return "其他";
}
std::optional<Category> ParseCategory(const std::string& value) {
    for (Category c : {Category::Documents, Category::Images, Category::Videos,
                       Category::Audio, Category::Archives, Category::Programs,
                       Category::Shortcuts, Category::Folders, Category::Other})
        if (ToString(c) == value) return c;
    return std::nullopt;
}

std::string ExtensionOf(const std::string& fileName) {
    const std::size_t pos = fileName.rfind('.');
    if (pos == std::string::npos || pos == 0 || pos + 1 >= fileName.size())
        return {};
    return LowerAscii(fileName.substr(pos + 1));
}
bool IsSystemIconName(const std::string& name) {
    static const char* kNames[] = {
        "此电脑", "我的电脑", "回收站", "网络", "控制面板", "用户文件",
        "This PC", "Recycle Bin", "Network", "Control Panel",
    };
    for (const char* n : kNames) if (name == n) return true;
    return false;
}

bool RuleMatches(const Rule& rule, const DesktopItem& item) {
    switch (rule.match) {
        case MatchKind::Extension: {
            std::string pattern = LowerAscii(rule.pattern);
            if (!pattern.empty() && pattern.front() == '.') pattern.erase(0, 1);
            return !pattern.empty() && ExtensionOf(item.name) == pattern;
        }
        case MatchKind::NameContains: return ContainsCI(item.name, rule.pattern);
        case MatchKind::NamePrefix: return StartsWithCI(item.name, rule.pattern);
        case MatchKind::Wildcard: return WildcardMatch(rule.pattern, item.name);
    }
    return false;
}

Category Classify(const DesktopItem& item, const std::vector<Rule>& rules) {
    if (item.isSystemIcon || IsSystemIconName(item.name)) return Category::Other;
    std::vector<Rule> sorted = rules;
    std::stable_sort(sorted.begin(), sorted.end(),
                     [](const Rule& a, const Rule& b) { return a.priority > b.priority; });
    for (const Rule& rule : sorted)
        if (RuleMatches(rule, item)) return rule.category;
    if (item.isDirectory) return Category::Folders;
    const std::string ext = ExtensionOf(item.name);
    static const std::set<std::string> kDocs = {
        "doc","docx","xls","xlsx","ppt","pptx","pdf","txt","md","rtf","odt",
        "ods","odp","csv","epub","mobi","wps","et","dps","pages","numbers","key"};
    static const std::set<std::string> kImages = {
        "jpg","jpeg","png","gif","bmp","webp","svg","ico","tif","tiff","heic",
        "avif","psd","ai","raw","cr2","nef"};
    static const std::set<std::string> kVideos = {
        "mp4","mkv","avi","mov","wmv","flv","webm","m4v","mpg","mpeg","ts","rmvb"};
    static const std::set<std::string> kAudio = {
        "mp3","wav","flac","aac","ogg","m4a","wma","ape","opus"};
    static const std::set<std::string> kArchives = {
        "zip","rar","7z","tar","gz","bz2","xz","iso","dmg","cab","zst"};
    static const std::set<std::string> kPrograms = {
        "exe","msi","bat","cmd","ps1","com","appimage","deb","rpm"};
    static const std::set<std::string> kShortcuts = {"lnk","url","webloc","desktop"};
    if (kDocs.count(ext)) return Category::Documents;
    if (kImages.count(ext)) return Category::Images;
    if (kVideos.count(ext)) return Category::Videos;
    if (kAudio.count(ext)) return Category::Audio;
    if (kArchives.count(ext)) return Category::Archives;
    if (kPrograms.count(ext)) return Category::Programs;
    if (kShortcuts.count(ext)) return Category::Shortcuts;
    return Category::Other;
}
bool IsOrganizable(const DesktopItem& item) {
    return !item.isSystemIcon && !IsSystemIconName(item.name);
}

std::string ToString(SortMode mode) {
    switch (mode) {
        case SortMode::Name: return "name";
        case SortMode::ModifiedDesc: return "modified";
        case SortMode::SizeDesc: return "size";
        case SortMode::Type: return "type";
    }
    return "name";
}
std::optional<SortMode> ParseSortMode(const std::string& value) {
    if (value == "name") return SortMode::Name;
    if (value == "modified") return SortMode::ModifiedDesc;
    if (value == "size") return SortMode::SizeDesc;
    if (value == "type") return SortMode::Type;
    return std::nullopt;
}
std::vector<DesktopItem> SortItems(std::vector<DesktopItem> items, SortMode mode) {
    std::stable_sort(items.begin(), items.end(),
                     [mode](const DesktopItem& a, const DesktopItem& b) {
                         switch (mode) {
                             case SortMode::ModifiedDesc:
                                 if (a.modifiedAt != b.modifiedAt)
                                     return a.modifiedAt > b.modifiedAt;
                                 break;
                             case SortMode::SizeDesc:
                                 if (a.sizeBytes != b.sizeBytes)
                                     return a.sizeBytes > b.sizeBytes;
                                 break;
                             case SortMode::Type: {
                                 const std::string ea = ExtensionOf(a.name);
                                 const std::string eb = ExtensionOf(b.name);
                                 if (ea != eb) return ea < eb;
                                 break;
                             }
                             case SortMode::Name: break;
                         }
                         return LowerAscii(a.name) < LowerAscii(b.name);
                     });
    return items;
}

double ClampOpacity(double opacity) {
    return std::clamp(opacity, 0.2, 1.0);
}
std::vector<Fence> DefaultFences(const display::Rect& workArea) {
    const int margin = 24, width = 300, height = 220, gap = 16;
    const struct { const char* id; Category category; } kDefaults[] = {
        {"fence-documents", Category::Documents},
        {"fence-images", Category::Images},
        {"fence-programs", Category::Programs},
        {"fence-shortcuts", Category::Shortcuts},
        {"fence-other", Category::Other},
    };
    std::vector<Fence> fences;
    int y = workArea.y + margin;
    for (const auto& d : kDefaults) {
        Fence fence;
        fence.id = d.id;
        fence.category = d.category;
        fence.title = CategoryLabel(d.category);
        fence.rect = {workArea.x + margin, y, width, height};
        fences.push_back(fence);
        y += height + gap;
        if (y + height > workArea.y + workArea.height) break; // fit the screen
    }
    return fences;
}

std::string ResolveConflictName(const std::string& fileName,
                                const std::vector<std::string>& takenNames) {
    auto taken = [&](const std::string& candidate) {
        for (const std::string& name : takenNames)
            if (LowerAscii(name) == LowerAscii(candidate)) return true;
        return false;
    };
    if (!taken(fileName)) return fileName;
    const std::size_t dot = fileName.rfind('.');
    const bool hasExt = dot != std::string::npos && dot > 0;
    const std::string stem = hasExt ? fileName.substr(0, dot) : fileName;
    const std::string ext = hasExt ? fileName.substr(dot) : std::string{};
    for (int n = 2;; ++n) {
        const std::string candidate =
            stem + " (" + std::to_string(n) + ")" + ext;
        if (!taken(candidate)) return candidate;
    }
}

OrganizePlan PlanOrganize(const std::vector<DesktopItem>& items,
                          const std::vector<Fence>& fences,
                          const std::vector<Rule>& rules,
                          const std::vector<std::string>& existingNames) {
    OrganizePlan plan;
    std::vector<std::string> taken = existingNames;
    for (const DesktopItem& item : items) {
        if (!IsOrganizable(item)) { plan.skipped.push_back(item.path); continue; }
        const Category category = Classify(item, rules);
        const Fence* target = nullptr;
        for (const Fence& fence : fences)
            if (fence.category == category && !fence.folderPath.empty()) {
                target = &fence;
                break;
            }
        if (!target) { plan.skipped.push_back(item.path); continue; }
        if (SamePathCI(ParentDir(item.path), target->folderPath)) {
            plan.skipped.push_back(item.path); // already organized
            continue;
        }
        const std::string name = ResolveConflictName(item.name, taken);
        taken.push_back(name);
        plan.moves.push_back(
            {item.path, JoinPath(target->folderPath, name), target->id});
    }
    return plan;
}

UndoRecord MakeUndo(const OrganizePlan& plan, std::int64_t now) {
    UndoRecord record;
    record.createdAt = now;
    for (auto it = plan.moves.rbegin(); it != plan.moves.rend(); ++it)
        record.moves.push_back({it->to, it->from, it->fenceId});
    return record;
}
std::string SerializeUndo(const UndoRecord& record) {
    std::string out = "{\"version\":1,\"createdAt\":" +
                      std::to_string(record.createdAt) + ",\"moves\":[";
    bool first = true;
    for (const MoveStep& m : record.moves) {
        if (!first) out += ",";
        first = false;
        out += "{\"from\":" + Q(m.from) + ",\"to\":" + Q(m.to) +
               ",\"fenceId\":" + Q(m.fenceId) + "}";
    }
    return out + "]}";
}
std::optional<UndoRecord> ParseUndo(const std::string& json) {
    if (json.find("\"moves\"") == std::string::npos) return std::nullopt;
    UndoRecord record;
    record.createdAt =
        static_cast<std::int64_t>(JsonNumber(json, "createdAt").value_or(0));
    for (const std::string& obj : JsonObjects(json, "moves")) {
        auto from = JsonString(obj, "from");
        auto to = JsonString(obj, "to");
        if (!from || !to) return std::nullopt;
        record.moves.push_back(
            {*from, *to, JsonString(obj, "fenceId").value_or("")});
    }
    return record;
}

std::string SerializeSnapshot(const Snapshot& snapshot) {
    std::string out = "{\"version\":1,\"fences\":[";
    bool first = true;
    char opacity[32];
    for (const Fence& f : snapshot.fences) {
        if (!first) out += ",";
        first = false;
        std::snprintf(opacity, sizeof(opacity), "%.3f", ClampOpacity(f.opacity));
        out += "{\"id\":" + Q(f.id) + ",\"title\":" + Q(f.title) +
               ",\"category\":" + Q(ToString(f.category)) +
               ",\"x\":" + std::to_string(f.rect.x) +
               ",\"y\":" + std::to_string(f.rect.y) +
               ",\"w\":" + std::to_string(f.rect.width) +
               ",\"h\":" + std::to_string(f.rect.height) +
               ",\"collapsed\":" + (f.collapsed ? "true" : "false") +
               ",\"opacity\":" + opacity +
               ",\"sort\":" + Q(ToString(f.sort)) +
               ",\"folderPath\":" + Q(f.folderPath) + ",\"items\":[";
        bool firstItem = true;
        for (const std::string& path : f.itemPaths) {
            if (!firstItem) out += ",";
            firstItem = false;
            out += Q(path);
        }
        out += "]}";
    }
    out += "],\"rules\":[";
    first = true;
    for (const Rule& r : snapshot.rules) {
        if (!first) out += ",";
        first = false;
        const char* match = r.match == MatchKind::Extension ? "extension"
                            : r.match == MatchKind::NameContains ? "contains"
                            : r.match == MatchKind::NamePrefix ? "prefix"
                                                                : "wildcard";
        out += "{\"id\":" + Q(r.id) + ",\"match\":" + Q(match) +
               ",\"pattern\":" + Q(r.pattern) +
               ",\"category\":" + Q(ToString(r.category)) +
               ",\"priority\":" + std::to_string(r.priority) + "}";
    }
    return out + "]}";
}
std::optional<Snapshot> ParseSnapshot(const std::string& json) {
    if (json.find("\"fences\"") == std::string::npos) return std::nullopt;
    Snapshot snapshot;
    for (const std::string& obj : JsonObjects(json, "fences")) {
        Fence fence;
        fence.id = JsonString(obj, "id").value_or("");
        if (fence.id.empty()) return std::nullopt;
        fence.title = JsonString(obj, "title").value_or(fence.id);
        fence.category =
            ParseCategory(JsonString(obj, "category").value_or("other"))
                .value_or(Category::Other);
        fence.rect.x = static_cast<int>(JsonNumber(obj, "x").value_or(0));
        fence.rect.y = static_cast<int>(JsonNumber(obj, "y").value_or(0));
        fence.rect.width = static_cast<int>(JsonNumber(obj, "w").value_or(300));
        fence.rect.height = static_cast<int>(JsonNumber(obj, "h").value_or(220));
        fence.collapsed = JsonBool(obj, "collapsed", false);
        fence.opacity = ClampOpacity(JsonNumber(obj, "opacity").value_or(0.85));
        fence.sort = ParseSortMode(JsonString(obj, "sort").value_or("name"))
                         .value_or(SortMode::Name);
        fence.folderPath = JsonString(obj, "folderPath").value_or("");
        fence.itemPaths = JsonStringArray(obj, "items");
        snapshot.fences.push_back(fence);
    }
    for (const std::string& obj : JsonObjects(json, "rules")) {
        Rule rule;
        rule.id = JsonString(obj, "id").value_or("");
        const std::string match = JsonString(obj, "match").value_or("extension");
        rule.match = match == "contains" ? MatchKind::NameContains
                     : match == "prefix" ? MatchKind::NamePrefix
                     : match == "wildcard" ? MatchKind::Wildcard
                                           : MatchKind::Extension;
        rule.pattern = JsonString(obj, "pattern").value_or("");
        rule.category =
            ParseCategory(JsonString(obj, "category").value_or("other"))
                .value_or(Category::Other);
        rule.priority = static_cast<int>(JsonNumber(obj, "priority").value_or(0));
        if (!rule.id.empty() && !rule.pattern.empty())
            snapshot.rules.push_back(rule);
    }
    return snapshot;
}
} // namespace deskbrain::organizer
