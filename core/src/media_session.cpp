#include "deskbrain/media_session.h"
#include <algorithm>
#include <cmath>
#include <cstdio>
namespace deskbrain::media {
namespace {
double Finite(double value, double fallback) {
    return std::isfinite(value) ? value : fallback;
}
int StateRank(PlaybackState state) {
    switch (state) {
        case PlaybackState::Playing: return 4;
        case PlaybackState::Paused: return 3;
        case PlaybackState::Changing: return 2;
        case PlaybackState::Opened: return 1;
        case PlaybackState::Stopped: return 1;
        case PlaybackState::Closed: return 0;
    }
    return 0;
}
} // namespace

std::string ToString(PlaybackState state) {
    switch (state) {
        case PlaybackState::Closed: return "closed";
        case PlaybackState::Opened: return "opened";
        case PlaybackState::Changing: return "changing";
        case PlaybackState::Stopped: return "stopped";
        case PlaybackState::Playing: return "playing";
        case PlaybackState::Paused: return "paused";
    }
    return "stopped";
}
std::optional<PlaybackState> ParsePlaybackState(const std::string& value) {
    if (value == "closed") return PlaybackState::Closed;
    if (value == "opened") return PlaybackState::Opened;
    if (value == "changing") return PlaybackState::Changing;
    if (value == "stopped") return PlaybackState::Stopped;
    if (value == "playing") return PlaybackState::Playing;
    if (value == "paused") return PlaybackState::Paused;
    return std::nullopt;
}
bool IsPlaying(PlaybackState state) { return state == PlaybackState::Playing; }

double ProgressRatio(const Session& s) {
    if (s.durationSeconds <= 0 || !std::isfinite(s.positionSeconds)) return 0;
    return std::clamp(s.positionSeconds / s.durationSeconds, 0.0, 1.0);
}
double RemainingSeconds(const Session& s) {
    if (s.durationSeconds <= 0) return 0;
    return std::max(0.0, s.durationSeconds - Finite(s.positionSeconds, 0));
}
Session Advance(Session s, double elapsedSeconds) {
    if (s.state != PlaybackState::Playing || !(elapsedSeconds > 0)) return s;
    const double rate = std::clamp(Finite(s.playbackRate, 1.0), 0.25, 4.0);
    s.positionSeconds = std::max(0.0, Finite(s.positionSeconds, 0)) +
                        elapsedSeconds * rate;
    if (s.durationSeconds > 0 && s.positionSeconds >= s.durationSeconds) {
        s.positionSeconds = s.durationSeconds;
        s.state = PlaybackState::Stopped;
    }
    return s;
}
Session SeekTo(Session s, double positionSeconds) {
    if (!s.controls.seek || !std::isfinite(positionSeconds)) return s;
    s.positionSeconds = std::max(0.0, positionSeconds);
    if (s.durationSeconds > 0)
        s.positionSeconds = std::min(s.positionSeconds, s.durationSeconds);
    return s;
}
Session SeekBy(Session s, double deltaSeconds) {
    if (!std::isfinite(deltaSeconds)) return s;
    return SeekTo(s, Finite(s.positionSeconds, 0) + deltaSeconds);
}
Session SetPlaybackRate(Session s, double rate) {
    s.playbackRate = std::clamp(Finite(rate, 1.0), 0.25, 4.0);
    return s;
}

bool IsActionEnabled(const Session& s, TransportAction action) {
    if (s.state == PlaybackState::Closed) return false;
    switch (action) {
        case TransportAction::Play: return s.controls.play;
        case TransportAction::Pause: return s.controls.pause;
        case TransportAction::Next: return s.controls.next;
        case TransportAction::Previous: return s.controls.previous;
    }
    return false;
}
std::optional<TransportAction> ToggleAction(const Session& s) {
    if (s.state == PlaybackState::Playing)
        return s.controls.pause ? std::optional(TransportAction::Pause)
                                : std::nullopt;
    if (s.state == PlaybackState::Paused || s.state == PlaybackState::Stopped ||
        s.state == PlaybackState::Opened)
        return s.controls.play ? std::optional(TransportAction::Play)
                               : std::nullopt;
    return std::nullopt; // changing/closed: wait for the source to settle
}

std::vector<Session> RankSessions(std::vector<Session> sessions) {
    sessions.erase(std::remove_if(sessions.begin(), sessions.end(),
                                  [](const Session& s) {
                                      return s.state == PlaybackState::Closed;
                                  }),
                   sessions.end());
    std::stable_sort(sessions.begin(), sessions.end(),
                     [](const Session& a, const Session& b) {
                         if (StateRank(a.state) != StateRank(b.state))
                             return StateRank(a.state) > StateRank(b.state);
                         if (a.lastActiveAt != b.lastActiveAt)
                             return a.lastActiveAt > b.lastActiveAt;
                         return a.isCurrent && !b.isCurrent;
                     });
    return sessions;
}
std::optional<Session> SelectCurrent(const std::vector<Session>& sessions) {
    const auto ranked = RankSessions(sessions);
    if (ranked.empty()) return std::nullopt;
    return ranked.front();
}

VolumeState ClampVolume(VolumeState volume) {
    volume.level = std::clamp(Finite(volume.level, 0.0), 0.0, 1.0);
    return volume;
}
VolumeState SetVolume(VolumeState volume, double level) {
    volume.level = level;
    return ClampVolume(volume);
}
VolumeState StepVolume(VolumeState volume, int steps, double step) {
    volume = ClampVolume(volume);
    if (steps > 0) volume.muted = false; // volume-up unmutes, like Windows
    volume.level += steps * std::clamp(Finite(step, 0.02), 0.0, 1.0);
    return ClampVolume(volume);
}
VolumeState ToggleMute(VolumeState volume) {
    volume = ClampVolume(volume);
    volume.muted = !volume.muted;
    return volume;
}
int VolumePercent(const VolumeState& volume) {
    return static_cast<int>(std::lround(ClampVolume(volume).level * 100));
}

std::string FormatTime(double seconds) {
    if (!std::isfinite(seconds) || seconds < 0) seconds = 0;
    const auto total = static_cast<std::int64_t>(seconds);
    const auto hours = total / 3600;
    const auto minutes = (total % 3600) / 60;
    const auto secs = total % 60;
    char buffer[32];
    if (hours > 0)
        std::snprintf(buffer, sizeof(buffer), "%lld:%02lld:%02lld",
                      static_cast<long long>(hours),
                      static_cast<long long>(minutes),
                      static_cast<long long>(secs));
    else
        std::snprintf(buffer, sizeof(buffer), "%lld:%02lld",
                      static_cast<long long>(minutes),
                      static_cast<long long>(secs));
    return buffer;
}

island::Activity ToIslandActivity(const Session& s, std::int64_t now) {
    island::Activity a;
    a.id = "music:" + (s.id.empty() ? s.sourceApp : s.id);
    a.kind = island::ActivityKind::Music;
    a.title = s.title.empty() ? s.sourceApp : s.title;
    a.subtitle = s.artist.empty() ? s.sourceApp : s.artist;
    if (s.state == PlaybackState::Paused)
        a.subtitle += a.subtitle.empty() ? "已暂停" : " · 已暂停";
    else if (s.state == PlaybackState::Playing && !s.sourceApp.empty() &&
             a.subtitle != s.sourceApp)
        a.subtitle += " · " + s.sourceApp;
    a.progress = s.durationSeconds > 0 ? ProgressRatio(s) : -1;
    a.startedAt = now;
    a.actionTarget = s.id; // click jumps back to the source app
    return a;
}
widget_data::MusicSession ToWidgetMusic(const Session& s) {
    widget_data::MusicSession out;
    out.title = s.title.empty() ? s.sourceApp : s.title;
    out.artist = s.artist;
    out.state = s.state == PlaybackState::Playing
                    ? widget_data::PlaybackState::Playing
                    : s.state == PlaybackState::Paused
                          ? widget_data::PlaybackState::Paused
                          : widget_data::PlaybackState::Stopped;
    out.positionSeconds = std::max(0.0, Finite(s.positionSeconds, 0));
    out.durationSeconds = std::max(0.0, Finite(s.durationSeconds, 0));
    return out;
}
} // namespace deskbrain::media
