#pragma once
#include <string>
#include <vector>
namespace deskbrain::settings {
// Versioned settings with explicit migration. Current schema: 3.
inline constexpr int kCurrentVersion = 3;
struct Settings {
    int version = kCurrentVersion;
    std::string themeId = "midnight-aurora";
    std::string wallpaperId = "aurora-01";
    bool dockShowRunning = true;
    bool dockMagnification = true;
    int dockIconSize = 52;        // px, 32..96
    std::string dockEdge = "bottom"; // bottom|left|right
    bool taskbarAutoHide = false;
    bool dynamicIsland = true;
    std::vector<std::string> pinnedApps;
};
// Parse settings JSON of any known version and migrate to current.
// Unknown/missing fields fall back to defaults; values are clamped.
Settings ParseAndMigrate(const std::string& json);
std::string Serialize(const Settings& settings);
Settings Clamp(Settings settings);
} // namespace deskbrain::settings
