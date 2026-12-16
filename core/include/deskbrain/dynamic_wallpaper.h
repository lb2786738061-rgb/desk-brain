#pragma once
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::dynamic_wallpaper {
// Playback policy for animated (HTML+Canvas) wallpapers. Pure functions:
// the Windows host reports environment state, core decides play/pause/fps.
// Scenes ship in resources/dynamic-wallpapers/ with manifest metadata
// (name, style, performance tier, recommended fps).
enum class Tier { Low, Medium, High };
struct Scene {
    std::string id;
    std::string name;
    std::string style;
    Tier tier = Tier::Medium;
    int recommendedFps = 30;
};
enum class MultiMonitorMode { Sync, Independent, PrimaryOnly };
struct Preferences {
    bool enabled = true;
    int maxFps = 30;                 // hard cap, clamped to [1, 60]
    bool pauseOnFullscreen = true;   // a fullscreen app covers the desktop
    bool pauseOnBattery = false;     // opt-in full pause on battery
    int batteryFpsCap = 15;          // otherwise degrade to this on battery
    bool pauseWhenLocked = true;     // lock screen / session locked
    MultiMonitorMode multiMonitor = MultiMonitorMode::Sync;
};
struct Environment {
    bool fullscreenApp = false;
    bool onBattery = false;
    bool batterySaver = false;       // Windows battery saver forces degrade
    bool sessionLocked = false;
    int monitorCount = 1;
    std::vector<bool> monitorFullscreen; // per-monitor, for Independent mode
};
enum class Reason {
    Playing, Disabled, Fullscreen, Battery, BatterySaver, Locked,
};
struct MonitorDecision {
    bool play = false;
    int fps = 0;
};
struct Decision {
    bool play = false;
    int fps = 0;                     // effective fps when playing
    Reason reason = Reason::Disabled;
    std::vector<MonitorDecision> monitors; // one per monitor
};
int ClampFps(int fps);
// Effective fps before environment pauses: scene recommendation capped by
// the user cap and by tier (High scenes never exceed 30 by default policy).
int BaseFps(const Scene& scene, const Preferences& prefs);
Decision Decide(const Scene& scene, const Preferences& prefs,
                const Environment& env);
// Pick the heaviest tier a device score (0..100, host-estimated GPU/CPU
// headroom) should run; battery shifts the choice one tier down.
Tier ChooseTier(int deviceScore, bool onBattery);
bool TierAllowed(Tier sceneTier, Tier deviceTier);
std::optional<Tier> ParseTier(const std::string& value);
std::string ToString(Tier tier);
std::string ToString(Reason reason);
std::optional<MultiMonitorMode> ParseMultiMonitorMode(const std::string& value);
std::string ToString(MultiMonitorMode mode);
// Validate a scene manifest entry (fps range, non-empty id/style).
std::vector<std::string> ValidateScene(const Scene& scene);
} // namespace deskbrain::dynamic_wallpaper
