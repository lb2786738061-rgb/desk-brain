#include "deskbrain/resource_catalog.h"
#include <cctype>
#include <set>
namespace deskbrain::resources {
Kind ParseKind(const std::string& text) {
    if (text == "wallpaper") return Kind::Wallpaper;
    if (text == "icon") return Kind::Icon;
    if (text == "theme") return Kind::Theme;
    if (text == "widget-skin") return Kind::WidgetSkin;
    if (text == "cursor") return Kind::Cursor;
    if (text == "sound") return Kind::Sound;
    if (text == "dynamic-wallpaper") return Kind::DynamicWallpaper;
    return Kind::Unknown;
}
std::string KindName(Kind kind) {
    switch (kind) {
        case Kind::Wallpaper: return "wallpaper";
        case Kind::Icon: return "icon";
        case Kind::Theme: return "theme";
        case Kind::WidgetSkin: return "widget-skin";
        case Kind::Cursor: return "cursor";
        case Kind::Sound: return "sound";
        case Kind::DynamicWallpaper: return "dynamic-wallpaper";
        default: return "unknown";
    }
}
namespace {
std::string Field(const std::string& obj, const std::string& key) {
    const std::string needle = "\"" + key + "\"";
    auto pos = obj.find(needle);
    if (pos == std::string::npos) return {};
    pos = obj.find(':', pos + needle.size());
    if (pos == std::string::npos) return {};
    pos = obj.find('"', pos);
    if (pos == std::string::npos) return {};
    std::string out;
    for (std::size_t i = pos + 1; i < obj.size(); ++i) {
        if (obj[i] == '\\' && i + 1 < obj.size()) { out += obj[++i]; continue; }
        if (obj[i] == '"') break;
        out += obj[i];
    }
    return out;
}
long long NumberField(const std::string& obj, const std::string& key) {
    const std::string needle = "\"" + key + "\"";
    auto pos = obj.find(needle);
    if (pos == std::string::npos) return 0;
    pos = obj.find(':', pos + needle.size());
    if (pos == std::string::npos) return 0;
    try { return std::stoll(obj.substr(pos + 1)); } catch (...) { return 0; }
}
} // namespace
std::optional<std::vector<Entry>> ParseCatalogJson(const std::string& json) {
    const auto entriesKey = json.find("\"entries\"");
    if (entriesKey == std::string::npos) return std::nullopt;
    const auto arrayBegin = json.find('[', entriesKey);
    if (arrayBegin == std::string::npos) return std::nullopt;
    std::vector<Entry> entries;
    std::size_t pos = arrayBegin;
    while (true) {
        const auto begin = json.find('{', pos);
        if (begin == std::string::npos) break;
        int depth = 0;
        std::size_t end = begin;
        bool inString = false;
        for (; end < json.size(); ++end) {
            const char c = json[end];
            if (c == '"' && (end == 0 || json[end - 1] != '\\')) inString = !inString;
            if (inString) continue;
            if (c == '{') ++depth;
            if (c == '}' && --depth == 0) break;
        }
        if (end >= json.size()) return std::nullopt;
        const std::string obj = json.substr(begin, end - begin + 1);
        pos = end + 1;
        Entry entry;
        entry.id = Field(obj, "id");
        if (entry.id.empty()) continue; // outer wrapper object
        entry.kind = ParseKind(Field(obj, "kind"));
        entry.path = Field(obj, "path");
        entry.style = Field(obj, "style");
        entry.palette = Field(obj, "palette");
        entry.sha256 = Field(obj, "sha256");
        entry.bytes = NumberField(obj, "bytes");
        entries.push_back(std::move(entry));
    }
    return entries;
}
std::vector<std::string> Validate(const std::vector<Entry>& entries) {
    std::vector<std::string> problems;
    std::set<std::string> ids;
    for (const auto& e : entries) {
        if (e.id.empty()) problems.push_back("entry with empty id");
        if (!ids.insert(e.id).second) problems.push_back("duplicate id: " + e.id);
        if (e.kind == Kind::Unknown) problems.push_back("unknown kind: " + e.id);
        if (e.path.empty() || e.path.front() == '/' || e.path.find("..") != std::string::npos ||
            (e.path.size() > 1 && e.path[1] == ':'))
            problems.push_back("path must be relative: " + e.id);
        if (!e.sha256.empty()) {
            bool ok = e.sha256.size() == 64;
            for (char c : e.sha256) ok = ok && std::isxdigit(static_cast<unsigned char>(c));
            if (!ok) problems.push_back("bad sha256: " + e.id);
        }
    }
    return problems;
}
std::vector<Entry> Filter(const std::vector<Entry>& entries, Kind kind, const std::string& style) {
    std::vector<Entry> out;
    for (const auto& e : entries)
        if (e.kind == kind && (style.empty() || e.style == style)) out.push_back(e);
    return out;
}
} // namespace deskbrain::resources
