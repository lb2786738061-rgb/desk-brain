#pragma once
#include "deskbrain/display_layout.h"
#include <cstdint>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::island {
// Dynamic Island activity model + presentation state machine (batch 5).
// Pure logic: hosts (Windows island_window, UI prototype) feed activities
// and environment signals in; core decides what is shown, in which of the
// mini / compact / expanded states, and where the pill sits. Times are
// Unix epoch seconds supplied by the caller (testable, no wall clock here).

enum class ActivityKind {
    Music, Timer, Download, Charging, Notification, Call, System,
};
// Higher preempts lower. Calls break through everything (incl. the
// fullscreen hide rule); music/system are ambient background activities.
int Priority(ActivityKind kind);
bool IsAmbient(ActivityKind kind);   // music / system: settle to mini
bool IsTransient(ActivityKind kind); // notification / charging: auto-expire UI
std::optional<ActivityKind> ParseKind(const std::string& value);
std::string ToString(ActivityKind kind);

struct Activity {
    std::string id; // stable per source, e.g. "music:spotify", "timer:1"
    ActivityKind kind = ActivityKind::System;
    std::string title;
    std::string subtitle;
    double progress = -1;          // 0..1, or -1 = indeterminate/none
    std::int64_t startedAt = 0;
    std::int64_t expiresAt = 0;    // 0 = until removed by the source
    std::string actionTarget;      // click-to-jump target (app id / path)
};

enum class State { Hidden, Mini, Compact, Expanded };
std::string ToString(State state);

struct Preferences {
    bool enabled = true;
    bool hideOnFullscreen = true;  // call activities still break through
    bool hoverExpand = true;
    int autoCollapseSeconds = 5;   // expanded -> compact/mini after this
    int topMargin = 12;            // design px below the monitor top edge
};

struct Presentation {
    bool visible = false;
    State state = State::Hidden;
    std::optional<Activity> primary;   // main slot
    std::optional<Activity> secondary; // mini badge slot when 2+ activities
    std::vector<Activity> expandedList; // up to 3, priority order
    int queuedCount = 0;               // activities beyond the expanded list
};

class Controller {
public:
    explicit Controller(Preferences prefs = {}) : prefs_(prefs) {}
    void SetPreferences(Preferences prefs) { prefs_ = prefs; }
    const Preferences& Prefs() const { return prefs_; }

    // Insert or update an activity. A new activity that becomes primary
    // (preemption, or a transient alert) briefly expands the island;
    // updating the current primary in place (music progress) does not.
    void Upsert(Activity activity, std::int64_t now);
    bool Remove(const std::string& id);
    void Clear();
    void SetHover(bool hovering, std::int64_t now);
    void SetFullscreen(bool fullscreen) { fullscreen_ = fullscreen; }
    // Click on the island: action target of the primary activity, if any.
    std::optional<std::string> ClickTarget(std::int64_t now);

    // Prune expired activities and resolve the presentation for `now`.
    Presentation Tick(std::int64_t now);
    std::size_t ActivityCount() const { return activities_.size(); }

private:
    void Prune(std::int64_t now);
    std::vector<Activity> Sorted() const; // priority desc, newest first
    Preferences prefs_;
    std::vector<Activity> activities_;
    bool hovering_ = false;
    bool fullscreen_ = false;
    std::int64_t expandedUntil_ = 0;
};

// Pill geometry (design units at 96 dpi, scaled by display::ScaleForDpi).
struct Size { int width = 0, height = 0; };
Size IslandSize(State state, bool hasSecondary, int dpi);
// Top-center of the given monitor (primary by default; host passes the
// monitor to follow), clamped inside the monitor bounds.
display::Rect PlaceIsland(const display::Monitor& monitor, State state,
                          bool hasSecondary, int topMarginDesignPx);
} // namespace deskbrain::island
