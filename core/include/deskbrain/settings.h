#pragma once
#include <optional>
#include <string>
#include <utility>
#include <variant>
#include <vector>
namespace deskbrain::settings {
// Versioned settings with explicit migration. Current schema: 4.
//   v1: theme / wallpaper only
//   v2: + Dock options
//   v3: + taskbar auto-hide, Dynamic Island switch, pinned apps
//   v4: + grouped settings center (appearance / Dock / island / widgets /
//       wallpaper / organizer / media / hotkeys / performance /
//       accessibility / backup & sync), each item described by Catalog()
//       with type, range/choices and default, so the settings window and
//       the UI prototype render from the same table core validates with.
// pinnedApps is user data, not a catalog item: resets never wipe it.
inline constexpr int kCurrentVersion = 4;
struct Settings {
    int version = kCurrentVersion;
    // 外观 appearance
    std::string themeId = "midnight-aurora";
    std::string accentColor = "#7c5cff"; // #RRGGBB
    std::string darkMode = "auto";       // auto|light|dark
    int uiScalePercent = 100;            // 80..150
    int cornerRadius = 18;               // px, 0..32
    int glassOpacity = 72;               // %, 20..100
    int fontSize = 14;                   // px, 11..20
    // Dock
    std::string dockEdge = "bottom"; // bottom|left|right
    int dockIconSize = 52;           // px, 32..96
    bool dockShowRunning = true;
    bool dockMagnification = true;
    bool dockAutoHide = false;
    int dockOpacity = 88;            // %, 20..100
    bool taskbarAutoHide = false;    // native ABS_AUTOHIDE only, opt-in
    // 灵动岛 island
    bool dynamicIsland = true;
    std::string islandPosition = "top-center"; // top-center|top-left|top-right
    int islandAutoCollapseSec = 5;             // 2..30
    bool islandShowMusic = true;
    bool islandFullscreenHide = true;
    // 组件 widgets
    bool widgetsEnabled = true;
    bool widgetGridSnap = true;
    int widgetOpacity = 92; // %, 20..100
    int widgetScale = 100;  // %, 80..150
    // 壁纸 wallpaper
    std::string wallpaperId = "aurora-01";
    bool dynamicWallpaper = false;
    int dynamicFpsCap = 30; // 15..60
    bool wallpaperPauseFullscreen = true;
    bool wallpaperPauseBattery = true;
    // 桌面整理 organizer
    bool organizerEnabled = true;
    int fenceOpacity = 64; // %, 0..100
    bool fenceDoubleClickHide = true;
    bool organizerAutoClassify = true;
    // 媒体 media
    bool mediaEnabled = true;
    bool mediaHotkeys = true;
    bool mediaShowLyrics = true;
    int volumeStepPercent = 2; // 1..10
    // 热键 hotkeys (recorded by the settings window; conflicts reported)
    std::string hotkeyLaunchpad = "Ctrl+Alt+L";
    std::string hotkeyRescueTaskbar = "Ctrl+Alt+T";
    std::string hotkeySettings = "Ctrl+Alt+S";
    std::string hotkeyIsland = "Ctrl+Alt+I";
    // 性能 performance
    bool autostart = false;
    std::string performanceMode = "balanced"; // balanced|performance|battery
    std::string animationLevel = "full";      // full|reduced|off
    int fpsCap = 60;                          // 30..144
    // 无障碍 accessibility
    bool reduceMotion = false;
    bool highContrast = false;
    bool largeText = false;
    bool focusHighlight = true;
    // 备份与同步 backup (local files/folders only, no cloud account)
    bool autoBackupEnabled = true;
    int autoBackupKeep = 7;          // 1..30 restore points kept
    int autoBackupIntervalHours = 24; // 1..168
    bool syncEnabled = false;
    std::string syncFolder; // user-picked folder (e.g. a sync-drive folder)
    // User data (not a catalog item, preserved by resets and migration).
    std::vector<std::string> pinnedApps;
};

enum class SettingType { Bool, Int, String, Enum };
struct SettingDescriptor {
    std::string key;
    std::string group;      // group id, see Groups()
    std::string label;      // Chinese label for the settings center
    SettingType type = SettingType::Bool;
    int minValue = 0;       // Int only
    int maxValue = 0;       // Int only
    std::vector<std::string> choices; // Enum only
    std::string defaultValue;         // string form, see ValueToString
    std::variant<bool Settings::*, int Settings::*, std::string Settings::*>
        member;
};
// Every grouped setting, in display order. Defaults in the table always
// match a default-constructed Settings (unit-tested).
const std::vector<SettingDescriptor>& Catalog();
// (group id, Chinese label) in display order.
const std::vector<std::pair<std::string, std::string>>& Groups();
const SettingDescriptor* Find(const std::string& key);

struct SettingValue {
    SettingType type = SettingType::Bool;
    bool boolean = false;
    int integer = 0;
    std::string text; // String and Enum
};
std::string ValueToString(const SettingValue& value);
std::optional<SettingValue> GetValue(const Settings& settings,
                                     const std::string& key);
// Validates before writing: wrong type / unknown enum choice / malformed
// accent color or hotkey is refused (false, settings unchanged); Int
// values are clamped into the descriptor range.
bool SetValue(Settings& settings, const std::string& key,
              const SettingValue& value);
bool SetValueFromString(Settings& settings, const std::string& key,
                        const std::string& value);
// Case-insensitive substring search over key / label / group id / group
// label. Empty query returns the whole catalog.
std::vector<SettingDescriptor> Search(const std::string& query);
// Reset one item / one group / everything (pinnedApps always kept).
// Return false for an unknown key or group.
bool ResetItem(Settings& settings, const std::string& key);
bool ResetGroup(Settings& settings, const std::string& group);
void ResetAll(Settings& settings);
// Human-readable problems in an unclamped settings value: out-of-range
// ints, unknown enum choices, malformed accent color / hotkey, hotkey
// conflicts, sync enabled without a folder. Empty means valid.
std::vector<std::string> Validate(const Settings& settings);
// Pairs of hotkey keys bound to the same chord (case/space-insensitive).
std::vector<std::pair<std::string, std::string>> HotkeyConflicts(
    const Settings& settings);
bool IsValidAccentColor(const std::string& value); // #RRGGBB
bool IsValidHotkey(const std::string& value);      // e.g. Ctrl+Alt+L

// Parse settings JSON of any known version and migrate to current.
// Unknown/missing fields fall back to defaults; values are clamped.
Settings ParseAndMigrate(const std::string& json);
std::string Serialize(const Settings& settings);
Settings Clamp(Settings settings);
} // namespace deskbrain::settings
