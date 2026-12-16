#include "deskbrain/dynamic_island.h"
#include <algorithm>
namespace deskbrain::island {

int Priority(ActivityKind kind) {
    switch (kind) {
        case ActivityKind::Call: return 100;
        case ActivityKind::Notification: return 80;
        case ActivityKind::Timer: return 70;
        case ActivityKind::Charging: return 60;
        case ActivityKind::Download: return 50;
        case ActivityKind::Music: return 30;
        case ActivityKind::System: return 10;
    }
    return 0;
}
bool IsAmbient(ActivityKind kind) {
    return kind == ActivityKind::Music || kind == ActivityKind::System;
}
bool IsTransient(ActivityKind kind) {
    return kind == ActivityKind::Notification || kind == ActivityKind::Charging;
}
std::optional<ActivityKind> ParseKind(const std::string& value) {
    if (value == "music") return ActivityKind::Music;
    if (value == "timer") return ActivityKind::Timer;
    if (value == "download") return ActivityKind::Download;
    if (value == "charging") return ActivityKind::Charging;
    if (value == "notification") return ActivityKind::Notification;
    if (value == "call") return ActivityKind::Call;
    if (value == "system") return ActivityKind::System;
    return std::nullopt;
}
std::string ToString(ActivityKind kind) {
    switch (kind) {
        case ActivityKind::Music: return "music";
        case ActivityKind::Timer: return "timer";
        case ActivityKind::Download: return "download";
        case ActivityKind::Charging: return "charging";
        case ActivityKind::Notification: return "notification";
        case ActivityKind::Call: return "call";
        case ActivityKind::System: return "system";
    }
    return "system";
}
std::string ToString(State state) {
    switch (state) {
        case State::Hidden: return "hidden";
        case State::Mini: return "mini";
        case State::Compact: return "compact";
        case State::Expanded: return "expanded";
    }
    return "hidden";
}

void Controller::Prune(std::int64_t now) {
    activities_.erase(
        std::remove_if(activities_.begin(), activities_.end(),
                       [now](const Activity& a) {
                           return a.expiresAt > 0 && now >= a.expiresAt;
                       }),
        activities_.end());
}
std::vector<Activity> Controller::Sorted() const {
    std::vector<Activity> sorted = activities_;
    std::stable_sort(sorted.begin(), sorted.end(),
                     [](const Activity& a, const Activity& b) {
                         if (Priority(a.kind) != Priority(b.kind))
                             return Priority(a.kind) > Priority(b.kind);
                         return a.startedAt > b.startedAt; // newest first
                     });
    return sorted;
}

void Controller::Upsert(Activity activity, std::int64_t now) {
    Prune(now);
    if (activity.progress > 1) activity.progress = 1;
    if (activity.progress < -1) activity.progress = -1;
    const auto before = Sorted();
    const std::string previousPrimary =
        before.empty() ? std::string{} : before.front().id;
    bool isNew = true;
    for (auto& existing : activities_) {
        if (existing.id == activity.id) {
            activity.startedAt = existing.startedAt; // keep original start
            existing = activity;
            isNew = false;
            break;
        }
    }
    if (isNew) activities_.push_back(activity);
    const auto after = Sorted();
    const bool becamePrimary =
        !after.empty() && after.front().id == activity.id &&
        previousPrimary != activity.id;
    // Preemption and transient alerts pop the island open briefly; an
    // in-place update of the current primary (music progress) never does.
    if (becamePrimary || (isNew && IsTransient(activity.kind)))
        expandedUntil_ = now + std::max(1, prefs_.autoCollapseSeconds);
}
bool Controller::Remove(const std::string& id) {
    const auto it = std::find_if(activities_.begin(), activities_.end(),
                                 [&](const Activity& a) { return a.id == id; });
    if (it == activities_.end()) return false;
    activities_.erase(it);
    return true;
}
void Controller::Clear() {
    activities_.clear();
    expandedUntil_ = 0;
}
void Controller::SetHover(bool hovering, std::int64_t now) {
    hovering_ = hovering;
    if (!hovering) // collapse promptly once the cursor leaves
        expandedUntil_ = std::min(expandedUntil_, now);
}
std::optional<std::string> Controller::ClickTarget(std::int64_t now) {
    const Presentation p = Tick(now);
    if (p.visible && p.primary && !p.primary->actionTarget.empty())
        return p.primary->actionTarget;
    return std::nullopt;
}

Presentation Controller::Tick(std::int64_t now) {
    Prune(now);
    Presentation p;
    if (!prefs_.enabled || activities_.empty()) return p;
    const auto sorted = Sorted();
    p.primary = sorted.front();
    if (sorted.size() > 1) p.secondary = sorted[1];
    for (std::size_t i = 0; i < sorted.size() && i < 3; ++i)
        p.expandedList.push_back(sorted[i]);
    p.queuedCount = static_cast<int>(sorted.size()) -
                    static_cast<int>(p.expandedList.size());

    // Fullscreen hides the island, except an incoming call breaks through.
    if (fullscreen_ && prefs_.hideOnFullscreen &&
        p.primary->kind != ActivityKind::Call) {
        p.primary.reset();
        p.secondary.reset();
        p.expandedList.clear();
        p.queuedCount = static_cast<int>(sorted.size());
        return p;
    }
    p.visible = true;
    const bool hoverExpanded = hovering_ && prefs_.hoverExpand;
    if (hoverExpanded || now < expandedUntil_ ||
        p.primary->kind == ActivityKind::Call) {
        p.state = State::Expanded;
    } else if (sorted.size() == 1 && IsAmbient(p.primary->kind)) {
        p.state = State::Mini; // lone music/system settles to a mini pill
    } else {
        p.state = State::Compact;
    }
    return p;
}

Size IslandSize(State state, bool hasSecondary, int dpi) {
    if (state == State::Hidden) return {0, 0};
    Size design;
    switch (state) {
        case State::Hidden: design = {0, 0}; break;
        case State::Mini: design = {120, 32}; break;
        case State::Compact: design = {hasSecondary ? 280 : 240, 40}; break;
        case State::Expanded: design = {360, 96}; break;
    }
    return {display::ScaleForDpi(design.width, dpi),
            display::ScaleForDpi(design.height, dpi)};
}
display::Rect PlaceIsland(const display::Monitor& monitor, State state,
                          bool hasSecondary, int topMarginDesignPx) {
    const Size size = IslandSize(state, hasSecondary, monitor.dpi);
    display::Rect rect;
    rect.width = std::min(size.width, monitor.bounds.width);
    rect.height = size.height;
    rect.x = monitor.bounds.x + (monitor.bounds.width - rect.width) / 2;
    rect.y = monitor.bounds.y +
             display::ScaleForDpi(std::max(0, topMarginDesignPx), monitor.dpi);
    if (rect.y + rect.height > monitor.bounds.y + monitor.bounds.height)
        rect.y = monitor.bounds.y + monitor.bounds.height - rect.height;
    return rect;
}
} // namespace deskbrain::island
