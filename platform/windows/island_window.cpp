#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <objidl.h>
#include <gdiplus.h>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <ctime>
#include <utility>
#include <string>
namespace deskbrain::platform::windows {
namespace {
std::wstring Widen(const std::string& utf8) {
    const int size = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, nullptr, 0);
    if (size <= 0) return {};
    std::wstring wide(static_cast<size_t>(size), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, wide.data(), size);
    wide.pop_back();
    return wide;
}
std::int64_t NowSeconds() { return static_cast<std::int64_t>(std::time(nullptr)); }
// Heuristic fullscreen check: foreground window covers its whole monitor.
// (Games/video; the shell desktop itself is excluded by class name.)
bool ForegroundIsFullscreen() {
    HWND fg = GetForegroundWindow();
    if (!fg) return false;
    wchar_t cls[64]{};
    GetClassNameW(fg, cls, 64);
    if (wcscmp(cls, L"Progman") == 0 || wcscmp(cls, L"WorkerW") == 0 ||
        wcscmp(cls, L"Shell_TrayWnd") == 0)
        return false;
    RECT rect{};
    if (!GetWindowRect(fg, &rect)) return false;
    HMONITOR monitor = MonitorFromWindow(fg, MONITOR_DEFAULTTONEAREST);
    MONITORINFO info{sizeof(info)};
    if (!GetMonitorInfoW(monitor, &info)) return false;
    return rect.left <= info.rcMonitor.left && rect.top <= info.rcMonitor.top &&
           rect.right >= info.rcMonitor.right &&
           rect.bottom >= info.rcMonitor.bottom;
}
const wchar_t* KindGlyph(island::ActivityKind kind) {
    switch (kind) {
        case island::ActivityKind::Music: return L"♪";
        case island::ActivityKind::Timer: return L"◷";
        case island::ActivityKind::Download: return L"↓";
        case island::ActivityKind::Charging: return L"⚡";
        case island::ActivityKind::Notification: return L"✉";
        case island::ActivityKind::Call: return L"☎";
        case island::ActivityKind::System: return L"●";
    }
    return L"●";
}
} // namespace

struct IslandWindow::Impl {
    island::Controller controller;
    Callbacks callbacks;
    HWND hwnd = nullptr;
    ULONG_PTR gdiplusToken = 0;
    island::Presentation presentation;
    int wavePhase = 0;
    bool trackingHover = false;

