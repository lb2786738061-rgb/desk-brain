#include "deskbrain/settings.h"
#include <algorithm>
#include <cctype>
namespace deskbrain::settings {
namespace {
std::string Lower(std::string value) {
    for (char& c : value)
        c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return value;
}
bool ContainsCI(const std::string& haystack, const std::string& needle) {
    return Lower(haystack).find(Lower(needle)) != std::string::npos;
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
// Minimal field extractors for our own settings JSON (same approach as the
// other core modules). Keys are unique across the schema.
std::optional<std::string> RawStringField(const std::string& json,
                                          const std::string& key) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle);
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
std::string StringField(const std::string& json, const std::string& key,
                        const std::string& fallback) {
    const auto value = RawStringField(json, key);
    return value && !value->empty() ? *value : fallback;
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
SettingDescriptor Bool(const char* key, const char* group, const char* label,
                       bool Settings::*member, bool fallback) {
    SettingDescriptor d;
    d.key = key; d.group = group; d.label = label;
    d.type = SettingType::Bool; d.member = member;
    d.defaultValue = fallback ? "true" : "false";
    return d;
}
SettingDescriptor Int(const char* key, const char* group, const char* label,
                      int Settings::*member, int fallback, int lo, int hi) {
    SettingDescriptor d;
    d.key = key; d.group = group; d.label = label;
    d.type = SettingType::Int; d.member = member;
    d.minValue = lo; d.maxValue = hi;
    d.defaultValue = std::to_string(fallback);
    return d;
}
SettingDescriptor Str(const char* key, const char* group, const char* label,
                      std::string Settings::*member, const char* fallback) {
    SettingDescriptor d;
    d.key = key; d.group = group; d.label = label;
    d.type = SettingType::String; d.member = member;
    d.defaultValue = fallback;
    return d;
}
SettingDescriptor Enum(const char* key, const char* group, const char* label,
                       std::string Settings::*member, const char* fallback,
                       std::vector<std::string> choices) {
    SettingDescriptor d;
    d.key = key; d.group = group; d.label = label;
    d.type = SettingType::Enum; d.member = member;
    d.choices = std::move(choices);
    d.defaultValue = fallback;
    return d;
}
std::string NormalizeHotkey(const std::string& value) {
    std::string out;
    for (char c : value)
        if (c != ' ' && c != '\t')
            out += static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return out;
}
} // namespace

const std::vector<std::pair<std::string, std::string>>& Groups() {
    static const std::vector<std::pair<std::string, std::string>> groups = {
        {"appearance", "外观"}, {"dock", "Dock"}, {"island", "灵动岛"},
        {"widgets", "组件"}, {"wallpaper", "壁纸"}, {"organizer", "桌面整理"},
        {"media", "媒体"}, {"hotkeys", "热键"}, {"performance", "性能"},
        {"accessibility", "无障碍"}, {"backup", "备份与同步"},
    };
    return groups;
}
const std::vector<SettingDescriptor>& Catalog() {
    static const std::vector<SettingDescriptor> catalog = {
        Str("themeId", "appearance", "主题", &Settings::themeId, "midnight-aurora"),
        Str("accentColor", "appearance", "强调色", &Settings::accentColor, "#7c5cff"),
        Enum("darkMode", "appearance", "深色模式", &Settings::darkMode, "auto",
             {"auto", "light", "dark"}),
        Int("uiScalePercent", "appearance", "界面缩放 %", &Settings::uiScalePercent, 100, 80, 150),
        Int("cornerRadius", "appearance", "圆角半径", &Settings::cornerRadius, 18, 0, 32),
        Int("glassOpacity", "appearance", "玻璃不透明度 %", &Settings::glassOpacity, 72, 20, 100),
        Int("fontSize", "appearance", "字体大小", &Settings::fontSize, 14, 11, 20),
        Enum("dockEdge", "dock", "Dock 位置", &Settings::dockEdge, "bottom",
             {"bottom", "left", "right"}),
        Int("dockIconSize", "dock", "图标大小", &Settings::dockIconSize, 52, 32, 96),
        Bool("dockShowRunning", "dock", "显示运行区（已打开程序）", &Settings::dockShowRunning, true),
        Bool("dockMagnification", "dock", "放大镜效果", &Settings::dockMagnification, true),
        Bool("dockAutoHide", "dock", "Dock 自动隐藏", &Settings::dockAutoHide, false),
        Int("dockOpacity", "dock", "Dock 不透明度 %", &Settings::dockOpacity, 88, 20, 100),
        Bool("taskbarAutoHide", "dock", "任务栏自动隐藏（原生边缘唤出）", &Settings::taskbarAutoHide, false),
        Bool("dynamicIsland", "island", "启用灵动岛", &Settings::dynamicIsland, true),
        Enum("islandPosition", "island", "灵动岛位置", &Settings::islandPosition,
             "top-center", {"top-center", "top-left", "top-right"}),
        Int("islandAutoCollapseSec", "island", "自动收起秒数", &Settings::islandAutoCollapseSec, 5, 2, 30),
        Bool("islandShowMusic", "island", "音乐上岛", &Settings::islandShowMusic, true),
        Bool("islandFullscreenHide", "island", "全屏时隐藏", &Settings::islandFullscreenHide, true),
        Bool("widgetsEnabled", "widgets", "启用桌面组件", &Settings::widgetsEnabled, true),
        Bool("widgetGridSnap", "widgets", "拖拽网格吸附", &Settings::widgetGridSnap, true),
        Int("widgetOpacity", "widgets", "组件不透明度 %", &Settings::widgetOpacity, 92, 20, 100),
        Int("widgetScale", "widgets", "组件缩放 %", &Settings::widgetScale, 100, 80, 150),
        Str("wallpaperId", "wallpaper", "壁纸", &Settings::wallpaperId, "aurora-01"),
        Bool("dynamicWallpaper", "wallpaper", "动态壁纸", &Settings::dynamicWallpaper, false),
        Int("dynamicFpsCap", "wallpaper", "动态壁纸帧率上限", &Settings::dynamicFpsCap, 30, 15, 60),
        Bool("wallpaperPauseFullscreen", "wallpaper", "全屏应用时暂停", &Settings::wallpaperPauseFullscreen, true),
        Bool("wallpaperPauseBattery", "wallpaper", "电池供电时降帧", &Settings::wallpaperPauseBattery, true),
        Bool("organizerEnabled", "organizer", "启用桌面分区", &Settings::organizerEnabled, true),
        Int("fenceOpacity", "organizer", "分区不透明度 %", &Settings::fenceOpacity, 64, 0, 100),
        Bool("fenceDoubleClickHide", "organizer", "双击隐藏图标（不藏任务栏）", &Settings::fenceDoubleClickHide, true),
        Bool("organizerAutoClassify", "organizer", "新文件自动分类", &Settings::organizerAutoClassify, true),
        Bool("mediaEnabled", "media", "启用媒体中心", &Settings::mediaEnabled, true),
        Bool("mediaHotkeys", "media", "媒体键控制", &Settings::mediaHotkeys, true),
        Bool("mediaShowLyrics", "media", "显示歌词", &Settings::mediaShowLyrics, true),
        Int("volumeStepPercent", "media", "音量步进 %", &Settings::volumeStepPercent, 2, 1, 10),
        Str("hotkeyLaunchpad", "hotkeys", "启动台", &Settings::hotkeyLaunchpad, "Ctrl+Alt+L"),
        Str("hotkeyRescueTaskbar", "hotkeys", "找回任务栏", &Settings::hotkeyRescueTaskbar, "Ctrl+Alt+T"),
        Str("hotkeySettings", "hotkeys", "设置中心", &Settings::hotkeySettings, "Ctrl+Alt+S"),
        Str("hotkeyIsland", "hotkeys", "灵动岛展开/收起", &Settings::hotkeyIsland, "Ctrl+Alt+I"),
        Bool("autostart", "performance", "开机自启", &Settings::autostart, false),
        Enum("performanceMode", "performance", "性能模式", &Settings::performanceMode,
             "balanced", {"balanced", "performance", "battery"}),
        Enum("animationLevel", "performance", "动画等级", &Settings::animationLevel,
             "full", {"full", "reduced", "off"}),
        Int("fpsCap", "performance", "界面帧率上限", &Settings::fpsCap, 60, 30, 144),
        Bool("reduceMotion", "accessibility", "减少动态效果", &Settings::reduceMotion, false),
        Bool("highContrast", "accessibility", "高对比度", &Settings::highContrast, false),
        Bool("largeText", "accessibility", "大字体", &Settings::largeText, false),
        Bool("focusHighlight", "accessibility", "焦点高亮", &Settings::focusHighlight, true),
        Bool("autoBackupEnabled", "backup", "自动备份", &Settings::autoBackupEnabled, true),
        Int("autoBackupKeep", "backup", "保留恢复点份数", &Settings::autoBackupKeep, 7, 1, 30),
        Int("autoBackupIntervalHours", "backup", "自动备份间隔（小时）", &Settings::autoBackupIntervalHours, 24, 1, 168),
        Bool("syncEnabled", "backup", "同步到本地文件夹", &Settings::syncEnabled, false),
        Str("syncFolder", "backup", "同步文件夹", &Settings::syncFolder, ""),
    };
    return catalog;
}
const SettingDescriptor* Find(const std::string& key) {
    for (const auto& d : Catalog())
        if (d.key == key) return &d;
    return nullptr;
}
bool IsValidAccentColor(const std::string& value) {
    if (value.size() != 7 || value[0] != '#') return false;
    for (std::size_t i = 1; i < value.size(); ++i)
        if (!std::isxdigit(static_cast<unsigned char>(value[i]))) return false;
    return true;
}
bool IsValidHotkey(const std::string& value) {
    // Chord of "+"-joined tokens, e.g. Ctrl+Alt+L or F9. Each token is
    // alphanumeric; at least one token, no empty token, sane length.
    if (value.empty() || value.size() > 40) return false;
    std::size_t begin = 0;
    while (begin <= value.size()) {
        const auto plus = value.find('+', begin);
        const std::string token = value.substr(
            begin, plus == std::string::npos ? std::string::npos : plus - begin);
        std::string trimmed;
        for (char c : token)
            if (c != ' ' && c != '\t') trimmed += c;
        if (trimmed.empty()) return false;
        for (char c : trimmed)
            if (!std::isalnum(static_cast<unsigned char>(c))) return false;
        if (plus == std::string::npos) break;
        begin = plus + 1;
    }
    return true;
}
std::string ValueToString(const SettingValue& value) {
    switch (value.type) {
    case SettingType::Bool: return value.boolean ? "true" : "false";
    case SettingType::Int: return std::to_string(value.integer);
    case SettingType::String:
    case SettingType::Enum: return value.text;
    }
    return "";
}
std::optional<SettingValue> GetValue(const Settings& settings,
                                     const std::string& key) {
    const auto* d = Find(key);
    if (!d) return std::nullopt;
    SettingValue value;
    value.type = d->type;
    if (const auto* member = std::get_if<bool Settings::*>(&d->member))
        value.boolean = settings.**member;
    else if (const auto* member = std::get_if<int Settings::*>(&d->member))
        value.integer = settings.**member;
    else
        value.text = settings.*std::get<std::string Settings::*>(d->member);
    return value;
}
bool SetValue(Settings& settings, const std::string& key,
              const SettingValue& value) {
    const auto* d = Find(key);
    if (!d || value.type != d->type) return false;
    switch (d->type) {
    case SettingType::Bool:
        settings.*std::get<bool Settings::*>(d->member) = value.boolean;
        return true;
    case SettingType::Int:
        settings.*std::get<int Settings::*>(d->member) =
            std::clamp(value.integer, d->minValue, d->maxValue);
        return true;
    case SettingType::Enum:
        if (std::find(d->choices.begin(), d->choices.end(), value.text) ==
            d->choices.end())
            return false;
        settings.*std::get<std::string Settings::*>(d->member) = value.text;
        return true;
    case SettingType::String:
        if (key == "accentColor" && !IsValidAccentColor(value.text))
            return false;
        if (d->group == "hotkeys" && !IsValidHotkey(value.text)) return false;
        if ((key == "themeId" || key == "wallpaperId") && value.text.empty())
            return false;
        settings.*std::get<std::string Settings::*>(d->member) = value.text;
        return true;
    }
    return false;
}
bool SetValueFromString(Settings& settings, const std::string& key,
                        const std::string& raw) {
    const auto* d = Find(key);
    if (!d) return false;
    SettingValue value;
    value.type = d->type;
    switch (d->type) {
    case SettingType::Bool:
        if (raw == "true" || raw == "1") value.boolean = true;
        else if (raw == "false" || raw == "0") value.boolean = false;
        else return false;
        break;
    case SettingType::Int:
        try {
            std::size_t used = 0;
            value.integer = std::stoi(raw, &used);
            if (used != raw.size()) return false;
        } catch (...) { return false; }
        break;
    case SettingType::String:
    case SettingType::Enum:
        value.text = raw;
        break;
    }
    return SetValue(settings, key, value);
}
std::vector<SettingDescriptor> Search(const std::string& query) {
    std::vector<SettingDescriptor> out;
    for (const auto& d : Catalog()) {
        if (query.empty()) { out.push_back(d); continue; }
        std::string groupLabel = d.group;
        for (const auto& [id, label] : Groups())
            if (id == d.group) groupLabel = label;
        if (ContainsCI(d.key, query) || ContainsCI(d.label, query) ||
            ContainsCI(d.group, query) || ContainsCI(groupLabel, query))
            out.push_back(d);
    }
    return out;
}
bool ResetItem(Settings& settings, const std::string& key) {
    const auto* d = Find(key);
    if (!d) return false;
    return SetValueFromString(settings, key, d->defaultValue);
}
bool ResetGroup(Settings& settings, const std::string& group) {
    bool known = false;
    for (const auto& [id, label] : Groups()) known = known || id == group;
    if (!known) return false;
    for (const auto& d : Catalog())
        if (d.group == group) ResetItem(settings, d.key);
    return true;
}
void ResetAll(Settings& settings) {
    const auto pinned = settings.pinnedApps;
    settings = Settings{};
    settings.pinnedApps = pinned;
}
std::vector<std::pair<std::string, std::string>> HotkeyConflicts(
    const Settings& settings) {
    std::vector<std::pair<std::string, std::string>> out;
    std::vector<const SettingDescriptor*> hotkeys;
    for (const auto& d : Catalog())
        if (d.group == "hotkeys") hotkeys.push_back(&d);
    for (std::size_t i = 0; i < hotkeys.size(); ++i)
        for (std::size_t j = i + 1; j < hotkeys.size(); ++j) {
            const auto a = GetValue(settings, hotkeys[i]->key);
            const auto b = GetValue(settings, hotkeys[j]->key);
            if (a && b && NormalizeHotkey(a->text) == NormalizeHotkey(b->text))
                out.emplace_back(hotkeys[i]->key, hotkeys[j]->key);
        }
    return out;
}
std::vector<std::string> Validate(const Settings& settings) {
    std::vector<std::string> problems;
    for (const auto& d : Catalog()) {
        const auto value = GetValue(settings, d.key);
        if (!value) continue;
        if (d.type == SettingType::Int &&
            (value->integer < d.minValue || value->integer > d.maxValue))
            problems.push_back(d.label + " 超出范围 " +
                               std::to_string(d.minValue) + ".." +
                               std::to_string(d.maxValue));
        if (d.type == SettingType::Enum &&
            std::find(d.choices.begin(), d.choices.end(), value->text) ==
                d.choices.end())
            problems.push_back(d.label + " 取值不合法: " + value->text);
    }
    if (!IsValidAccentColor(settings.accentColor))
        problems.push_back("强调色格式应为 #RRGGBB");
    for (const auto& d : Catalog())
        if (d.group == "hotkeys") {
            const auto value = GetValue(settings, d.key);
            if (value && !IsValidHotkey(value->text))
                problems.push_back(d.label + " 热键格式不合法: " + value->text);
        }
    for (const auto& [a, b] : HotkeyConflicts(settings))
        problems.push_back("热键冲突: " + a + " 与 " + b);
    if (settings.syncEnabled && settings.syncFolder.empty())
        problems.push_back("已开启同步但未选择同步文件夹");
    return problems;
}
Settings Clamp(Settings s) {
    s.version = kCurrentVersion;
    for (const auto& d : Catalog()) {
        if (d.type == SettingType::Int) {
            int& field = s.*std::get<int Settings::*>(d.member);
            field = std::clamp(field, d.minValue, d.maxValue);
        } else if (d.type == SettingType::Enum) {
            std::string& field = s.*std::get<std::string Settings::*>(d.member);
            if (std::find(d.choices.begin(), d.choices.end(), field) ==
                d.choices.end())
                field = d.defaultValue;
        }
    }
    if (!IsValidAccentColor(s.accentColor)) s.accentColor = "#7c5cff";
    if (s.themeId.empty()) s.themeId = "midnight-aurora";
    if (s.wallpaperId.empty()) s.wallpaperId = "aurora-01";
    for (const auto& d : Catalog())
        if (d.group == "hotkeys") {
            std::string& field = s.*std::get<std::string Settings::*>(d.member);
            if (!IsValidHotkey(field)) field = d.defaultValue;
        }
    return s;
}
Settings ParseAndMigrate(const std::string& json) {
    Settings s;
    const int version = IntField(json, "version", 1);
    // v1: theme/wallpaper only (old key names theme/wallpaper).
    s.themeId = StringField(json, "themeId", StringField(json, "theme", s.themeId));
    s.wallpaperId = StringField(json, "wallpaperId", StringField(json, "wallpaper", s.wallpaperId));
    if (version >= 2) { // v2: + Dock options
        s.dockShowRunning = BoolField(json, "dockShowRunning", s.dockShowRunning);
        s.dockMagnification = BoolField(json, "dockMagnification", s.dockMagnification);
        s.dockIconSize = IntField(json, "dockIconSize", s.dockIconSize);
        s.dockEdge = StringField(json, "dockEdge", s.dockEdge);
    }
    if (version >= 3) { // v3: + taskbar / island / pins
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
    if (version >= 4) { // v4: grouped settings center, parsed via Catalog
        for (const auto& d : Catalog()) {
            switch (d.type) {
            case SettingType::Bool: {
                bool& field = s.*std::get<bool Settings::*>(d.member);
                field = BoolField(json, d.key, field);
                break;
            }
            case SettingType::Int: {
                int& field = s.*std::get<int Settings::*>(d.member);
                field = IntField(json, d.key, field);
                break;
            }
            case SettingType::String:
            case SettingType::Enum: {
                std::string& field = s.*std::get<std::string Settings::*>(d.member);
                if (const auto raw = RawStringField(json, d.key)) field = *raw;
                break;
            }
            }
        }
    }
    return Clamp(s);
}
std::string Serialize(const Settings& input) {
    const Settings s = Clamp(input);
    std::string out = "{\n  \"version\": " + std::to_string(s.version);
    for (const auto& d : Catalog()) {
        out += ",\n  \"" + d.key + "\": ";
        const auto value = GetValue(s, d.key);
        if (d.type == SettingType::Bool || d.type == SettingType::Int)
            out += ValueToString(*value);
        else
            out += "\"" + Escape(value->text) + "\"";
    }
    out += ",\n  \"pinnedApps\": [";
    for (std::size_t i = 0; i < s.pinnedApps.size(); ++i) {
        if (i) out += ", ";
        out += "\"" + Escape(s.pinnedApps[i]) + "\"";
    }
    out += "]\n}\n";
    return out;
}
} // namespace deskbrain::settings
