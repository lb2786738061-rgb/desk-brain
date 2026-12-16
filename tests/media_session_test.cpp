#include "deskbrain/media_session.h"
#include "test_framework.h"
#include <cmath>
using namespace deskbrain::media;
static Session Make(const char* id, PlaybackState state, std::int64_t active,
                    bool current = false) {
    Session s;
    s.id = id; s.sourceApp = id; s.title = "Song"; s.artist = "Artist";
    s.state = state; s.positionSeconds = 30; s.durationSeconds = 180;
    s.controls = {true, true, true, true, true};
    s.lastActiveAt = active; s.isCurrent = current;
    return s;
}
static bool Near(double a, double b) { return std::abs(a - b) < 1e-9; }
int main() {
    // State round-trip.
    CHECK(ParsePlaybackState("playing") == PlaybackState::Playing);
    CHECK(ParsePlaybackState("closed") == PlaybackState::Closed);
    CHECK(!ParsePlaybackState("bogus"));
    CHECK(ToString(PlaybackState::Paused) == "paused");
    CHECK(IsPlaying(PlaybackState::Playing) && !IsPlaying(PlaybackState::Paused));

    // Progress / remaining, unknown duration.
    Session s = Make("qqmusic", PlaybackState::Playing, 100);
    CHECK(Near(ProgressRatio(s), 30.0 / 180.0));
    CHECK(Near(RemainingSeconds(s), 150));
    s.durationSeconds = 0;
    CHECK(ProgressRatio(s) == 0 && RemainingSeconds(s) == 0);
    s.durationSeconds = 180; s.positionSeconds = 999;
    CHECK(ProgressRatio(s) == 1 && RemainingSeconds(s) == 0);

    // Advance: only Playing moves, rate applies, end clamps + stops.
    s = Make("qqmusic", PlaybackState::Playing, 100);
    CHECK(Near(Advance(s, 10).positionSeconds, 40));
    CHECK(Near(Advance(SetPlaybackRate(s, 1.5), 10).positionSeconds, 45));
    CHECK(SetPlaybackRate(s, 99).playbackRate == 4);
    CHECK(SetPlaybackRate(s, 0.01).playbackRate == 0.25);
    Session paused = Make("qqmusic", PlaybackState::Paused, 100);
    CHECK(Near(Advance(paused, 10).positionSeconds, 30));
    Session ending = Advance(s, 1000);
    CHECK(ending.positionSeconds == 180 && ending.state == PlaybackState::Stopped);
    Session live = Make("browser", PlaybackState::Playing, 100);
    live.durationSeconds = 0;
    CHECK(Near(Advance(live, 60).positionSeconds, 90));
    CHECK(Advance(live, 60).state == PlaybackState::Playing);

    // Seek clamps; unsupported seek is a no-op, never a pretend success.
    CHECK(SeekTo(s, 60).positionSeconds == 60);
    CHECK(SeekTo(s, -5).positionSeconds == 0);
    CHECK(SeekTo(s, 9999).positionSeconds == 180);
    CHECK(SeekBy(s, 15).positionSeconds == 45);
    CHECK(SeekBy(s, -60).positionSeconds == 0);
    Session noSeek = s; noSeek.controls.seek = false;
    CHECK(SeekTo(noSeek, 60).positionSeconds == 30);
    CHECK(SeekBy(noSeek, 15).positionSeconds == 30);
    CHECK(SeekTo(live, 3600).positionSeconds == 3600); // live: no upper bound

    // Transport capability + toggle.
    CHECK(IsActionEnabled(s, TransportAction::Next));
    Session limited = s; limited.controls.next = false;
    CHECK(!IsActionEnabled(limited, TransportAction::Next));
    CHECK(!IsActionEnabled(Make("x", PlaybackState::Closed, 1),
                           TransportAction::Play));
    CHECK(ToggleAction(s) == TransportAction::Pause);
    CHECK(ToggleAction(paused) == TransportAction::Play);
    CHECK(!ToggleAction(Make("x", PlaybackState::Changing, 1)));
    Session noPause = s; noPause.controls.pause = false;
    CHECK(!ToggleAction(noPause));

    // Multi-session selection: playing > paused > rest, recent first,
    // closed ignored, OS-current breaks ties.
    CHECK(!SelectCurrent({}));
    CHECK(!SelectCurrent({Make("gone", PlaybackState::Closed, 999)}));
    auto picked = SelectCurrent({
        Make("paused-new", PlaybackState::Paused, 300),
        Make("playing-old", PlaybackState::Playing, 100),
        Make("closed-newest", PlaybackState::Closed, 400),
    });
    CHECK(picked && picked->id == "playing-old");
    picked = SelectCurrent({
        Make("playing-a", PlaybackState::Playing, 100),
        Make("playing-b", PlaybackState::Playing, 200),
    });
    CHECK(picked && picked->id == "playing-b");
    picked = SelectCurrent({
        Make("tie-a", PlaybackState::Playing, 100),
        Make("tie-b", PlaybackState::Playing, 100, true),
    });
    CHECK(picked && picked->id == "tie-b");
    picked = SelectCurrent({
        Make("stopped", PlaybackState::Stopped, 300),
        Make("paused", PlaybackState::Paused, 100),
    });
    CHECK(picked && picked->id == "paused");
    const auto ranked = RankSessions({
        Make("stopped", PlaybackState::Stopped, 300),
        Make("playing", PlaybackState::Playing, 50),
        Make("closed", PlaybackState::Closed, 400),
        Make("paused", PlaybackState::Paused, 200),
    });
    CHECK(ranked.size() == 3 && ranked[0].id == "playing" &&
          ranked[1].id == "paused" && ranked[2].id == "stopped");

    // Volume model.
    VolumeState v{0.5, false};
    CHECK(VolumePercent(v) == 50);
    CHECK(Near(StepVolume(v, 1).level, 0.52));
    CHECK(Near(StepVolume(v, -5).level, 0.40));
    CHECK(StepVolume({0.99, false}, 5).level == 1);
    CHECK(StepVolume({0.01, false}, -5).level == 0);
    CHECK(!StepVolume({0.5, true}, 1).muted);  // volume-up unmutes
    CHECK(StepVolume({0.5, true}, -1).muted);  // volume-down keeps mute
    CHECK(ToggleMute(v).muted && !ToggleMute(ToggleMute(v)).muted);
    CHECK(SetVolume(v, 2).level == 1 && SetVolume(v, -1).level == 0);
    CHECK(VolumePercent({0.456, false}) == 46);

    // Time formatting.
    CHECK(FormatTime(0) == "0:00");
    CHECK(FormatTime(204) == "3:24");
    CHECK(FormatTime(3723) == "1:02:03");
    CHECK(FormatTime(-5) == "0:00");
    CHECK(FormatTime(59.9) == "0:59");

    // Island bridge.
    Session qq = Make("QQMusic.exe", PlaybackState::Playing, 100);
    qq.sourceApp = "QQ音乐"; qq.title = "晴天"; qq.artist = "周杰伦";
    auto activity = ToIslandActivity(qq, 1000);
    CHECK(activity.id == "music:QQMusic.exe");
    CHECK(activity.kind == deskbrain::island::ActivityKind::Music);
    CHECK(activity.title == "晴天");
    CHECK(activity.subtitle == "周杰伦 · QQ音乐");
    CHECK(Near(activity.progress, 30.0 / 180.0));
    CHECK(activity.actionTarget == "QQMusic.exe" && activity.startedAt == 1000);
    qq.state = PlaybackState::Paused;
    CHECK(ToIslandActivity(qq, 1000).subtitle == "周杰伦 · 已暂停");
    qq.title.clear(); qq.artist.clear(); qq.durationSeconds = 0;
    activity = ToIslandActivity(qq, 1000);
    CHECK(activity.title == "QQ音乐" && activity.progress == -1);

    // Widget bridge.
    const auto widget = ToWidgetMusic(Make("x", PlaybackState::Playing, 1));
    CHECK(widget.state == deskbrain::widget_data::PlaybackState::Playing);
    CHECK(widget.positionSeconds == 30 && widget.durationSeconds == 180);
    CHECK(ToWidgetMusic(paused).state ==
          deskbrain::widget_data::PlaybackState::Paused);
    CHECK(ToWidgetMusic(Make("x", PlaybackState::Changing, 1)).state ==
          deskbrain::widget_data::PlaybackState::Stopped);
    return dbtest::Report("media_session");
}
