// DeskBrain app host (Windows). Owns process lifetime only: single instance,
// DPI awareness, tray icon/menu, global hotkeys, settings window, and the
// taskbar guard's restore-on-exit. All logic lives in core/platform.
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include "shell.h"
#include <algorithm>
namespace {
using namespace deskbrain::platform::windows;
using deskbrain::settings::Settings;
constexpr UINT kTrayMessage = WM_APP + 1;
constexpr UINT kMediaSessionMessage = WM_APP + 2; // lParam: media::Session*
constexpr UINT kMediaClearedMessage = WM_APP + 3;
constexpr int kHotkeyLaunchpad = 1;
constexpr int kHotkeyRescue = 2;
// Media keys (batch 7): RegisterHotKey captures them, so forwarding to
// the current OS media session happens exactly once (no double-skip).
// Volume keys step the endpoint volume via core media::StepVolume; the
// system volume OSD will not show while DeskBrain owns the keys.
constexpr int kHotkeyMediaToggle = 3;
constexpr int kHotkeyMediaNext = 4;
constexpr int kHotkeyMediaPrev = 5;
constexpr int kHotkeyVolumeUp = 6;
constexpr int kHotkeyVolumeDown = 7;
constexpr int kHotkeyVolumeMute = 8;
enum MenuId { kMenuSettings = 10, kMenuLaunchpad, kMenuRescue, kMenuAutostart, kMenuMediaToggle, kMenuExit };
enum ControlId { kCtlAutoHide = 100, kCtlMagnify, kCtlAutostart, kCtlRescue, kCtlClose };

struct App {
    HINSTANCE instance = nullptr;
    HWND host = nullptr;       // hidden message/tray window
    HWND settingsWindow = nullptr;
    Settings settings;
    ShellOptions options;
    TaskbarGuard taskbarGuard;
    DockWindow dock;
    LaunchpadWindow launchpad;
    IslandWindow island;
    MediaControl media;
    std::string islandMusicId; // activity id to remove when sessions clear
    NOTIFYICONDATAW tray{};

