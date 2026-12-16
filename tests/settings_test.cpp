#include "deskbrain/settings.h"
#include "test_framework.h"
#include <set>
using namespace deskbrain::settings;
int main() {
    // Migration chain v1 -> v4.
    auto v1 = ParseAndMigrate(R"({"version":1,"theme":"paper-light","wallpaper":"geo-03"})");
    CHECK(v1.version == 4 && kCurrentVersion == 4);
    CHECK(v1.themeId == "paper-light" && v1.wallpaperId == "geo-03");
    CHECK(v1.dockShowRunning); // default from later schema
    CHECK(v1.darkMode == "auto" && v1.autoBackupKeep == 7); // v4 defaults
    auto v2 = ParseAndMigrate(
        R"({"version":2,"themeId":"neon","dockIconSize":64,"dockEdge":"left","dockMagnification":false})");
    CHECK(v2.version == 4 && v2.dockIconSize == 64 && v2.dockEdge == "left");
    CHECK(!v2.dockMagnification && v2.dynamicIsland); // v3 default filled
    auto v3 = ParseAndMigrate(
        R"({"version":3,"themeId":"neon","dockIconSize":500,"dockEdge":"top","pinnedApps":["a.exe","b.exe"]})");
    CHECK(v3.dockIconSize == 96);       // clamped
    CHECK(v3.dockEdge == "bottom");     // invalid edge repaired
    CHECK(v3.pinnedApps.size() == 2);
    CHECK(v3.hotkeyLaunchpad == "Ctrl+Alt+L"); // v4 default filled
    // v4 round trip through Serialize.
    Settings custom;
    custom.themeId = "sakura-night";
    custom.accentColor = "#f472b6";
    custom.darkMode = "dark";
    custom.uiScalePercent = 125;
    custom.islandPosition = "top-left";
    custom.dynamicWallpaper = true;
    custom.dynamicFpsCap = 45;
    custom.hotkeySettings = "Ctrl+Shift+S";
    custom.performanceMode = "battery";
    custom.reduceMotion = true;
    custom.autoBackupKeep = 14;
    custom.syncEnabled = true;
    custom.syncFolder = "D:\\Sync\\DeskBrain";
    custom.pinnedApps = {"c.exe"};
    auto roundTrip = ParseAndMigrate(Serialize(custom));
    CHECK(roundTrip.themeId == "sakura-night" && roundTrip.accentColor == "#f472b6");
    CHECK(roundTrip.darkMode == "dark" && roundTrip.uiScalePercent == 125);
    CHECK(roundTrip.islandPosition == "top-left" && roundTrip.dynamicWallpaper);
    CHECK(roundTrip.dynamicFpsCap == 45 && roundTrip.hotkeySettings == "Ctrl+Shift+S");
    CHECK(roundTrip.performanceMode == "battery" && roundTrip.reduceMotion);
    CHECK(roundTrip.autoBackupKeep == 14 && roundTrip.syncEnabled);
    CHECK(roundTrip.syncFolder == "D:\\Sync\\DeskBrain");
    CHECK(roundTrip.pinnedApps.size() == 1);
    auto empty = ParseAndMigrate("{}");
    CHECK(empty.themeId == "midnight-aurora" && empty.version == 4);
    // Invalid v4 values are repaired by Clamp, reported by Validate.
    auto broken = ParseAndMigrate(
        R"({"version":4,"darkMode":"sepia","accentColor":"red","fpsCap":999,"hotkeyIsland":"!!"})");
    CHECK(broken.darkMode == "auto" && broken.accentColor == "#7c5cff");
    CHECK(broken.fpsCap == 144 && broken.hotkeyIsland == "Ctrl+Alt+I");
    Settings raw;
    raw.fpsCap = 999;
    raw.darkMode = "sepia";
    raw.syncEnabled = true; // but no folder
    CHECK(!Validate(raw).empty());
    CHECK(Validate(Settings{}).empty());

    // Catalog: 11 groups, unique keys, defaults match a fresh Settings.
    CHECK(Groups().size() == 11);
    std::set<std::string> keys;
    std::set<std::string> groupsSeen;
    const Settings defaults;
    for (const auto& d : Catalog()) {
        CHECK(keys.insert(d.key).second);
        groupsSeen.insert(d.group);
        const auto value = GetValue(defaults, d.key);
        CHECK(value && ValueToString(*value) == d.defaultValue);
        if (d.type == SettingType::Int) CHECK(d.minValue < d.maxValue);
        if (d.type == SettingType::Enum) CHECK(!d.choices.empty());
    }
    CHECK(groupsSeen.size() == Groups().size()); // every group has items
    CHECK(Catalog().size() >= 40);

    // Get/Set with validation.
    Settings s;
    CHECK(SetValueFromString(s, "dockIconSize", "500"));
    CHECK(s.dockIconSize == 96); // clamped into range
    CHECK(!SetValueFromString(s, "dockIconSize", "big"));
    CHECK(!SetValueFromString(s, "darkMode", "sepia"));
    CHECK(SetValueFromString(s, "darkMode", "light") && s.darkMode == "light");
    CHECK(!SetValueFromString(s, "accentColor", "purple"));
    CHECK(SetValueFromString(s, "accentColor", "#00ff88"));
    CHECK(!SetValueFromString(s, "hotkeyIsland", "Ctrl++I"));
    CHECK(!SetValueFromString(s, "nope", "true"));
    CHECK(!GetValue(s, "nope"));
    SettingValue wrongType;
    wrongType.type = SettingType::Bool;
    CHECK(!SetValue(s, "dockIconSize", wrongType));

    // Search across label / key / group.
    CHECK(Search("").size() == Catalog().size());
    CHECK(!Search("任务栏").empty());
    CHECK(!Search("hotkey").empty());
    CHECK(!Search("无障碍").empty());
    CHECK(Search("不存在的设置xyz").empty());

    // Resets: item, group, all; pinned apps survive every reset.
    s.pinnedApps = {"keep.exe"};
    s.dockIconSize = 40;
    s.dockOpacity = 30;
    s.themeId = "changed";
    CHECK(ResetItem(s, "dockIconSize") && s.dockIconSize == 52);
    CHECK(!ResetItem(s, "nope"));
    CHECK(ResetGroup(s, "dock") && s.dockOpacity == 88);
    CHECK(s.themeId == "changed"); // other groups untouched
    CHECK(!ResetGroup(s, "nope"));
    ResetAll(s);
    CHECK(s.themeId == "midnight-aurora" && s.pinnedApps.size() == 1);

    // Hotkey conflicts are case/space-insensitive.
    Settings conflict;
    conflict.hotkeyIsland = "ctrl + alt + l";
    CHECK(HotkeyConflicts(conflict).size() == 1);
    CHECK(HotkeyConflicts(Settings{}).empty());
    CHECK(IsValidHotkey("F9") && IsValidHotkey("Ctrl+Shift+F12"));
    CHECK(!IsValidHotkey("") && !IsValidHotkey("Ctrl+"));
    CHECK(IsValidAccentColor("#7C5CFF") && !IsValidAccentColor("#7c5cf"));
    return dbtest::Report("settings");
}
