#include "deskbrain/dynamic_island.h"
#include "test_framework.h"
using namespace deskbrain::island;
using deskbrain::display::Monitor;
static Activity Make(const char* id, ActivityKind kind, std::int64_t start,
                     std::int64_t expires = 0) {
    Activity a;
    a.id = id; a.kind = kind; a.title = id; a.startedAt = start;
    a.expiresAt = expires;
    return a;
}
int main() {
    // Priority ladder + kind round-trip.
    CHECK(Priority(ActivityKind::Call) > Priority(ActivityKind::Notification));
    CHECK(Priority(ActivityKind::Notification) > Priority(ActivityKind::Timer));
    CHECK(Priority(ActivityKind::Download) > Priority(ActivityKind::Music));
    CHECK(Priority(ActivityKind::Music) > Priority(ActivityKind::System));
    CHECK(ParseKind("music") == ActivityKind::Music);
    CHECK(ParseKind("call") == ActivityKind::Call);
    CHECK(!ParseKind("bogus"));
    CHECK(ToString(ActivityKind::Charging) == "charging");
    CHECK(IsAmbient(ActivityKind::Music) && !IsAmbient(ActivityKind::Timer));
    CHECK(IsTransient(ActivityKind::Notification));

    Controller island;
    // Empty -> hidden.
    auto p = island.Tick(100);
    CHECK(!p.visible && p.state == State::Hidden && !p.primary);

    // Lone music: pops expanded on arrival, settles to mini after collapse.
    Activity music = Make("music:app", ActivityKind::Music, 100);
    music.title = "Lo-fi Beats"; music.progress = 0.4;
    music.actionTarget = "music-app";
    island.Upsert(music, 100);
    p = island.Tick(100);
    CHECK(p.visible && p.state == State::Expanded);
    CHECK(p.primary && p.primary->title == "Lo-fi Beats");
    p = island.Tick(106); // autoCollapseSeconds=5 elapsed
    CHECK(p.visible && p.state == State::Mini);

    // In-place music progress update does not re-expand.
    music.progress = 0.5;
    island.Upsert(music, 107);
    CHECK(island.Tick(107).state == State::Mini);
    CHECK(island.ActivityCount() == 1);

    // Hover expands, leaving collapses promptly.
    island.SetHover(true, 108);
    CHECK(island.Tick(108).state == State::Expanded);
    island.SetHover(false, 109);
    CHECK(island.Tick(109).state == State::Mini);

    // Notification preempts music; music becomes the secondary badge.
    island.Upsert(Make("notif:1", ActivityKind::Notification, 110, 130), 110);
    p = island.Tick(110);
    CHECK(p.state == State::Expanded);
    CHECK(p.primary && p.primary->kind == ActivityKind::Notification);
    CHECK(p.secondary && p.secondary->kind == ActivityKind::Music);
    CHECK(p.expandedList.size() == 2 && p.queuedCount == 0);
    p = island.Tick(116); // collapsed but two activities -> compact
    CHECK(p.state == State::Compact);
    // Notification expires; back to lone-music mini.
    p = island.Tick(131);
    CHECK(p.primary && p.primary->kind == ActivityKind::Music);
    CHECK(p.state == State::Mini && !p.secondary);

    // Call preempts everything and stays expanded.
    island.Upsert(Make("dl:1", ActivityKind::Download, 140), 140);
    island.Upsert(Make("timer:1", ActivityKind::Timer, 141), 141);
    island.Upsert(Make("call:1", ActivityKind::Call, 142), 142);
    p = island.Tick(200);
    CHECK(p.primary && p.primary->kind == ActivityKind::Call);
    CHECK(p.state == State::Expanded);
    CHECK(p.expandedList.size() == 3); // call, timer, download
    CHECK(p.queuedCount == 1);         // music queued behind
    CHECK(p.secondary && p.secondary->kind == ActivityKind::Timer);

    // Fullscreen hides everything except a call.
    island.SetFullscreen(true);
    CHECK(island.Tick(201).visible); // call breaks through
    island.Remove("call:1");
    p = island.Tick(201);
    CHECK(!p.visible && p.state == State::Hidden && p.queuedCount == 3);
    island.SetFullscreen(false);
    CHECK(island.Tick(201).visible);

    // Click target comes from the primary activity.
    island.Clear();
    CHECK(!island.ClickTarget(300));
    island.Upsert(music, 300);
    CHECK(island.ClickTarget(300).value_or("") == "music-app");
    Activity timer = Make("timer:2", ActivityKind::Timer, 301);
    island.Upsert(timer, 301); // no action target, preempts music
    CHECK(!island.ClickTarget(301));

    // Disabled preference hides regardless of activities.
    Preferences off; off.enabled = false;
    island.SetPreferences(off);
    CHECK(!island.Tick(302).visible);
    island.SetPreferences(Preferences{});
    // hoverExpand off: hover does not expand.
    Preferences noHover; noHover.hoverExpand = false;
    island.SetPreferences(noHover);
    island.SetHover(true, 400);
    CHECK(island.Tick(400).state != State::Expanded);

    // Geometry: sizes scale with DPI; placement is top-center, clamped.
    CHECK(IslandSize(State::Hidden, false, 96).width == 0);
    CHECK(IslandSize(State::Compact, true, 96).width >
          IslandSize(State::Compact, false, 96).width);
    CHECK(IslandSize(State::Expanded, false, 192).width ==
          2 * IslandSize(State::Expanded, false, 96).width);
    Monitor monitor{{1920, 0, 1920, 1080}, {1920, 0, 1920, 1040}, 96, false};
    auto rect = PlaceIsland(monitor, State::Compact, false, 12);
    CHECK(rect.x == 1920 + (1920 - rect.width) / 2 && rect.y == 12);
    Monitor tiny{{0, 0, 200, 120}, {0, 0, 200, 120}, 96, true};
    rect = PlaceIsland(tiny, State::Expanded, false, 12);
    CHECK(rect.width == 200 && rect.x == 0);
    CHECK(rect.y + rect.height <= 120);
    return dbtest::Report("dynamic_island");
}
