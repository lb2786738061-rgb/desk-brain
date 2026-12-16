#include "deskbrain/dynamic_wallpaper.h"
#include <algorithm>
namespace deskbrain::dynamic_wallpaper {
int ClampFps(int fps) { return std::clamp(fps, 1, 60); }
int BaseFps(const Scene& scene, const Preferences& prefs) {
    int fps = std::min(ClampFps(scene.recommendedFps), ClampFps(prefs.maxFps));
    // Wallpaper animation is ambience, not gameplay: heavy scenes stay at
    // 30fps even if the user cap is higher, saving GPU for real apps.
    if (scene.tier == Tier::High) fps = std::min(fps, 30);
    if (scene.tier == Tier::Medium) fps = std::min(fps, 45);
    return fps;
}
namespace {
int BatteryDegradedFps(int fps, const Preferences& prefs) {
    return std::min(fps, std::clamp(prefs.batteryFpsCap, 1, 30));
}
Decision Paused(Reason reason, int monitors) {
    Decision d;
    d.play = false;
    d.fps = 0;
    d.reason = reason;
    d.monitors.assign(static_cast<size_t>(std::max(1, monitors)), {});
    return d;
}
} // namespace
Decision Decide(const Scene& scene, const Preferences& prefs,
                const Environment& env) {
    const int monitors = std::max(1, env.monitorCount);
    if (!prefs.enabled) return Paused(Reason::Disabled, monitors);
    if (prefs.pauseWhenLocked && env.sessionLocked)
        return Paused(Reason::Locked, monitors);
    if (prefs.pauseOnBattery && env.onBattery)
        return Paused(Reason::Battery, monitors);
    // Battery saver always degrades (never fully pauses unless the user
    // asked for pause-on-battery above): the desktop stays alive, cheaply.
    const bool degrade = env.onBattery || env.batterySaver;
    int fps = BaseFps(scene, prefs);
    if (degrade) fps = BatteryDegradedFps(fps, prefs);
    Decision d;
    d.fps = fps;
    d.reason = env.batterySaver ? Reason::BatterySaver
               : env.onBattery  ? Reason::Battery
                                : Reason::Playing;
    d.monitors.reserve(static_cast<size_t>(monitors));
    for (int i = 0; i < monitors; ++i) {
        bool play = true;
        if (prefs.pauseOnFullscreen) {
            if (prefs.multiMonitor == MultiMonitorMode::Independent &&
                i < static_cast<int>(env.monitorFullscreen.size()))
                play = !env.monitorFullscreen[static_cast<size_t>(i)];
            else if (env.fullscreenApp)
                play = false; // Sync / PrimaryOnly: one fullscreen pauses all
        }
        if (prefs.multiMonitor == MultiMonitorMode::PrimaryOnly && i > 0)
            play = false;
        d.monitors.push_back({play, play ? fps : 0});
    }
    d.play = std::any_of(d.monitors.begin(), d.monitors.end(),
                         [](const MonitorDecision& m) { return m.play; });
    if (!d.play) {
        d.fps = 0;
        d.reason = Reason::Fullscreen;
    }
    return d;
}
Tier ChooseTier(int deviceScore, bool onBattery) {
    Tier tier = deviceScore >= 70 ? Tier::High
              : deviceScore >= 40 ? Tier::Medium
                                  : Tier::Low;
    if (onBattery) {
        if (tier == Tier::High) tier = Tier::Medium;
        else if (tier == Tier::Medium) tier = Tier::Low;
    }
    return tier;
}
bool TierAllowed(Tier sceneTier, Tier deviceTier) {
    return static_cast<int>(sceneTier) <= static_cast<int>(deviceTier);
}
std::optional<Tier> ParseTier(const std::string& value) {
    if (value == "low") return Tier::Low;
    if (value == "medium") return Tier::Medium;
    if (value == "high") return Tier::High;
    return std::nullopt;
}
std::string ToString(Tier tier) {
    switch (tier) {
        case Tier::Low: return "low";
        case Tier::Medium: return "medium";
        case Tier::High: return "high";
    }
    return "medium";
}
std::string ToString(Reason reason) {
    switch (reason) {
        case Reason::Playing: return "playing";
        case Reason::Disabled: return "disabled";
        case Reason::Fullscreen: return "fullscreen";
        case Reason::Battery: return "battery";
        case Reason::BatterySaver: return "battery-saver";
        case Reason::Locked: return "locked";
    }
    return "disabled";
}
std::optional<MultiMonitorMode> ParseMultiMonitorMode(const std::string& value) {
    if (value == "sync") return MultiMonitorMode::Sync;
    if (value == "independent") return MultiMonitorMode::Independent;
    if (value == "primary-only") return MultiMonitorMode::PrimaryOnly;
    return std::nullopt;
}
std::string ToString(MultiMonitorMode mode) {
    switch (mode) {
        case MultiMonitorMode::Sync: return "sync";
        case MultiMonitorMode::Independent: return "independent";
        case MultiMonitorMode::PrimaryOnly: return "primary-only";
    }
    return "sync";
}
std::vector<std::string> ValidateScene(const Scene& scene) {
    std::vector<std::string> problems;
    if (scene.id.empty()) problems.push_back("scene with empty id");
    if (scene.style.empty()) problems.push_back("scene with empty style: " + scene.id);
    if (scene.recommendedFps < 1 || scene.recommendedFps > 60)
        problems.push_back("scene fps out of range: " + scene.id);
    return problems;
}
} // namespace deskbrain::dynamic_wallpaper
