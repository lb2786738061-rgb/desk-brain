#include "deskbrain/profiles.h"
#include "test_framework.h"
using namespace deskbrain::profiles;
int main() {
    ProfileStore store;
    CHECK(store.List().size() == 4); // 日常/工作/游戏/极简
    CHECK(store.ActiveId() == "daily");
    const Profile* game = store.Find("game");
    CHECK(game && game->builtin && game->settings.fpsCap == 144);
    CHECK(game && !game->settings.widgetsEnabled);
    const Profile* minimal = store.Find("minimal");
    CHECK(minimal && minimal->settings.darkMode == "light");
    CHECK(minimal && !minimal->settings.dynamicIsland);

    // Add / duplicate / rename with id rules.
    CHECK(IsValidProfileId("my-setup-2"));
    CHECK(!IsValidProfileId("My Setup") && !IsValidProfileId("-x"));
    CHECK(!IsValidProfileId(""));
    Profile custom;
    custom.id = "stream";
    custom.name = "直播";
    custom.settings.themeId = "neon-night";
    CHECK(store.Add(custom));
    CHECK(!store.Add(custom)); // duplicate id
    CHECK(store.Duplicate("work", "work-2", "工作副本"));
    CHECK(!store.Duplicate("nope", "x", "x"));
    CHECK(store.Rename("stream", "直播间"));
    CHECK(!store.Rename("stream", ""));

    // Switch saves outgoing tweaks, applies target settings.
    auto current = store.Active()->settings;
    current.dockIconSize = 72;
    const auto applied = store.Switch("game", current);
    CHECK(applied && applied->fpsCap == 144);
    CHECK(store.ActiveId() == "game");
    CHECK(store.Find("daily")->settings.dockIconSize == 72); // saved back
    CHECK(!store.Switch("nope", current));

    // Deletion protection: active and builtin profiles cannot be deleted.
    CHECK(!store.Remove("game"));  // active
    CHECK(!store.Remove("work"));  // builtin
    CHECK(store.Remove("stream")); // user profile, not active
    CHECK(!store.Remove("stream"));

    // Serialize / parse round trip.
    const auto parsed = ProfileStore::Parse(store.Serialize());
    CHECK(parsed && parsed->List().size() == store.List().size());
    CHECK(parsed && parsed->ActiveId() == "game");
    CHECK(parsed && parsed->Find("daily")->settings.dockIconSize == 72);
    CHECK(parsed && parsed->Find("work-2"));
    CHECK(!ProfileStore::Parse("{}"));

    // Scene rules: priority and schedule windows.
    CHECK(HourInWindow(10, 9, 18) && !HourInWindow(18, 9, 18));
    CHECK(HourInWindow(23, 22, 6) && HourInWindow(3, 22, 6));
    CHECK(!HourInWindow(12, 22, 6) && !HourInWindow(9, 9, 9));
    const std::vector<SceneRule> rules = {
        {Scene::FullscreenGame, "game", true, 0, 0},
        {Scene::BatterySaver, "minimal", true, 0, 0},
        {Scene::Scheduled, "work", true, 9, 18},
        {Scene::Presentation, "ghost-profile", true, 0, 0},
    };
    SceneContext ctx;
    ctx.fullscreenApp = true;
    ctx.onBattery = true;
    ctx.hour = 10;
    CHECK(EvaluateScene(rules, ctx, store).value_or("") == "game");
    ctx.fullscreenApp = false;
    CHECK(EvaluateScene(rules, ctx, store).value_or("") == "minimal");
    ctx.onBattery = false;
    CHECK(EvaluateScene(rules, ctx, store).value_or("") == "work");
    ctx.hour = 21;
    CHECK(!EvaluateScene(rules, ctx, store));
    ctx.presenting = true; // rule points at a missing profile: ignored
    CHECK(!EvaluateScene(rules, ctx, store));
    return dbtest::Report("profiles");
}
