#pragma once
// Windows shell surfaces. State/logic lives in core (unit-tested on Linux);
// this layer owns HWNDs, painting and Win32 calls only.
#include "deskbrain/desktop_organizer.h"
#include "deskbrain/display_layout.h"
#include "deskbrain/dynamic_island.h"
#include "deskbrain/media_session.h"
#include "deskbrain/pack_manager.h"
#include "deskbrain/dynamic_wallpaper.h"
#include "deskbrain/plugin_registry.h"
#include "deskbrain/widget_layout.h"
#include "deskbrain/backup.h"
#include "deskbrain/profiles.h"
#include "deskbrain/settings.h"
#include "deskbrain/taskbar_policy.h"
#include <functional>
#include <string>
#include <vector>
namespace deskbrain::platform::windows {
struct ShellOptions {
    std::string dockEdge = "bottom"; // bottom|left|right
    int dockIconSize = 52;
    bool dockShowRunning = true;
    bool dockMagnification = true;
    bool taskbarAutoHide = false; // user opt-in only; Dock never forces it
    bool dynamicIsland = true;
    std::vector<std::string> pinnedApps;
};
ShellOptions OptionsFromSettings(const settings::Settings& s);

// All monitors with work areas and per-monitor DPI (virtual-screen coords).
std::vector<display::Monitor> EnumerateMonitors();

// Taskbar guard: enforces core taskbar_policy on the real taskbar.
// - Only native ABS_AUTOHIDE is ever applied; the taskbar is never SW_HIDE-n.
// - Before changing anything it records the user's original state to
//   %APPDATA%/DeskBrain/taskbar-recovery.json; Restore() (and the next
//   launch after a crash) puts the original state back.
// - Rescue() is the one-key "找回任务栏": visible + auto-hide off, now.
class TaskbarGuard {
public:
    bool Apply(const ShellOptions& options);
    bool Rescue();
    void Restore(); // exit path; safe to call repeatedly
    bool WeChanged() const { return weChanged_; }
private:
    taskbar::OriginalState original_{};
    bool weChanged_ = false;
    bool applied_ = false;
};

struct DockCallbacks {
    std::function<void()> onLaunchpad;
    std::function<void()> onRescueTaskbar;
    std::function<void(const std::string&)> onPinToggle;
};
// Real Dock: layered topmost window, GDI+ glass painting (chosen over
// Direct2D/WebView2 for zero extra runtime dependencies), running dots,
// separator, hover magnification, click activate/minimize, context menu.
class DockWindow {
public:
    bool Create(const ShellOptions& options, DockCallbacks callbacks);
    void Refresh(); // re-enumerate running apps, rebuild via core, repaint
    void SetOptions(const ShellOptions& options);
    void Destroy();
    void* Handle() const { return handle_; }
private:
    struct Impl;
    Impl* impl_ = nullptr;
    void* handle_ = nullptr; // HWND
};
// Launchpad: search box + app grid, keyboard navigation, core ranking.
class LaunchpadWindow {
public:
    bool Create(const ShellOptions& options);
    void Toggle();
    void Destroy();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};
// Settings persistence at %APPDATA%/DeskBrain/settings.json (core schema).
std::wstring AppDataDir();
settings::Settings LoadSettings();
bool SaveSettings(const settings::Settings& settings);
// HKCU Run-key autostart switch.
bool AutostartEnabled();
bool SetAutostart(bool enabled);

// Static wallpaper via documented SystemParametersInfo, plus dynamic
// (HTML+Canvas scene) hosting under the desktop icons: the host window is
// parented to Explorer's WorkerW (Progman 0x052C spawn + SHELLDLL_DefView
// sibling search, falling back to Progman itself), rendered with WebView2
// when its loader is present and falling back to the static wallpaper when
// it is not or anything fails. Playback follows core dynamic_wallpaper
// policy: fullscreen app / lock screen pause, battery degrades fps.
// NOT yet verified on a real Windows desktop (batch 3).
class WallpaperHost {
public:
    enum class Mode { None, DynamicWebView2, StaticFallback };
    bool SetWallpaper(const std::string& imagePath);
    bool StartDynamic(const std::string& sceneHtmlPath,
                      const std::string& fallbackImagePath,
                      const dynamic_wallpaper::Scene& scene,
                      const dynamic_wallpaper::Preferences& prefs);
    void StopDynamic();
    Mode CurrentMode() const { return mode_; }
    ~WallpaperHost();
private:
    struct Impl;
    Impl* impl_ = nullptr;
    Mode mode_ = Mode::None;
};
// Widget plugin host (batch 4, docs/PLUGIN_SDK.md): one layered window per
// component instance, WebView2 when its loader is present and a GDI
// placeholder card otherwise. Every bridge message is gated through core
// plugins::Registry::CanCallBridge (declared permission + enabled), drag
// moves snap through core widgets layout, and a crashed component reloads
// alone without touching the desktop, Dock or other widgets.
// NOT yet verified on a real Windows desktop.
class WidgetHost {
public:
    struct InstanceWindow {
        std::string instanceId;
        std::string pluginId;
        widgets::Placement placement;
        bool webView2 = false; // false = GDI placeholder fallback
    };
    bool Create(plugins::Registry* registry);
    bool AddInstance(const plugins::Instance& instance,
                     const std::string& entryHtmlPath);
    bool RemoveInstance(const std::string& instanceId);
    bool ReloadInstance(const std::string& instanceId); // crash isolation
    // Bridge gate + dispatch. Returns false when the registry denies the
    // method for this plugin; the page gets a rejected promise.
    bool HandleBridgeMessage(const std::string& instanceId,
                             const std::string& method,
                             const std::string& payloadJson);
    std::vector<InstanceWindow> Instances() const;
    void Destroy();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};
// Dynamic Island (batch 5): top-center layered pill driven by core
// island::Controller (priority queue, mini/compact/expanded states,
// hover expand, auto-collapse, fullscreen hide with call breakthrough).
// GDI+ capsule painting: waveform bars for music, progress ring for
// timer/download/charging, icon+text otherwise; click jumps to the
// primary activity's action target. Activity sources are callbacks the
// app feeds; music comes from MediaControl's OS media session (batch 7).
// NOT yet verified on a real Windows desktop.
class IslandWindow {
public:
    struct Callbacks {
        std::function<void(const std::string& actionTarget)> onClickJump;
    };
    bool Create(const ShellOptions& options, Callbacks callbacks);
    void UpsertActivity(const island::Activity& activity);
    void RemoveActivity(const std::string& id);
    // Convenience sources: countdown timer, download progress (host
    // reports bytes; core model stores 0..1), and music. ShowMusic with
    // a core media::Session is the real path (batch 7): the activity is
    // built by media::ToIslandActivity from the OS media session.
    void ShowMusic(const media::Session& session);
    void ShowMusic(const std::string& title, const std::string& artist,
                   double progress, const std::string& actionTarget);
    void ShowTimer(const std::string& label, double progress);
    void ShowDownload(const std::string& fileName, double progress);
    void ShowMessage(const std::string& title, const std::string& body);
    void Destroy();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};

// Desktop scan + Fences-style organizer windows (batch 5). Safety design:
// ScanDesktop only reads; PlanOrganize (core) only plans; moves execute
// solely from ExecutePlan after the user previewed and confirmed, system
// icons are never moved, and every execution returns an undo record the
// host persists. Double-clicking empty desktop toggles fence/icon
// visibility only -- the taskbar is never hidden (batch 2 rule stands).
// NOT yet verified on a real Windows desktop.
std::vector<organizer::DesktopItem> ScanDesktop(); // user + public desktop
// File names already inside a folder (for core conflict renaming).
std::vector<std::string> ScanFolderNames(const std::string& folderPath);
// Execute a user-confirmed plan; returns per-step success count and fills
// undoOut (persist it before moving, restore with ExecuteUndo).
int ExecutePlan(const organizer::OrganizePlan& plan,
                organizer::UndoRecord* undoOut);
int ExecuteUndo(const organizer::UndoRecord& undo);
class FenceWindow {
public:
    struct Callbacks {
        std::function<void(const std::string& fenceId,
                           const std::string& itemPath)> onItemMovedIn;
        std::function<void(const std::string& fenceId)> onToggleCollapsed;
        std::function<void()> onToggleIcons; // double-click empty desktop
    };
    bool Create(const organizer::Fence& fence,
                const std::vector<organizer::DesktopItem>& items,
                Callbacks callbacks);
    void Refresh(const organizer::Fence& fence,
                 const std::vector<organizer::DesktopItem>& items);
    void SetIconsVisible(bool visible); // fences only, never the taskbar
    void Destroy();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};

// Resource packs + local store (batch 6, docs/PACK_FORMAT.md). Offline
// only: a .dbpack is a zip file the user picks or drops in; the catalog
// is a local file, there is no server. Import flow: Inspect (parse +
// core validation + SHA-256 of every entry, nothing written) -> show
// the report incl. bundle permissions -> Install into
// %APPDATA%/DeskBrain/packs/<id> via a staging directory, registry
// persisted next to it. Stored zip entries only (pack_tool.py writes
// those); other compression is refused explicitly, never half-read.
// NOT yet verified on a real Windows desktop.
struct PackImportReport {
    bool ok = false;
    std::string packId, name, version, type;
    std::vector<std::string> problems;    // empty when ok
    std::vector<std::string> permissions; // bundle widget permissions
    std::string decision;                 // install/upgrade/conflict/...
    std::string installedPath;            // set after Install
};
class PackImporter {
public:
    PackImportReport Inspect(const std::wstring& dbpackPath);
    PackImportReport Install(const std::wstring& dbpackPath,
                             bool allowDowngrade = false);
    bool Uninstall(const std::string& packId); // dir + registry, clean
    std::vector<packs::InstalledPack> Installed();
    // Export the current theme as a theme .dbpack (stored zip).
    bool ExportCurrentTheme(const std::wstring& destDbpack,
                            const std::string& themeId,
                            const std::string& themeName,
                            const std::string& themeJson);
};
// File picker (comdlg32) filtered to *.dbpack; empty when cancelled.
std::wstring PickPackFile(void* ownerHwnd);
// Drag-and-drop: enable on a window, then pull .dbpack paths from the
// WM_DROPFILES handle (HDROP passed as void* to keep windows.h out).
void EnablePackDrop(void* hwnd);
std::vector<std::wstring> DroppedPackPaths(void* hDrop);

// Music + media center (batch 7). Reads the OS media sessions
// (GlobalSystemMediaTransportControls via C++/WinRT, Win10 1809+) that
// QQ音乐 / 网易云 / browsers already publish -- no platform-private API
// is touched. A worker thread owns the WinRT apartment and the session
// events; the UI thread only reads the cached core media::Session
// snapshot and issues transport commands. System volume goes through
// IAudioEndpointVolume (mmdeviceapi). Any failure (old Windows, no
// sessions, WinRT unavailable) degrades to "no session", never a crash.
// NOT yet verified on a real Windows desktop.
class MediaControl {
public:
    struct Callbacks {
        // Fired on the worker thread when the selected session changes
        // (track/state/source); the host marshals to its UI thread.
        std::function<void(const media::Session&)> onSessionChanged;
        std::function<void()> onSessionsCleared;
    };
    bool Start(Callbacks callbacks); // false = media sessions unavailable
    void Stop();
    bool Available() const;
    // Cached snapshot, ranked by core media::RankSessions (best first).
    std::vector<media::Session> Sessions() const;
    bool Current(media::Session* out) const; // false when nothing plays
    // Transport commands to the current session; each returns false
    // when there is no session or the source disallows the action.
    bool Play();
    bool Pause();
    bool Toggle();
    bool Next();
    bool Previous();
    bool Seek(double positionSeconds);
    // Cover art bytes of the current session (PNG/JPEG as published);
    // empty when the source provides none. Placeholder-grade: read on
    // demand, capped, never decoded here.
    std::vector<unsigned char> CoverBytes();
    // System volume (default render endpoint).
    media::VolumeState Volume() const;
    bool SetVolume(double level);
    bool StepVolume(int steps); // media-key stepping via core model
    bool ToggleMute();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};
// Settings center + backup/sync (batch 8, docs/BACKUP_SYNC.md). The
// window renders core settings::Catalog() -- group navigation, search,
// per-item controls, hotkey recording, profile switching -- so the UI
// can never offer a setting core would reject. Backup is a local
// .dbbackup zip (stored entries, SHA-256 manifest via core backup);
// sync copies settings/profiles/layouts to a user-picked folder (e.g.
// a OneDrive/坚果云 sync-drive folder) with three-way conflict
// detection. No account, no server, backups never contain credentials.
// NOT yet verified on a real Windows desktop.
struct BackupReport {
    bool ok = false;
    std::vector<std::string> lines; // human-readable steps / problems
};
// Profiles persist next to settings (%APPDATA%/DeskBrain/profiles.json).
profiles::ProfileStore LoadProfiles();
bool SaveProfiles(const profiles::ProfileStore& store);
// Export selected items (settings/layouts/pack+plugin lists/profiles)
// to a .dbbackup file. Layouts/lists are read from AppData when present.
BackupReport ExportBackup(const std::wstring& destDbbackup,
                          const backup::Selection& selection,
                          const settings::Settings& settings,
                          const profiles::ProfileStore& profiles);
// Import after core validation + hash verification. On success the
// restored settings/profiles are returned for the host to apply;
// merge policy merges settings keys instead of replacing wholesale.
BackupReport ImportBackup(const std::wstring& srcDbbackup,
                          backup::ConflictPolicy policy,
                          settings::Settings* settingsOut,
                          profiles::ProfileStore* profilesOut);
// Auto-backup restore points under %APPDATA%/DeskBrain/backups, pruned
// to the retention count from settings (manual exports never pruned).
bool CreateRestorePoint(const settings::Settings& settings,
                        const profiles::ProfileStore& profiles);
int PruneRestorePoints(int keep);
// One sync pass against settings.syncFolder (three-way via a state
// file in AppData). Conflict copies are kept, never overwritten.
BackupReport SyncToFolder(const settings::Settings& settings,
                          const profiles::ProfileStore& profiles);
class SettingsWindow {
public:
    struct Callbacks {
        std::function<void(const settings::Settings&)> onSettingsChanged;
        std::function<void()> onRescueTaskbar;
    };
    bool Create(void* instance, const settings::Settings& initial,
                Callbacks callbacks);
    void Show();
    void SetSettings(const settings::Settings& settings);
    // Host calls this on a timer (e.g. hourly) and at startup: creates
    // a restore point when auto-backup is due, then prunes.
    void MaybeAutoBackup();
    void Destroy();
private:
    struct Impl;
    Impl* impl_ = nullptr;
};
} // namespace deskbrain::platform::windows
