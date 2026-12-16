#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
// GlobalSystemMediaTransportControls via C++/WinRT (Windows SDK headers,
// Win10 1809+). DeskBrain reads the OS media session that QQ音乐 /
// 网易云 / browsers already publish; no platform-private API is used.
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Foundation.Collections.h>
#include <winrt/Windows.Media.Control.h>
#include <winrt/Windows.Storage.Streams.h>
// System volume: default render endpoint (mmdeviceapi/endpointvolume).
#include <objbase.h> // CoCreateInstance/IUnknown (LEAN_AND_MEAN)
#include <mmdeviceapi.h>
#include <endpointvolume.h>
#include <algorithm>
#include <atomic>
#include <cmath>
#include <cstdint>
#include <chrono>
#include <condition_variable>
#include <ctime>
#include <map>
#include <mutex>
#include <string>
#include <thread>
#include <utility>
#include <vector>
namespace deskbrain::platform::windows {
namespace {
using namespace winrt::Windows::Media::Control;
namespace streams = winrt::Windows::Storage::Streams;

std::string Narrow(const winrt::hstring& wide) {
    if (wide.empty()) return {};
    const int size = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1,
                                         nullptr, 0, nullptr, nullptr);
    if (size <= 0) return {};
    std::string utf8(static_cast<size_t>(size), '\0');
    WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, utf8.data(), size,
                        nullptr, nullptr);
    utf8.pop_back();
    return utf8;
}
std::int64_t NowSeconds() { return static_cast<std::int64_t>(std::time(nullptr)); }
double SpanSeconds(const winrt::Windows::Foundation::TimeSpan& span) {
    return std::chrono::duration<double>(span).count();
}
// Display-only heuristic: the session id stays the raw app user model id.
std::string FriendlySourceName(const std::string& id) {
    auto contains = [&id](const char* needle) {
        return id.find(needle) != std::string::npos;
    };
    if (contains("QQMusic") || contains("qqmusic")) return "QQ音乐";
    if (contains("cloudmusic") || contains("Netease")) return "网易云音乐";
    if (contains("Spotify")) return "Spotify";
    if (contains("chrome")) return "Chrome";
    if (contains("msedge")) return "Edge";
    if (contains("firefox")) return "Firefox";
    std::string name = id;
    const auto slash = name.find_last_of("\\/");
    if (slash != std::string::npos) name = name.substr(slash + 1);
    if (name.size() > 4 && name.substr(name.size() - 4) == ".exe")
        name = name.substr(0, name.size() - 4);
    return name.empty() ? id : name;
}
media::PlaybackState MapState(GlobalSystemMediaTransportControlsSessionPlaybackStatus status) {
    switch (status) {
        case GlobalSystemMediaTransportControlsSessionPlaybackStatus::Playing:
            return media::PlaybackState::Playing;
        case GlobalSystemMediaTransportControlsSessionPlaybackStatus::Paused:
            return media::PlaybackState::Paused;
        case GlobalSystemMediaTransportControlsSessionPlaybackStatus::Changing:
            return media::PlaybackState::Changing;
        case GlobalSystemMediaTransportControlsSessionPlaybackStatus::Opened:
            return media::PlaybackState::Opened;
        case GlobalSystemMediaTransportControlsSessionPlaybackStatus::Closed:
            return media::PlaybackState::Closed;
        default:
            return media::PlaybackState::Stopped;
    }
}

// Endpoint-volume GUIDs spelled out so no INITGUID/uuid.lib guessing:
// CLSID_MMDeviceEnumerator, IID_IMMDeviceEnumerator, IID_IAudioEndpointVolume.
const CLSID kClsidMMDeviceEnumerator = {
    0xBCDE0395, 0xE52F, 0x467C, {0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}};
const IID kIidMMDeviceEnumerator = {
    0xA95664D2, 0x9614, 0x4F35, {0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}};
const IID kIidAudioEndpointVolume = {
    0x5CDF2C82, 0x841E, 0x4546, {0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}};

