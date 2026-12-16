#include "deskbrain/dynamic_wallpaper.h"
#include "test_framework.h"
using namespace deskbrain::dynamic_wallpaper;
int main() {
    Scene aurora{"aurora-flow", "极光流动", "aurora", Tier::Medium, 30};
    Scene embers{"fire-embers", "火焰余烬", "fire", Tier::High, 60};
    Preferences prefs;
    Environment env;

    // Default: plays at the scene's recommended fps.
    auto d = Decide(aurora, prefs, env);
    CHECK(d.play && d.fps == 30 && d.reason == Reason::Playing);
    CHECK(d.monitors.size() == 1 && d.monitors[0].play);

    // User fps cap wins; fps is clamped to [1, 60].
    prefs.maxFps = 24;
    CHECK(Decide(aurora, prefs, env).fps == 24);
    prefs.maxFps = 240;
    CHECK(Decide(aurora, prefs, env).fps == 30); // scene recommendation
    CHECK(ClampFps(0) == 1 && ClampFps(999) == 60 && ClampFps(30) == 30);
    // Heavy scenes never exceed 30 even with a high cap.
    CHECK(BaseFps(embers, prefs) == 30);
    prefs.maxFps = 30;

    // Disabled / locked / fullscreen pause everything.
    prefs.enabled = false;
    d = Decide(aurora, prefs, env);
    CHECK(!d.play && d.reason == Reason::Disabled);
    prefs.enabled = true;
    env.sessionLocked = true;
    d = Decide(aurora, prefs, env);
    CHECK(!d.play && d.reason == Reason::Locked);
    env.sessionLocked = false;
    env.fullscreenApp = true;
    d = Decide(aurora, prefs, env);
    CHECK(!d.play && d.reason == Reason::Fullscreen);
    prefs.pauseOnFullscreen = false;
    CHECK(Decide(aurora, prefs, env).play);
    prefs.pauseOnFullscreen = true;
    env.fullscreenApp = false;

    // Battery degrades fps; battery saver degrades too; opt-in pause works.
    env.onBattery = true;
    d = Decide(aurora, prefs, env);
    CHECK(d.play && d.fps == 15 && d.reason == Reason::Battery);
    prefs.pauseOnBattery = true;
    d = Decide(aurora, prefs, env);
    CHECK(!d.play && d.reason == Reason::Battery);
    prefs.pauseOnBattery = false;
    env.onBattery = false;
    env.batterySaver = true;
    d = Decide(aurora, prefs, env);
    CHECK(d.play && d.fps == 15 && d.reason == Reason::BatterySaver);
    env.batterySaver = false;

    // Multi-monitor: sync pauses all, independent pauses only covered,
    // primary-only animates just the first display.
    env.monitorCount = 3;
    env.fullscreenApp = true;
    d = Decide(aurora, prefs, env);
    CHECK(!d.play && d.monitors.size() == 3);
    prefs.multiMonitor = MultiMonitorMode::Independent;
    env.monitorFullscreen = {true, false, false};
    d = Decide(aurora, prefs, env);
    CHECK(d.play && !d.monitors[0].play && d.monitors[1].play && d.monitors[2].play);
    CHECK(d.monitors[1].fps == 30 && d.monitors[0].fps == 0);
    prefs.multiMonitor = MultiMonitorMode::PrimaryOnly;
    env.fullscreenApp = false;
    d = Decide(aurora, prefs, env);
    CHECK(d.play && d.monitors[0].play && !d.monitors[1].play && !d.monitors[2].play);
    prefs.multiMonitor = MultiMonitorMode::Sync;
    env.monitorCount = 1;
    env.monitorFullscreen.clear();

    // Tier choice by device score; battery shifts one tier down.
    CHECK(ChooseTier(90, false) == Tier::High);
    CHECK(ChooseTier(55, false) == Tier::Medium);
    CHECK(ChooseTier(10, false) == Tier::Low);
    CHECK(ChooseTier(90, true) == Tier::Medium);
    CHECK(ChooseTier(55, true) == Tier::Low);
    CHECK(ChooseTier(10, true) == Tier::Low);
    CHECK(TierAllowed(Tier::Low, Tier::High));
    CHECK(!TierAllowed(Tier::High, Tier::Medium));

    // Parsing round-trips; unknown values rejected.
    CHECK(ParseTier("low") == Tier::Low);
    CHECK(ParseTier("high") == Tier::High);
    CHECK(!ParseTier("ultra").has_value());
    CHECK(ToString(Tier::Medium) == "medium");
    CHECK(ParseMultiMonitorMode("independent") == MultiMonitorMode::Independent);
    CHECK(ParseMultiMonitorMode("primary-only") == MultiMonitorMode::PrimaryOnly);
    CHECK(!ParseMultiMonitorMode("mirror").has_value());
    CHECK(ToString(MultiMonitorMode::Sync) == "sync");
    CHECK(ToString(Reason::Fullscreen) == "fullscreen");

    // Manifest validation.
    CHECK(ValidateScene(aurora).empty());
    Scene bad{"", "x", "", Tier::Low, 0};
    CHECK(ValidateScene(bad).size() == 3);
    Scene badFps{"ok", "x", "fluid", Tier::Low, 120};
    CHECK(ValidateScene(badFps).size() == 1);
    return dbtest::Report("dynamic_wallpaper");
}
