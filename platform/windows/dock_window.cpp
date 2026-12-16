#include "shell.h"
#include "window_enumeration.h"
#include "deskbrain/dock_model.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <objidl.h> // IStream etc. required before gdiplus.h
#include <gdiplus.h>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <utility>
namespace deskbrain::platform::windows {
namespace {
std::wstring Wide(const std::string& utf8) {
    if (utf8.empty()) return {};
    const int n = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, nullptr, 0);
    std::wstring out(n > 0 ? n - 1 : 0, L'\0');
    if (n > 1) MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, out.data(), n);
    return out;
}
HICON IconFor(const std::string& path) {
    SHFILEINFOW info{};
    const auto wide = Wide(path);
    if (SHGetFileInfoW(wide.c_str(), 0, &info, sizeof(info),
                       SHGFI_ICON | SHGFI_LARGEICON))
        return info.hIcon;
    return nullptr;
}
constexpr UINT kRefreshTimer = 1;
constexpr int kMenuPin = 1, kMenuClose = 2, kMenuRescue = 3, kMenuLaunchpad = 4;
} // namespace

struct DockWindow::Impl {
    HWND hwnd = nullptr;
    ShellOptions options;
    DockCallbacks callbacks;
    std::vector<dock::Item> items;
    display::DockPlacement placement;
    int hoverIndex = -1;
    int menuIndex = -1;
    ULONG_PTR gdiplusToken = 0;