struct ComPtr {
    IUnknown* ptr = nullptr;
    ~ComPtr() { if (ptr) ptr->Release(); }
    template <typename T> T* As() const { return static_cast<T*>(ptr); }
};
// Fresh lookup per call: follows default-device changes, no stale cache.
// Caller thread must have COM initialized (the app host does).
bool EndpointVolume(ComPtr& volumeOut) {
    ComPtr enumerator;
    if (FAILED(CoCreateInstance(kClsidMMDeviceEnumerator, nullptr,
                                CLSCTX_ALL, kIidMMDeviceEnumerator,
                                reinterpret_cast<void**>(&enumerator.ptr))))
        return false;
    ComPtr device;
    if (FAILED(enumerator.As<IMMDeviceEnumerator>()->GetDefaultAudioEndpoint(
            eRender, eMultimedia,
            reinterpret_cast<IMMDevice**>(&device.ptr))))
        return false;
    return SUCCEEDED(device.As<IMMDevice>()->Activate(
        kIidAudioEndpointVolume, CLSCTX_ALL, nullptr,
        reinterpret_cast<void**>(&volumeOut.ptr)));
}
} // namespace

struct MediaControl::Impl {
    Callbacks callbacks;
    std::thread worker;
    std::atomic<bool> stop{false};
    std::atomic<bool> available{false};
    std::mutex wakeMutex;
    std::condition_variable wakeCv;
    bool wakePending = false;
    // Init handshake so Start() can report unavailable synchronously.
    std::mutex initMutex;
    std::condition_variable initCv;
    bool initDone = false;
    bool initOk = false;
    // Cached snapshot (guarded by cacheMutex).
    std::mutex cacheMutex;
    std::vector<media::Session> sessions;
    GlobalSystemMediaTransportControlsSession currentSession{nullptr};
    // Worker-thread-only state.
    GlobalSystemMediaTransportControlsSessionManager manager{nullptr};
    winrt::event_token sessionsChangedToken{};
    winrt::event_token currentChangedToken{};
    struct Registered {
        GlobalSystemMediaTransportControlsSession session{nullptr};
        winrt::event_token mediaToken{};
        winrt::event_token playbackToken{};
        winrt::event_token timelineToken{};
    };
    std::map<std::string, Registered> registered;
    std::map<std::string, std::int64_t> lastActiveById;
    std::map<std::string, std::string> lastSignatureById;
    media::Session lastNotified;
    bool hasNotified = false;