    display::Monitor PrimaryMonitor() {
        for (const auto& m : EnumerateMonitors())
            if (m.primary) return m;
        return display::Monitor{{0, 0, GetSystemMetrics(SM_CXSCREEN),
                                  GetSystemMetrics(SM_CYSCREEN)},
                                 {0, 0, GetSystemMetrics(SM_CXSCREEN),
                                  GetSystemMetrics(SM_CYSCREEN)},
                                 96, true};
    }
    void Refresh() {
        controller.SetFullscreen(ForegroundIsFullscreen());
        presentation = controller.Tick(NowSeconds());
        if (!hwnd) return;
        if (!presentation.visible) {
            ShowWindow(hwnd, SW_HIDE);
            return;
        }
        const display::Monitor monitor = PrimaryMonitor();
        const display::Rect rect = island::PlaceIsland(
            monitor, presentation.state, presentation.secondary.has_value(),
            controller.Prefs().topMargin);
        SetWindowPos(hwnd, HWND_TOPMOST, rect.x, rect.y, rect.width,
                     rect.height, SWP_NOACTIVATE | SWP_SHOWWINDOW);
        InvalidateRect(hwnd, nullptr, FALSE);
    }
    void Paint(HDC dc, const RECT& client) {
        Gdiplus::Graphics g(dc);
        g.SetSmoothingMode(Gdiplus::SmoothingModeAntiAlias);
        const float w = static_cast<float>(client.right - client.left);
        const float h = static_cast<float>(client.bottom - client.top);
        const float r = h / 2;
        Gdiplus::GraphicsPath path;
        path.AddArc(0, 0, h, h, 90, 180);
        path.AddArc(w - h, 0, h, h, 270, 180);
        path.CloseFigure();
        (void)r;
        Gdiplus::SolidBrush bg(Gdiplus::Color(235, 5, 8, 18));
        g.FillPath(&bg, &path);
        if (!presentation.primary) return;
        const island::Activity& a = *presentation.primary;
        Gdiplus::FontFamily family(L"Segoe UI");
        Gdiplus::Font font(&family, presentation.state == island::State::Expanded
                                        ? 15.0f : 13.0f,
                           Gdiplus::FontStyleRegular, Gdiplus::UnitPixel);
        Gdiplus::SolidBrush text(Gdiplus::Color(255, 244, 246, 255));
        Gdiplus::SolidBrush muted(Gdiplus::Color(255, 154, 164, 199));
        const std::wstring title = Widen(a.title);
        const bool expanded = presentation.state == island::State::Expanded;
        g.DrawString(KindGlyph(a.kind), -1, &font, Gdiplus::PointF(16, h / 2 - 9),
                     &text);
        g.DrawString(title.c_str(), -1, &font,
                     Gdiplus::PointF(40, expanded ? 14.0f : h / 2 - 9), &text);
        if (expanded && !a.subtitle.empty())
            g.DrawString(Widen(a.subtitle).c_str(), -1, &font,
                         Gdiplus::PointF(40, 38), &muted);
        // Music: animated waveform bars. Timer/download/charging: ring.
        if (a.kind == island::ActivityKind::Music) {
            Gdiplus::SolidBrush accent(Gdiplus::Color(255, 124, 92, 255));
            for (int i = 0; i < 4; ++i) {
                const float barH = 6.0f + 8.0f * std::abs(std::sin(
                    (wavePhase + i * 3) * 0.35f));
                g.FillRectangle(&accent, w - 52 + i * 9, h / 2 - barH / 2, 4.0f,
                                barH);
            }
        } else if (a.progress >= 0) {
            Gdiplus::Pen track(Gdiplus::Color(90, 255, 255, 255), 3.0f);
            Gdiplus::Pen arc(Gdiplus::Color(255, 45, 212, 191), 3.0f);
            const float d = std::min(h - 14, 30.0f);
            g.DrawEllipse(&track, w - d - 14, (h - d) / 2, d, d);
            g.DrawArc(&arc, w - d - 14, (h - d) / 2, d, d, -90,
                      static_cast<float>(360.0 * std::clamp(a.progress, 0.0, 1.0)));
        }
        // Secondary activity: mini badge dot at the right edge.
        if (presentation.secondary) {
            Gdiplus::SolidBrush badge(Gdiplus::Color(255, 244, 114, 182));
            g.FillEllipse(&badge, w - 14, 6.0f, 7.0f, 7.0f);
        }
    }
    static LRESULT CALLBACK Proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        auto* impl = reinterpret_cast<Impl*>(
            GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        if (!impl) return DefWindowProcW(hwnd, msg, wp, lp);
        switch (msg) {
            case WM_TIMER:
                ++impl->wavePhase;
                impl->Refresh();
                return 0;
            case WM_MOUSEMOVE: {
                if (!impl->trackingHover) {
                    TRACKMOUSEEVENT track{sizeof(track), TME_LEAVE, hwnd, 0};
                    TrackMouseEvent(&track);
                    impl->trackingHover = true;
                }
                impl->controller.SetHover(true, NowSeconds());
                impl->Refresh();
                return 0;
            }
            case WM_MOUSELEAVE:
                impl->trackingHover = false;
                impl->controller.SetHover(false, NowSeconds());
                impl->Refresh();
                return 0;
            case WM_LBUTTONUP: {
                auto target = impl->controller.ClickTarget(NowSeconds());
                if (target && impl->callbacks.onClickJump)
                    impl->callbacks.onClickJump(*target);
                return 0;
            }
            case WM_PAINT: {
                PAINTSTRUCT ps{};
                HDC dc = BeginPaint(hwnd, &ps);
                RECT client{};
                GetClientRect(hwnd, &client);
                impl->Paint(dc, client);
                EndPaint(hwnd, &ps);
                return 0;
            }
            default: return DefWindowProcW(hwnd, msg, wp, lp);
        }
    }
};