    void ApplySettings() {
        options = OptionsFromSettings(settings);
        taskbarGuard.Apply(options);
        dock.SetOptions(options);
        SaveSettings(settings);
    }
    void RescueTaskbar() {
        taskbarGuard.Rescue();
        settings.taskbarAutoHide = false;
        options.taskbarAutoHide = false;
        SaveSettings(settings);
    }
    void TogglePin(const std::string& path) {
        auto& pinned = settings.pinnedApps;
        const auto found = std::find(pinned.begin(), pinned.end(), path);
        if (found == pinned.end()) pinned.push_back(path);
        else pinned.erase(found);
        ApplySettings();
    }
    void ShowSettings() {
        if (settingsWindow) { SetForegroundWindow(settingsWindow); return; }
        settingsWindow = CreateWindowExW(0, L"DeskBrainSettings", L"DeskBrain 设置",
            WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU, CW_USEDEFAULT, CW_USEDEFAULT,
            420, 320, nullptr, nullptr, instance, this);
        if (!settingsWindow) return;
        auto button = [&](const wchar_t* text, int id, int y, bool check) {
            const HWND ctl = CreateWindowExW(0, L"BUTTON", text,
                WS_CHILD | WS_VISIBLE | (check ? BS_AUTOCHECKBOX : BS_PUSHBUTTON),
                24, y, 360, 32, settingsWindow,
                reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)), instance, nullptr);
            if (check) SendMessageW(ctl, BM_SETCHECK, BST_CHECKED, 0);
            return ctl;
        };
        button(L"任务栏自动隐藏（原生，鼠标到边缘必现）", kCtlAutoHide, 24,
               settings.taskbarAutoHide);
        button(L"Dock 图标放大镜", kCtlMagnify, 68, settings.dockMagnification);
        button(L"开机自启", kCtlAutostart, 112, AutostartEnabled());
        button(L"找回任务栏（立即恢复显示）", kCtlRescue, 168, false);
        button(L"关闭", kCtlClose, 216, false);
        ShowWindow(settingsWindow, SW_SHOW);
    }
    void TrayMenu() {
        HMENU menu = CreatePopupMenu();
        AppendMenuW(menu, MF_STRING, kMenuLaunchpad, L"打开启动台\tCtrl+Alt+L");
        AppendMenuW(menu, MF_STRING, kMenuSettings, L"设置");
        AppendMenuW(menu, MF_STRING, kMenuRescue, L"找回任务栏\tCtrl+Alt+T");
        AppendMenuW(menu, MF_STRING, kMenuMediaToggle, L"播放/暂停\t媒体键");
        AppendMenuW(menu, MF_STRING | (AutostartEnabled() ? MF_CHECKED : 0),
                    kMenuAutostart, L"开机自启");
        AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
        AppendMenuW(menu, MF_STRING, kMenuExit, L"退出 DeskBrain");
        POINT cursor{}; GetCursorPos(&cursor);
        SetForegroundWindow(host);
        TrackPopupMenu(menu, TPM_RIGHTBUTTON, cursor.x, cursor.y, 0, host, nullptr);
        DestroyMenu(menu);
    }
    void Command(int id) {
        switch (id) {
        case kMenuSettings: ShowSettings(); break;
        case kMenuLaunchpad: launchpad.Toggle(); break;
        case kMenuRescue: RescueTaskbar(); break;
        case kMenuAutostart: SetAutostart(!AutostartEnabled()); break;
        case kMenuMediaToggle: media.Toggle(); break;
        case kMenuExit: DestroyWindow(host); break;
        case kCtlAutoHide:
            settings.taskbarAutoHide = !settings.taskbarAutoHide; ApplySettings(); break;
        case kCtlMagnify:
            settings.dockMagnification = !settings.dockMagnification; ApplySettings(); break;
        case kCtlAutostart: SetAutostart(!AutostartEnabled()); break;
        case kCtlRescue: RescueTaskbar(); break;
        case kCtlClose:
            if (settingsWindow) DestroyWindow(settingsWindow);
            break;
        }
    }
    LRESULT Handle(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        switch (msg) {
        case kTrayMessage:
            if (LOWORD(lp) == WM_RBUTTONUP || LOWORD(lp) == WM_LBUTTONUP) TrayMenu();
            return 0;
        case WM_HOTKEY:
            if (wp == kHotkeyLaunchpad) launchpad.Toggle();
            if (wp == kHotkeyRescue) RescueTaskbar();
            if (wp == kHotkeyMediaToggle) media.Toggle();
            if (wp == kHotkeyMediaNext) media.Next();
            if (wp == kHotkeyMediaPrev) media.Previous();
            if (wp == kHotkeyVolumeUp) media.StepVolume(1);
            if (wp == kHotkeyVolumeDown) media.StepVolume(-1);
            if (wp == kHotkeyVolumeMute) media.ToggleMute();
            return 0;
        case kMediaSessionMessage: {
            // Posted from MediaControl's worker thread; we own the copy.
            auto* session = reinterpret_cast<deskbrain::media::Session*>(lp);
            if (session) {
                islandMusicId = "music:" + session->id;
                island.ShowMusic(*session);
                delete session;
            }
            return 0;
        }
        case kMediaClearedMessage:
            if (!islandMusicId.empty()) island.RemoveActivity(islandMusicId);
            islandMusicId.clear();
            return 0;
        case WM_COMMAND:
            Command(LOWORD(wp));
            return 0;
        case WM_CLOSE:
            if (hwnd == settingsWindow) { DestroyWindow(hwnd); return 0; }
            return DefWindowProcW(hwnd, msg, wp, lp);
        case WM_DESTROY:
            if (hwnd == settingsWindow) { settingsWindow = nullptr; return 0; }
            PostQuitMessage(0);
            return 0;
        default:
            return DefWindowProcW(hwnd, msg, wp, lp);
        }
    }
    static LRESULT CALLBACK Proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        App* app = nullptr;
        if (msg == WM_NCCREATE) {
            const auto* create = reinterpret_cast<CREATESTRUCTW*>(lp);
            app = static_cast<App*>(create->lpCreateParams);
            SetWindowLongPtrW(hwnd, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(app));
        } else {
            app = reinterpret_cast<App*>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        }
        if (app) return app->Handle(hwnd, msg, wp, lp);
        return DefWindowProcW(hwnd, msg, wp, lp);
    }
};
} // namespace