    void Wake() {
        {
            std::lock_guard lock(wakeMutex);
            wakePending = true;
        }
        wakeCv.notify_all();
    }
    void FinishInit(bool ok) {
        {
            std::lock_guard lock(initMutex);
            initDone = true;
            initOk = ok;
        }
        initCv.notify_all();
    }
    void SyncRegistrations(
        const std::vector<GlobalSystemMediaTransportControlsSession>& live) {
        std::map<std::string, GlobalSystemMediaTransportControlsSession> byId;
        for (const auto& session : live)
            byId[Narrow(session.SourceAppUserModelId())] = session;
        for (auto it = registered.begin(); it != registered.end();) {
            if (byId.count(it->first)) { ++it; continue; }
            try {
                it->second.session.MediaPropertiesChanged(it->second.mediaToken);
                it->second.session.PlaybackInfoChanged(it->second.playbackToken);
                it->second.session.TimelinePropertiesChanged(
                    it->second.timelineToken);
            } catch (...) {}
            it = registered.erase(it);
        }
        for (const auto& [id, session] : byId) {
            if (registered.count(id)) continue;
            Registered entry;
            entry.session = session;
            auto wake = [this](auto&&, auto&&) { Wake(); };
            entry.mediaToken = session.MediaPropertiesChanged(wake);
            entry.playbackToken = session.PlaybackInfoChanged(wake);
            entry.timelineToken = session.TimelinePropertiesChanged(wake);
            registered.emplace(id, entry);
        }
    }
    media::Session ReadSession(
        const GlobalSystemMediaTransportControlsSession& session,
        const std::string& currentId) {
        media::Session out;
        out.id = Narrow(session.SourceAppUserModelId());
        out.sourceApp = FriendlySourceName(out.id);
        out.isCurrent = !currentId.empty() && out.id == currentId;
        const auto info = session.GetPlaybackInfo();
        out.state = MapState(info.PlaybackStatus());
        const auto controls = info.Controls();
        out.controls.play = controls.IsPlayEnabled();
        out.controls.pause = controls.IsPauseEnabled();
        out.controls.next = controls.IsNextEnabled();
        out.controls.previous = controls.IsPreviousEnabled();
        out.controls.seek = controls.IsPlaybackPositionEnabled();
        if (const auto rate = info.PlaybackRate()) out.playbackRate = rate.Value();
        const auto timeline = session.GetTimelineProperties();
        out.durationSeconds = std::max(
            0.0, SpanSeconds(timeline.EndTime()) - SpanSeconds(timeline.StartTime()));
        double position = SpanSeconds(timeline.Position());
        if (out.state == media::PlaybackState::Playing) {
            // Position is as of LastUpdatedTime; extrapolate to now.
            const double stale = std::chrono::duration<double>(
                winrt::clock::now() - timeline.LastUpdatedTime()).count();
            if (stale > 0) position += stale * out.playbackRate;
        }
        out.positionSeconds = std::max(0.0, position);
        if (out.durationSeconds > 0)
            out.positionSeconds = std::min(out.positionSeconds, out.durationSeconds);
        try {
            const auto props = session.TryGetMediaPropertiesAsync().get();
            if (props) {
                out.title = Narrow(props.Title());
                out.artist = Narrow(props.Artist());
                out.album = Narrow(props.AlbumTitle());
            }
        } catch (...) {} // metadata is best-effort; state still reports
        const std::string signature =
            out.title + "|" + out.artist + "|" + media::ToString(out.state);
        if (lastSignatureById[out.id] != signature) {
            lastSignatureById[out.id] = signature;
            lastActiveById[out.id] = NowSeconds();
        }
        out.lastActiveAt = lastActiveById[out.id];
        return out;
    }
    void Refresh() {
        std::vector<GlobalSystemMediaTransportControlsSession> live;
        for (const auto& session : manager.GetSessions()) live.push_back(session);
        SyncRegistrations(live);
        std::string currentId;
        GlobalSystemMediaTransportControlsSession osCurrent{nullptr};
        try {
            osCurrent = manager.GetCurrentSession();
            if (osCurrent) currentId = Narrow(osCurrent.SourceAppUserModelId());
        } catch (...) {}
        std::vector<media::Session> snapshot;
        for (const auto& session : live) {
            try { snapshot.push_back(ReadSession(session, currentId)); }
            catch (...) {} // a dying session must not kill the refresh
        }
        snapshot = media::RankSessions(snapshot);
        const auto selected = media::SelectCurrent(snapshot);
        GlobalSystemMediaTransportControlsSession selectedObject{nullptr};
        if (selected)
            for (const auto& session : live)
                if (Narrow(session.SourceAppUserModelId()) == selected->id)
                    selectedObject = session;
        {
            std::lock_guard lock(cacheMutex);
            sessions = snapshot;
            currentSession = selectedObject;
        }
        // Notify on track/state/source change, and about once a second
        // while playing so island/media-center progress stays fresh.
        bool notify = false;
        if (selected && !hasNotified) notify = true;
        if (selected && hasNotified &&
            (selected->id != lastNotified.id ||
             selected->title != lastNotified.title ||
             selected->artist != lastNotified.artist ||
             selected->state != lastNotified.state ||
             std::abs(selected->positionSeconds - lastNotified.positionSeconds) >= 0.9))
            notify = true;
        if (notify && selected) {
            lastNotified = *selected;
            hasNotified = true;
            if (callbacks.onSessionChanged) callbacks.onSessionChanged(*selected);
        } else if (!selected && hasNotified) {
            hasNotified = false;
            if (callbacks.onSessionsCleared) callbacks.onSessionsCleared();
        }
    }
    void WorkerMain() {
        try {
            winrt::init_apartment(winrt::apartment_type::multi_threaded);
        } catch (...) {
            FinishInit(false);
            return;
        }
        try {
            manager = GlobalSystemMediaTransportControlsSessionManager::
                RequestAsync().get();
        } catch (...) {
            manager = nullptr; // pre-1809 or WinRT unavailable: degrade
        }
        if (!manager) {
            FinishInit(false);
            winrt::uninit_apartment();
            return;
        }
        available = true;
        auto wake = [this](auto&&, auto&&) { Wake(); };
        sessionsChangedToken = manager.SessionsChanged(wake);
        currentChangedToken = manager.CurrentSessionChanged(wake);
        FinishInit(true);
        while (!stop) {
            try { Refresh(); } catch (...) {}
            std::unique_lock lock(wakeMutex);
            wakeCv.wait_for(lock, std::chrono::seconds(1),
                            [this] { return stop.load() || wakePending; });
            wakePending = false;
        }
        try {
            manager.SessionsChanged(sessionsChangedToken);
            manager.CurrentSessionChanged(currentChangedToken);
            SyncRegistrations({});
        } catch (...) {}
        manager = nullptr;
        winrt::uninit_apartment();
    }
    // Transport dispatch: fire-and-forget async, never blocks the caller.
    template <typename Fn>
    bool Dispatch(Fn&& fn) {
        GlobalSystemMediaTransportControlsSession session{nullptr};
        {
            std::lock_guard lock(cacheMutex);
            session = currentSession;
        }
        if (!session) return false;
        try {
            fn(session);
            Wake();
            return true;
        } catch (...) {
            return false;
        }
    }
    bool CachedCurrent(media::Session* out) const {
        std::lock_guard lock(const_cast<std::mutex&>(cacheMutex));
        if (sessions.empty()) return false;
        if (out) *out = sessions.front();
        return true;
    }
};