    void Rebuild() {
        dock::Preferences prefs;
        prefs.pinned = options.pinnedApps;
        prefs.showRunning = options.dockShowRunning;
        const auto running = EnumerateRunningApps();
        items = dock::BuildItems(prefs, options.pinnedApps, running);
        const auto monitors = EnumerateMonitors();
        POINT cursor{}; GetCursorPos(&cursor);
        const int index = display::MonitorAtPoint(monitors, cursor.x, cursor.y);
        const auto& monitor = monitors[index < 0 ? 0 : index];
        placement = display::PlaceDock(monitor, display::ParseEdge(options.dockEdge),
                                       static_cast<int>(items.size()),
                                       options.dockIconSize);
        SetWindowPos(hwnd, HWND_TOPMOST, placement.rect.x, placement.rect.y,
                     placement.rect.width, placement.rect.height,
                     SWP_NOACTIVATE | SWP_SHOWWINDOW);
        InvalidateRect(hwnd, nullptr, FALSE);
    }
    double ScaleFor(int index) const {
        if (!options.dockMagnification || hoverIndex < 0) return 1.0;
        const double distance = std::abs(index - hoverIndex);
        return 1.0 + 0.45 * std::exp(-distance * distance / 2.0);
    }
    RECT ItemRect(int index) const {
        const bool vertical = options.dockEdge != "bottom";
        const int pad = (placement.rect.height - placement.iconSize) / 2;
        const int along = pad + index * placement.itemPitch;
        if (vertical)
            return {pad, along, pad + placement.iconSize, along + placement.iconSize};
        return {along, pad, along + placement.iconSize, pad + placement.iconSize};
    }
    int HitTest(POINT point) const {
        for (int i = 0; i < static_cast<int>(items.size()); ++i) {
            const RECT r = ItemRect(i);
            if (PtInRect(&r, point)) return i;
        }
        return -1;
    }
    void Activate(const dock::Item& item) {
        switch (item.kind) {
        case dock::Kind::Launchpad:
            if (callbacks.onLaunchpad) callbacks.onLaunchpad();
            break;
        case dock::Kind::Trash:
            ShellExecuteW(nullptr, L"open",
                          L"shell:::{645FF040-5081-101B-9F08-00AA002F954E}",
                          nullptr, nullptr, SW_SHOWNORMAL);
            break;
        case dock::Kind::Separator:
            break;
        default:
            if (item.window) {
                const HWND window = reinterpret_cast<HWND>(
                    static_cast<std::uintptr_t>(item.window));
                if (!item.minimized && GetForegroundWindow() == window)
                    ShowWindow(window, SW_MINIMIZE);
                else
                    ActivateWindow(item.window);
            } else if (!item.path.empty()) {
                ShellExecuteW(nullptr, L"open", Wide(item.path).c_str(),
                              nullptr, nullptr, SW_SHOWNORMAL);
            }
            break;
        }
    }
    void Paint(HDC dc) {
        RECT client{}; GetClientRect(hwnd, &client);
        Gdiplus::Graphics g(dc);
        g.SetSmoothingMode(Gdiplus::SmoothingModeAntiAlias);
        // Glass background: translucent dark rounded rect + hairline border.
        const int radius = 18;
        Gdiplus::GraphicsPath path;
        const Gdiplus::RectF r(0.5f, 0.5f, static_cast<float>(client.right - 1),
                               static_cast<float>(client.bottom - 1));
        path.AddArc(r.X, r.Y, radius, radius, 180, 90);
        path.AddArc(r.GetRight() - radius, r.Y, radius, radius, 270, 90);
        path.AddArc(r.GetRight() - radius, r.GetBottom() - radius, radius, radius, 0, 90);
        path.AddArc(r.X, r.GetBottom() - radius, radius, radius, 90, 90);
        path.CloseFigure();
        Gdiplus::SolidBrush glass(Gdiplus::Color(190, 28, 30, 38));
        g.FillPath(&glass, &path);
        Gdiplus::Pen border(Gdiplus::Color(90, 255, 255, 255), 1.0f);
        g.DrawPath(&border, &path);
        for (int i = 0; i < static_cast<int>(items.size()); ++i) {
            const auto& item = items[i];
            RECT rect = ItemRect(i);
            if (item.kind == dock::Kind::Separator) {
                Gdiplus::Pen line(Gdiplus::Color(70, 255, 255, 255), 1.0f);
                const float x = (rect.left + rect.right) / 2.0f;
                g.DrawLine(&line, x, rect.top + 6.0f, x, rect.bottom - 6.0f);
                continue;
            }
            const double scale = ScaleFor(i);
            const int size = static_cast<int>(placement.iconSize * scale);
            const int cx = (rect.left + rect.right) / 2;
            const int cy = (rect.top + rect.bottom) / 2;
            const RECT iconRect{cx - size / 2, cy - size / 2,
                                cx - size / 2 + size, cy - size / 2 + size};
            if (HICON icon = IconFor(item.path)) {
                DrawIconEx(dc, iconRect.left, iconRect.top, icon, size, size,
                           0, nullptr, DI_NORMAL);
                DestroyIcon(icon);
            } else {
                // Placeholder tile with the app's initial (launchpad/trash too).
                Gdiplus::SolidBrush tile(Gdiplus::Color(220, 70, 110, 200));
                g.FillEllipse(&tile, iconRect.left, iconRect.top, size, size);
                const std::wstring label = Wide(item.name.substr(0, 1));
                Gdiplus::Font font(L"Segoe UI", size * 0.45f, Gdiplus::FontStyleBold);
                Gdiplus::SolidBrush white(Gdiplus::Color(255, 255, 255, 255));
                Gdiplus::StringFormat format;
                format.SetAlignment(Gdiplus::StringAlignmentCenter);
                format.SetLineAlignment(Gdiplus::StringAlignmentCenter);
                g.DrawString(label.c_str(), -1, &font,
                             Gdiplus::RectF(static_cast<float>(iconRect.left),
                                            static_cast<float>(iconRect.top),
                                            static_cast<float>(size),
                                            static_cast<float>(size)),
                             &format, &white);
            }
            if (item.running) {
                Gdiplus::SolidBrush dot(Gdiplus::Color(255, 255, 255, 255));
                const int d = 5;
                g.FillEllipse(&dot, cx - d / 2, client.bottom - d - 3, d, d);
            }
        }
    }
    void ContextMenu(int index, POINT screen) {
        menuIndex = index;
        HMENU menu = CreatePopupMenu();
        if (index >= 0 && items[index].kind != dock::Kind::Separator) {
            AppendMenuW(menu, MF_STRING, kMenuPin, L"固定 / 取消固定");
            if (items[index].window)
                AppendMenuW(menu, MF_STRING, kMenuClose, L"关闭窗口");
            AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
        }
        AppendMenuW(menu, MF_STRING, kMenuLaunchpad, L"打开启动台");
        AppendMenuW(menu, MF_STRING, kMenuRescue, L"找回任务栏");
        SetForegroundWindow(hwnd);
        TrackPopupMenu(menu, TPM_RIGHTBUTTON, screen.x, screen.y, 0, hwnd, nullptr);
        DestroyMenu(menu);
    }
    LRESULT Handle(UINT msg, WPARAM wp, LPARAM lp) {
        switch (msg) {
        case WM_TIMER:
            if (wp == kRefreshTimer) Rebuild();
            return 0;
        case WM_PAINT: {
            PAINTSTRUCT ps{}; HDC dc = BeginPaint(hwnd, &ps);
            Paint(dc); EndPaint(hwnd, &ps);
            return 0;
        }
        case WM_MOUSEMOVE: {
            const POINT point{static_cast<short>(LOWORD(lp)),
                              static_cast<short>(HIWORD(lp))};
            const int hit = HitTest(point);
            if (hit != hoverIndex) { hoverIndex = hit; InvalidateRect(hwnd, nullptr, FALSE); }
            TRACKMOUSEEVENT track{sizeof(track), TME_LEAVE, hwnd, 0};
            TrackMouseEvent(&track);
            return 0;
        }
        case WM_MOUSELEAVE:
            hoverIndex = -1; InvalidateRect(hwnd, nullptr, FALSE);
            return 0;
        case WM_LBUTTONUP: {
            const POINT point{static_cast<short>(LOWORD(lp)),
                              static_cast<short>(HIWORD(lp))};
            const int hit = HitTest(point);
            if (hit >= 0) { Activate(items[hit]); Rebuild(); }
            return 0;
        }
        case WM_RBUTTONUP: {
            POINT point{static_cast<short>(LOWORD(lp)),
                        static_cast<short>(HIWORD(lp))};
            const int hit = HitTest(point);
            ClientToScreen(hwnd, &point);
            ContextMenu(hit, point);
            return 0;
        }
        case WM_COMMAND:
            switch (LOWORD(wp)) {
            case kMenuPin:
                if (menuIndex >= 0 && callbacks.onPinToggle)
                    callbacks.onPinToggle(items[menuIndex].path);
                break;
            case kMenuClose:
                if (menuIndex >= 0 && items[menuIndex].window)
                    PostMessageW(reinterpret_cast<HWND>(static_cast<std::uintptr_t>(
                                     items[menuIndex].window)),
                                 WM_CLOSE, 0, 0);
                break;
            case kMenuRescue:
                if (callbacks.onRescueTaskbar) callbacks.onRescueTaskbar();
                break;
            case kMenuLaunchpad:
                if (callbacks.onLaunchpad) callbacks.onLaunchpad();
                break;
            }
            Rebuild();
            return 0;
        case WM_DISPLAYCHANGE:
        case WM_DPICHANGED:
            Rebuild();
            return 0;
        default:
            return DefWindowProcW(hwnd, msg, wp, lp);
        }
    }
    static LRESULT CALLBACK Proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        Impl* impl = nullptr;
        if (msg == WM_NCCREATE) {
            const auto* create = reinterpret_cast<CREATESTRUCTW*>(lp);
            impl = static_cast<Impl*>(create->lpCreateParams);
            impl->hwnd = hwnd;
            SetWindowLongPtrW(hwnd, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(impl));
        } else {
            impl = reinterpret_cast<Impl*>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        }
        if (impl) return impl->Handle(msg, wp, lp);
        return DefWindowProcW(hwnd, msg, wp, lp);
    }
};