int WINAPI wWinMain(HINSTANCE instance, HINSTANCE, PWSTR, int) {
    // Single instance: a second launch just exits (tray/hotkeys already live).
    HANDLE mutex = CreateMutexW(nullptr, TRUE, L"DeskBrain.SingleInstance");
    if (!mutex || GetLastError() == ERROR_ALREADY_EXISTS) return 0;
    SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
    CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

    App app;
    app.instance = instance;
    app.settings = LoadSettings();
    app.options = OptionsFromSettings(app.settings);

    WNDCLASSW hostClass{};
    hostClass.lpfnWndProc = App::Proc;
    hostClass.hInstance = instance;
    hostClass.lpszClassName = L"DeskBrainHost";
    RegisterClassW(&hostClass);
    WNDCLASSW settingsClass = hostClass;
    settingsClass.lpszClassName = L"DeskBrainSettings";
    settingsClass.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    settingsClass.hbrBackground = reinterpret_cast<HBRUSH>(COLOR_WINDOW + 1);
    RegisterClassW(&settingsClass);

    app.host = CreateWindowExW(0, hostClass.lpszClassName, L"DeskBrain",
                               WS_POPUP, 0, 0, 0, 0, nullptr, nullptr, instance, &app);
    if (!app.host) return 1;

    // Taskbar first: crash recovery + policy apply before any surface shows.
    app.taskbarGuard.Apply(app.options);

    DockCallbacks callbacks;
    callbacks.onLaunchpad = [&app] { app.launchpad.Toggle(); };
    callbacks.onRescueTaskbar = [&app] { app.RescueTaskbar(); };
    callbacks.onPinToggle = [&app](const std::string& path) { app.TogglePin(path); };
    app.launchpad.Create(app.options);
    app.dock.Create(app.options, callbacks);
    if (app.options.dynamicIsland) {
        IslandWindow::Callbacks islandCallbacks;
        islandCallbacks.onClickJump = [](const std::string&) {
            // TODO(batch 7+): activate the source app window by id.
        };
        app.island.Create(app.options, islandCallbacks);
    }
    // OS media sessions -> island music activity. Unavailable (old
    // Windows / no WinRT) simply means no music activity, never a crash.
    MediaControl::Callbacks mediaCallbacks;
    mediaCallbacks.onSessionChanged =
        [&app](const deskbrain::media::Session& session) {
            auto* copy = new deskbrain::media::Session(session);
            if (!PostMessageW(app.host, kMediaSessionMessage, 0,
                              reinterpret_cast<LPARAM>(copy)))
                delete copy; // host already gone (shutdown race)
        };
    mediaCallbacks.onSessionsCleared = [&app] {
        PostMessageW(app.host, kMediaClearedMessage, 0, 0);
    };
    app.media.Start(mediaCallbacks);

    app.tray.cbSize = sizeof(app.tray);
    app.tray.hWnd = app.host;
    app.tray.uID = 1;
    app.tray.uFlags = NIF_ICON | NIF_MESSAGE | NIF_TIP;
    app.tray.uCallbackMessage = kTrayMessage;
    app.tray.hIcon = LoadIconW(nullptr, IDI_APPLICATION);
    wcscpy_s(app.tray.szTip, L"DeskBrain");
    Shell_NotifyIconW(NIM_ADD, &app.tray);

    RegisterHotKey(app.host, kHotkeyLaunchpad, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT, 'L');
    RegisterHotKey(app.host, kHotkeyRescue, MOD_CONTROL | MOD_ALT | MOD_NOREPEAT, 'T');
    RegisterHotKey(app.host, kHotkeyMediaToggle, MOD_NOREPEAT, VK_MEDIA_PLAY_PAUSE);
    RegisterHotKey(app.host, kHotkeyMediaNext, MOD_NOREPEAT, VK_MEDIA_NEXT_TRACK);
    RegisterHotKey(app.host, kHotkeyMediaPrev, MOD_NOREPEAT, VK_MEDIA_PREV_TRACK);
    RegisterHotKey(app.host, kHotkeyVolumeUp, MOD_NOREPEAT, VK_VOLUME_UP);
    RegisterHotKey(app.host, kHotkeyVolumeDown, MOD_NOREPEAT, VK_VOLUME_DOWN);
    RegisterHotKey(app.host, kHotkeyVolumeMute, MOD_NOREPEAT, VK_VOLUME_MUTE);

    MSG msg{};
    while (GetMessageW(&msg, nullptr, 0, 0) > 0) {
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
    }

    UnregisterHotKey(app.host, kHotkeyLaunchpad);
    UnregisterHotKey(app.host, kHotkeyRescue);
    UnregisterHotKey(app.host, kHotkeyMediaToggle);
    UnregisterHotKey(app.host, kHotkeyMediaNext);
    UnregisterHotKey(app.host, kHotkeyMediaPrev);
    UnregisterHotKey(app.host, kHotkeyVolumeUp);
    UnregisterHotKey(app.host, kHotkeyVolumeDown);
    UnregisterHotKey(app.host, kHotkeyVolumeMute);
    Shell_NotifyIconW(NIM_DELETE, &app.tray);
    app.media.Stop();
    app.island.Destroy();
    app.dock.Destroy();
    app.launchpad.Destroy();
    app.taskbarGuard.Restore(); // always hand the taskbar back as we found it
    CoUninitialize();
    ReleaseMutex(mutex);
    CloseHandle(mutex);
    return 0;
}