bool MediaControl::Start(Callbacks callbacks) {
    if (impl_) return impl_->available.load();
    impl_ = new Impl();
    impl_->callbacks = std::move(callbacks);
    impl_->worker = std::thread([this] { impl_->WorkerMain(); });
    std::unique_lock lock(impl_->initMutex);
    impl_->initCv.wait_for(lock, std::chrono::seconds(3),
                           [this] { return impl_->initDone; });
    return impl_->initOk;
}
void MediaControl::Stop() {
    if (!impl_) return;
    impl_->stop = true;
    impl_->Wake();
    if (impl_->worker.joinable()) impl_->worker.join();
    delete impl_;
    impl_ = nullptr;
}
bool MediaControl::Available() const {
    return impl_ && impl_->available.load();
}
std::vector<media::Session> MediaControl::Sessions() const {
    if (!impl_) return {};
    std::lock_guard lock(impl_->cacheMutex);
    return impl_->sessions;
}
bool MediaControl::Current(media::Session* out) const {
    return impl_ && impl_->CachedCurrent(out);
}
bool MediaControl::Play() {
    media::Session current;
    if (!Current(&current) ||
        !media::IsActionEnabled(current, media::TransportAction::Play))
        return false;
    return impl_->Dispatch(
        [](const GlobalSystemMediaTransportControlsSession& s) {
            s.TryPlayAsync();
        });
}
bool MediaControl::Pause() {
    media::Session current;
    if (!Current(&current) ||
        !media::IsActionEnabled(current, media::TransportAction::Pause))
        return false;
    return impl_->Dispatch(
        [](const GlobalSystemMediaTransportControlsSession& s) {
            s.TryPauseAsync();
        });
}
bool MediaControl::Toggle() {
    media::Session current;
    if (!Current(&current)) return false;
    const auto action = media::ToggleAction(current);
    if (!action) return false;
    return *action == media::TransportAction::Pause ? Pause() : Play();
}
bool MediaControl::Next() {
    media::Session current;
    if (!Current(&current) ||
        !media::IsActionEnabled(current, media::TransportAction::Next))
        return false;
    return impl_->Dispatch(
        [](const GlobalSystemMediaTransportControlsSession& s) {
            s.TrySkipNextAsync();
        });
}
bool MediaControl::Previous() {
    media::Session current;
    if (!Current(&current) ||
        !media::IsActionEnabled(current, media::TransportAction::Previous))
        return false;
    return impl_->Dispatch(
        [](const GlobalSystemMediaTransportControlsSession& s) {
            s.TrySkipPreviousAsync();
        });
}
bool MediaControl::Seek(double positionSeconds) {
    media::Session current;
    if (!Current(&current) || !current.controls.seek) return false;
    const double target = media::SeekTo(current, positionSeconds).positionSeconds;
    const auto ticks = static_cast<std::int64_t>(target * 10000000.0);
    return impl_->Dispatch(
        [ticks](const GlobalSystemMediaTransportControlsSession& s) {
            s.TryChangePlaybackPositionAsync(ticks);
        });
}
std::vector<unsigned char> MediaControl::CoverBytes() {
    // Blocking read of the thumbnail stream; call off the UI thread.
    if (!impl_) return {};
    GlobalSystemMediaTransportControlsSession session{nullptr};
    {
        std::lock_guard lock(impl_->cacheMutex);
        session = impl_->currentSession;
    }
    if (!session) return {};
    try {
        const auto props = session.TryGetMediaPropertiesAsync().get();
        if (!props || !props.Thumbnail()) return {};
        const auto stream = props.Thumbnail().OpenReadAsync().get();
        if (!stream) return {};
        const auto size = stream.Size();
        constexpr std::uint64_t kMaxCoverBytes = 4ull * 1024 * 1024;
        if (size == 0 || size > kMaxCoverBytes) return {};
        streams::DataReader reader(stream);
        reader.LoadAsync(static_cast<std::uint32_t>(size)).get();
        std::vector<unsigned char> bytes(static_cast<size_t>(size));
        reader.ReadBytes(winrt::array_view<unsigned char>(
            bytes.data(), bytes.data() + bytes.size()));
        return bytes;
    } catch (...) {
        return {};
    }
}
media::VolumeState MediaControl::Volume() const {
    media::VolumeState out;
    ComPtr volume;
    if (!EndpointVolume(volume)) return out;
    float level = 0;
    BOOL muted = FALSE;
    if (SUCCEEDED(volume.As<IAudioEndpointVolume>()
                      ->GetMasterVolumeLevelScalar(&level)))
        out.level = level;
    if (SUCCEEDED(volume.As<IAudioEndpointVolume>()->GetMute(&muted)))
        out.muted = muted != FALSE;
    return media::ClampVolume(out);
}
bool MediaControl::SetVolume(double level) {
    const auto target = media::SetVolume(Volume(), level);
    ComPtr volume;
    if (!EndpointVolume(volume)) return false;
    auto* endpoint = volume.As<IAudioEndpointVolume>();
    bool ok = SUCCEEDED(endpoint->SetMasterVolumeLevelScalar(
        static_cast<float>(target.level), nullptr));
    if (ok && !target.muted) endpoint->SetMute(FALSE, nullptr);
    return ok;
}
bool MediaControl::StepVolume(int steps) {
    const auto target = media::StepVolume(Volume(), steps);
    ComPtr volume;
    if (!EndpointVolume(volume)) return false;
    auto* endpoint = volume.As<IAudioEndpointVolume>();
    bool ok = SUCCEEDED(endpoint->SetMasterVolumeLevelScalar(
        static_cast<float>(target.level), nullptr));
    if (ok) endpoint->SetMute(target.muted ? TRUE : FALSE, nullptr);
    return ok;
}
bool MediaControl::ToggleMute() {
    const auto target = media::ToggleMute(Volume());
    ComPtr volume;
    if (!EndpointVolume(volume)) return false;
    return SUCCEEDED(volume.As<IAudioEndpointVolume>()->SetMute(
        target.muted ? TRUE : FALSE, nullptr));
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool MediaControl::Start(Callbacks) { return false; }
void MediaControl::Stop() {}
bool MediaControl::Available() const { return false; }
std::vector<media::Session> MediaControl::Sessions() const { return {}; }
bool MediaControl::Current(media::Session*) const { return false; }
bool MediaControl::Play() { return false; }
bool MediaControl::Pause() { return false; }
bool MediaControl::Toggle() { return false; }
bool MediaControl::Next() { return false; }
bool MediaControl::Previous() { return false; }
bool MediaControl::Seek(double) { return false; }
std::vector<unsigned char> MediaControl::CoverBytes() { return {}; }
media::VolumeState MediaControl::Volume() const { return {}; }
bool MediaControl::SetVolume(double) { return false; }
bool MediaControl::StepVolume(int) { return false; }
bool MediaControl::ToggleMute() { return false; }
} // namespace deskbrain::platform::windows
#endif