bool DockWindow::Create(const ShellOptions& options, DockCallbacks callbacks) {
    impl_ = new Impl();
    impl_->options = options;
    impl_->callbacks = std::move(callbacks);
    Gdiplus::GdiplusStartupInput startup;
    Gdiplus::GdiplusStartup(&impl_->gdiplusToken, &startup, nullptr);
    WNDCLASSW wc{};
    wc.lpfnWndProc = Impl::Proc;
    wc.hInstance = GetModuleHandleW(nullptr);
    wc.lpszClassName = L"DeskBrainDock";
    wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    RegisterClassW(&wc);
    const HWND hwnd = CreateWindowExW(
        WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_TOPMOST,
        wc.lpszClassName, L"DeskBrain Dock", WS_POPUP, 0, 0, 10, 10,
        nullptr, nullptr, wc.hInstance, impl_);
    if (!hwnd) { delete impl_; impl_ = nullptr; return false; }
    handle_ = hwnd;
    SetLayeredWindowAttributes(hwnd, 0, 245, LWA_ALPHA);
    impl_->Rebuild();
    SetTimer(hwnd, kRefreshTimer, 1000, nullptr);
    return true;
}
void DockWindow::Refresh() { if (impl_) impl_->Rebuild(); }
void DockWindow::SetOptions(const ShellOptions& options) {
    if (impl_) { impl_->options = options; impl_->Rebuild(); }
}
void DockWindow::Destroy() {
    if (!impl_) return;
    KillTimer(impl_->hwnd, kRefreshTimer);
    DestroyWindow(impl_->hwnd);
    Gdiplus::GdiplusShutdown(impl_->gdiplusToken);
    delete impl_; impl_ = nullptr; handle_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool DockWindow::Create(const ShellOptions&, DockCallbacks) { return false; }
void DockWindow::Refresh() {}
void DockWindow::SetOptions(const ShellOptions&) {}
void DockWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