bool IslandWindow::Create(const ShellOptions& options, Callbacks callbacks) {
    impl_ = new Impl();
    impl_->callbacks = std::move(callbacks);
    island::Preferences prefs;
    prefs.enabled = options.dynamicIsland;
    impl_->controller.SetPreferences(prefs);
    Gdiplus::GdiplusStartupInput startup;
    Gdiplus::GdiplusStartup(&impl_->gdiplusToken, &startup, nullptr);
    WNDCLASSW wc{};
    wc.lpfnWndProc = Impl::Proc;
    wc.hInstance = GetModuleHandleW(nullptr);
    wc.lpszClassName = L"DeskBrainIsland";
    wc.hCursor = LoadCursorW(nullptr, IDC_HAND);
    RegisterClassW(&wc); // already-registered is fine
    impl_->hwnd = CreateWindowExW(
        WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_TOPMOST,
        L"DeskBrainIsland", L"DeskBrain Island", WS_POPUP, 0, 0, 240, 40,
        nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    if (!impl_->hwnd) return false;
    SetWindowLongPtrW(impl_->hwnd, GWLP_USERDATA,
                      reinterpret_cast<LONG_PTR>(impl_));
    SetLayeredWindowAttributes(impl_->hwnd, 0, 245, LWA_ALPHA);
    SetTimer(impl_->hwnd, 1, 120, nullptr); // tick + waveform animation
    impl_->Refresh();
    return true;
}
void IslandWindow::UpsertActivity(const island::Activity& activity) {
    if (!impl_) return;
    island::Activity a = activity;
    if (a.startedAt == 0) a.startedAt = NowSeconds();
    impl_->controller.Upsert(a, NowSeconds());
    impl_->Refresh();
}
void IslandWindow::RemoveActivity(const std::string& id) {
    if (impl_ && impl_->controller.Remove(id)) impl_->Refresh();
}
void IslandWindow::ShowMusic(const media::Session& session) {
    // Real path (batch 7): core maps the OS media session to an island
    // activity; updating in place does not re-expand the pill.
    UpsertActivity(media::ToIslandActivity(session, NowSeconds()));
}
void IslandWindow::ShowMusic(const std::string& title, const std::string& artist,
                             double progress, const std::string& actionTarget) {
    island::Activity a;
    a.id = "music:session"; a.kind = island::ActivityKind::Music;
    a.title = title; a.subtitle = artist; a.progress = progress;
    a.actionTarget = actionTarget;
    UpsertActivity(a);
}
void IslandWindow::ShowTimer(const std::string& label, double progress) {
    island::Activity a;
    a.id = "timer:main"; a.kind = island::ActivityKind::Timer;
    a.title = label; a.progress = progress;
    UpsertActivity(a);
}
void IslandWindow::ShowDownload(const std::string& fileName, double progress) {
    island::Activity a;
    a.id = "download:" + fileName; a.kind = island::ActivityKind::Download;
    a.title = fileName; a.progress = progress;
    if (progress >= 1.0) a.expiresAt = NowSeconds() + 4; // linger, then fade
    UpsertActivity(a);
}
void IslandWindow::ShowMessage(const std::string& title, const std::string& body) {
    island::Activity a;
    a.id = "notification:" + title;
    a.kind = island::ActivityKind::Notification;
    a.title = title; a.subtitle = body;
    a.expiresAt = NowSeconds() + 8;
    UpsertActivity(a);
}
void IslandWindow::Destroy() {
    if (!impl_) return;
    if (impl_->hwnd) {
        KillTimer(impl_->hwnd, 1);
        DestroyWindow(impl_->hwnd);
    }
    if (impl_->gdiplusToken) Gdiplus::GdiplusShutdown(impl_->gdiplusToken);
    delete impl_;
    impl_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool IslandWindow::Create(const ShellOptions&, Callbacks) { return false; }
void IslandWindow::UpsertActivity(const island::Activity&) {}
void IslandWindow::RemoveActivity(const std::string&) {}
void IslandWindow::ShowMusic(const media::Session&) {}
void IslandWindow::ShowMusic(const std::string&, const std::string&, double,
                             const std::string&) {}
void IslandWindow::ShowTimer(const std::string&, double) {}
void IslandWindow::ShowDownload(const std::string&, double) {}
void IslandWindow::ShowMessage(const std::string&, const std::string&) {}
void IslandWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
