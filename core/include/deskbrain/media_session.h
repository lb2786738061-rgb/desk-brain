#pragma once
#include "deskbrain/dynamic_island.h"
#include "deskbrain/widget_data.h"
#include <cstdint>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::media {
// System media-session model (batch 7). DeskBrain never talks to a music
// platform's private API: on Windows the host reads the OS media session
// (GlobalSystemMediaTransportControls, Win10 1809+) that QQ音乐 / 网易云 /
// browsers already publish, and reports it in this shape. Every rule that
// can be tested without a desktop lives here. Times are seconds (double)
// for playback, Unix epoch seconds for lastActiveAt (caller supplied).

// Mirrors the OS playback status; Closed sessions are about to disappear
// and must never be selected as current.
enum class PlaybackState { Closed, Opened, Changing, Stopped, Playing, Paused };
std::string ToString(PlaybackState state);
std::optional<PlaybackState> ParsePlaybackState(const std::string& value);
bool IsPlaying(PlaybackState state);

struct Controls {
    bool play = false;
    bool pause = false;
    bool next = false;
    bool previous = false;
    bool seek = false;
};

struct Session {
    std::string id;        // stable per source, e.g. the app user model id
    std::string sourceApp; // display name, e.g. "QQ音乐" (host-resolved)
    std::string title;
    std::string artist;
    std::string album;
    PlaybackState state = PlaybackState::Stopped;
    double positionSeconds = 0;
    double durationSeconds = 0; // 0 = unknown / live stream
    double playbackRate = 1.0;  // 1 = normal, 1.5 = 1.5x, ...
    Controls controls;
    std::int64_t lastActiveAt = 0; // last state/track change, epoch seconds
    bool isCurrent = false;        // OS-designated current session
};

double ProgressRatio(const Session& session); // clamped 0..1, 0 if unknown
double RemainingSeconds(const Session& session); // 0 if unknown/finished
// Advance by elapsed wall time * playbackRate. Only Playing moves; the
// position clamps at duration and the state flips to Stopped at the end
// (the host's next poll normally reports the following track instead).
Session Advance(Session session, double elapsedSeconds);
// Seek clamps into [0, duration] (duration 0 = only the lower bound).
// A session whose controls.seek is false is returned unchanged: the host
// must not pretend a seek happened that the source app would reject.
Session SeekTo(Session session, double positionSeconds);
Session SeekBy(Session session, double deltaSeconds);
Session SetPlaybackRate(Session session, double rate); // clamped 0.25..4

enum class TransportAction { Play, Pause, Next, Previous };
bool IsActionEnabled(const Session& session, TransportAction action);
// What the play/pause toggle should do for this state, if anything.
std::optional<TransportAction> ToggleAction(const Session& session);

// Pick the session the island / media center should show: a Playing
// session wins (most recently active among them), then Paused, then any
// other live session; Closed sessions are ignored entirely. The OS
// current flag breaks lastActiveAt ties. nullopt when nothing is live.
std::optional<Session> SelectCurrent(const std::vector<Session>& sessions);
// Same ordering as SelectCurrent, best first (for a source switcher UI).
std::vector<Session> RankSessions(std::vector<Session> sessions);

// --- System volume ----------------------------------------------------------
struct VolumeState {
    double level = 0.5; // 0..1 scalar, as IAudioEndpointVolume reports it
    bool muted = false;
};
VolumeState ClampVolume(VolumeState volume);
VolumeState SetVolume(VolumeState volume, double level);
// Media-key stepping (default 2% per step, like Windows). Stepping up
// unmutes; stepping down to zero keeps the mute flag as-is.
VolumeState StepVolume(VolumeState volume, int steps, double step = 0.02);
VolumeState ToggleMute(VolumeState volume);
int VolumePercent(const VolumeState& volume); // 0..100, for display

// "3:24" / "1:02:03"; negative or NaN input renders as "0:00".
std::string FormatTime(double seconds);

// --- Bridges to the other surfaces ------------------------------------------
// Dynamic Island music activity for this session (batch 5 controller).
// Title falls back to the source app, paused sessions say so in the
// subtitle, unknown duration is indeterminate progress (-1).
island::Activity ToIslandActivity(const Session& session, std::int64_t now);
// The music widget's data shape (batch 4 widget_data).
widget_data::MusicSession ToWidgetMusic(const Session& session);
} // namespace deskbrain::media
