#include "deskbrain/settings.h"
#include <algorithm>
#include <cctype>
namespace deskbrain::settings {
namespace {
std::string StringField(const std::string& json, const std::string& key,
                        const std::string& fallback) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle);
    if (pos == std::string::npos) return fallback;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return fallback;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return fallback;
    std::string out;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) { out += json[++i]; continue; }
        if (json[i] == '"') break;
        out += json[i];
    }
    return out.empty() ? fallback : out;
}
bool BoolField(const std::string& json, const std::string& key, bool fallback) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle);
    if (pos == std::string::npos) return fallback;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return fallback;
    const std::string rest = json.substr(pos + 1, 16);
    if (rest.find("true") != std::string::npos) return true;
    if (rest.find("false") != std::string::npos) return false;
    return fallback;
}
int IntField(const std::string& json, const std::string& key, int fallback) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle);
    if (pos == std::string::npos) return fallback;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return fallback;
    try { return std::stoi(json.substr(pos + 1)); } catch (...) { return fallback; }
}
std::string Escape(const std::string& s) {
    std::string out;
    for (char c : s) {
        if (c == '"' || c == '\\') out += '\\';
        out += c;
    }
    return out;
}
} // namespace
Settings Clamp(Settings s) {
    s.version = kCurrentVersion;
    s.dockIconSize = std::clamp(s.dockIconSize, 32, 96);
    if (s.dockEdge != "bottom" && s.dockEdge != "left" && s.dockEdge != "right")
        s.dockEdge = "bottom";
    if (s.themeId.empty()) s.themeId = "midnight-aurora";
    if (s.wallpaperId.empty()) s.wallpaperId = "aurora-01";
    return s;
}
Settings ParseAndMigrate(const std::string& json) {
    Settings s;
    const int version = IntField(json, "version", 1);
    // v1: theme/wallpaper only. v2: + dock options. v3: + taskbar/island/pins.
    s.themeId = StringField(json, "themeId", StringField(json, "theme", s.themeId));
    s.wallpaperId = StringField(json, "wallpaperId", StringField(json, "wallpaper", s.wallpaperId));
    if (version >= 2) {
        s.dockShowRunning = BoolField(json, "dockShowRunning", s.dockShowRunning);
        s.dockMagnification = BoolField(json, "dockMagnification", s.dockMagnification);
        s.dockIconSize = IntField(json, "dockIconSize", s.dockIconSize);
        s.dockEdge = StringField(json, "dockEdge", s.dockEdge);
    }
    if (version >= 3) {
        s.taskbarAutoHide = BoolField(json, "taskbarAutoHide", s.taskbarAutoHide);
        s.dynamicIsland = BoolField(json, "dynamicIsland", s.dynamicIsland);
        const auto begin = json.find("\"pinnedApps\"");
        if (begin != std::string::npos) {
            const auto open = json.find('[', begin);
            const auto close = json.find(']', begin);
            if (open != std::string::npos && close != std::string::npos) {
                std::size_t pos = open;
                while (true) {
                    const auto q1 = json.find('"', pos);
                    if (q1 == std::string::npos || q1 > close) break;
                    const auto q2 = json.find('"', q1 + 1);
                    if (q2 == std::string::npos || q2 > close) break;
                    s.pinnedApps.push_back(json.substr(q1 + 1, q2 - q1 - 1));
                    pos = q2 + 1;
                }
            }
        }
    }
    return Clamp(s);
}
std::string Serialize(const Settings& input) {
    const Settings s = Clamp(input);
    std::string out = "{\n";
    out += "  \"version\": " + std::to_string(s.version) + ",\n";
    out += "  \"themeId\": \"" + Escape(s.themeId) + "\",\n";
    out += "  \"wallpaperId\": \"" + Escape(s.wallpaperId) + "\",\n";
    out += std::string("  \"dockShowRunning\": ") + (s.dockShowRunning ? "true" : "false") + ",\n";
    out += std::string("  \"dockMagnification\": ") + (s.dockMagnification ? "true" : "false") + ",\n";
    out += "  \"dockIconSize\": " + std::to_string(s.dockIconSize) + ",\n";
    out += "  \"dockEdge\": \"" + Escape(s.dockEdge) + "\",\n";
    out += std::string("  \"taskbarAutoHide\": ") + (s.taskbarAutoHide ? "true" : "false") + ",\n";
    out += std::string("  \"dynamicIsland\": ") + (s.dynamicIsland ? "true" : "false") + ",\n";
    out += "  \"pinnedApps\": [";
    for (std::size_t i = 0; i < s.pinnedApps.size(); ++i) {
        if (i) out += ", ";
        out += "\"" + Escape(s.pinnedApps[i]) + "\"";
    }
    out += "]\n}\n";
    return out;
}
} // namespace deskbrain::settings
