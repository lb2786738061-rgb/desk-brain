#include "shell.h"
#include "window_enumeration.h"
#include "deskbrain/launchpad.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <shlobj.h>
#include <objidl.h> // IStream etc. required before gdiplus.h
#include <gdiplus.h>
#include <commctrl.h> // EM_SETCUEBANNER
#include <algorithm>
#include <filesystem>
#include <utility>
namespace deskbrain::platform::windows {
namespace {
std::string Utf8(const std::wstring& wide) {
    if (wide.empty()) return {};
    const int n = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, nullptr, 0,
                                      nullptr, nullptr);
    std::string out(n > 0 ? n - 1 : 0, '\0');
    if (n > 1) WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, out.data(), n,
                                   nullptr, nullptr);
    return out;
}
std::wstring Wide(const std::string& utf8) {
    if (utf8.empty()) return {};
    const int n = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, nullptr, 0);
    std::wstring out(n > 0 ? n - 1 : 0, L'\0');
    if (n > 1) MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, out.data(), n);
    return out;
}
// Index Start Menu shortcuts (user + common) plus pinned/running apps.
std::vector<launchpad::AppEntry> IndexApps(const ShellOptions& options) {
    std::vector<launchpad::AppEntry> apps;
    for (const auto folderId : {FOLDERID_Programs, FOLDERID_CommonPrograms}) {
        PWSTR raw = nullptr;
        if (FAILED(SHGetKnownFolderPath(folderId, 0, nullptr, &raw)) || !raw) {
            CoTaskMemFree(raw); continue;
        }
        std::error_code error;
        for (const auto& entry : std::filesystem::recursive_directory_iterator(
                 raw, std::filesystem::directory_options::skip_permission_denied, error)) {
            if (error) break;
            const auto path = entry.path();
            if (path.extension() != L".lnk") continue;
            launchpad::AppEntry app;
            app.name = Utf8(path.stem().wstring());
            app.path = Utf8(path.wstring());
            app.pinyinInitials = launchpad::InitialsFor(app.name);
            apps.push_back(std::move(app));
        }
        CoTaskMemFree(raw);
    }
    for (const auto& pinned : options.pinnedApps)
        apps.push_back({dock::EntryName(pinned), pinned,
                        launchpad::InitialsFor(dock::EntryName(pinned)), 0, 0});
    for (const auto& running : EnumerateRunningApps())
        apps.push_back({running.name, running.executable,
                        launchpad::InitialsFor(running.name), 0, 0});
    std::sort(apps.begin(), apps.end(),
              [](const auto& a, const auto& b) { return a.path < b.path; });
    apps.erase(std::unique(apps.begin(), apps.end(),
                           [](const auto& a, const auto& b) { return a.path == b.path; }),
               apps.end());
    return apps;
}
constexpr int kSearchId = 100;
} // namespace

struct LaunchpadWindow::Impl {
    HWND hwnd = nullptr;
    HWND search = nullptr;
    ShellOptions options;
    std::vector<launchpad::AppEntry> all;
    std::vector<launchpad::AppEntry> shown;
    int selected = 0;
    int columns = 7;
    ULONG_PTR gdiplusToken = 0;
    static constexpr int kCellW = 120, kCellH = 132, kGap = 16, kTop = 84;

    void Refilter() {
        wchar_t buffer[256]{};
        GetWindowTextW(search, buffer, ARRAYSIZE(buffer));
        shown = launchpad::Search(all, Utf8(buffer), 42);
        selected = shown.empty() ? -1 : 0;
        InvalidateRect(hwnd, nullptr, FALSE);
    }
    void Show() {
        all = IndexApps(options);
        const auto monitors = EnumerateMonitors();
        POINT cursor{}; GetCursorPos(&cursor);
        const int index = display::MonitorAtPoint(monitors, cursor.x, cursor.y);
        const auto& monitor = monitors[index < 0 ? 0 : index];
        const int width = std::min(monitor.workArea.width - 80, 1080);
        const int height = std::min(monitor.workArea.height - 80, 760);
        columns = display::GridColumns(width - 48, kCellW, kGap);
        SetWindowPos(hwnd, HWND_TOPMOST,
                     monitor.workArea.x + (monitor.workArea.width - width) / 2,
                     monitor.workArea.y + (monitor.workArea.height - height) / 2,
                     width, height, SWP_SHOWWINDOW);
        SetWindowTextW(search, L"");
        MoveWindow(search, 24, 24, width - 48, 40, TRUE);
        Refilter();
        SetForegroundWindow(hwnd);
        SetFocus(search);
    }
    void LaunchSelected() {
        if (selected < 0 || selected >= static_cast<int>(shown.size())) return;
        ShellExecuteW(nullptr, L"open", Wide(shown[selected].path).c_str(),
                      nullptr, nullptr, SW_SHOWNORMAL);
        ShowWindow(hwnd, SW_HIDE);
    }
    void Paint(HDC dc) {
        RECT client{}; GetClientRect(hwnd, &client);
        Gdiplus::Graphics g(dc);
        g.SetSmoothingMode(Gdiplus::SmoothingModeAntiAlias);
        Gdiplus::SolidBrush bg(Gdiplus::Color(235, 24, 26, 34));
        g.FillRectangle(&bg, 0, 0, client.right, client.bottom);
        const display::Rect grid{24, kTop, client.right - 48, client.bottom - kTop};
        Gdiplus::Font font(L"Segoe UI", 13.0f);
        Gdiplus::StringFormat format;
        format.SetAlignment(Gdiplus::StringAlignmentCenter);
        format.SetTrimming(Gdiplus::StringTrimmingEllipsisCharacter);
        for (int i = 0; i < static_cast<int>(shown.size()); ++i) {
            const auto cell = display::GridCell(grid, i, columns, kCellW, kCellH, kGap);
            if (i == selected) {
                Gdiplus::SolidBrush highlight(Gdiplus::Color(70, 255, 255, 255));
                g.FillRectangle(&highlight, cell.x, cell.y, cell.width, cell.height);
            }
            SHFILEINFOW info{};
            if (SHGetFileInfoW(Wide(shown[i].path).c_str(), 0, &info, sizeof(info),
                               SHGFI_ICON | SHGFI_LARGEICON)) {
                DrawIconEx(dc, cell.x + (kCellW - 48) / 2, cell.y + 14,
                           info.hIcon, 48, 48, 0, nullptr, DI_NORMAL);
                DestroyIcon(info.hIcon);
            }
            Gdiplus::SolidBrush white(Gdiplus::Color(255, 255, 255, 255));
            g.DrawString(Wide(shown[i].name).c_str(), -1, &font,
                         Gdiplus::RectF(static_cast<float>(cell.x),
                                        static_cast<float>(cell.y + 72),
                                        static_cast<float>(kCellW), 44.0f),
                         &format, &white);
        }
    }
    LRESULT Handle(UINT msg, WPARAM wp, LPARAM lp) {
        switch (msg) {
        case WM_PAINT: {
            PAINTSTRUCT ps{}; HDC dc = BeginPaint(hwnd, &ps);
            Paint(dc); EndPaint(hwnd, &ps);
            return 0;
        }
        case WM_COMMAND:
            if (LOWORD(wp) == kSearchId && HIWORD(wp) == EN_CHANGE) Refilter();
            return 0;
        case WM_KEYDOWN:
            switch (wp) {
            case VK_ESCAPE: ShowWindow(hwnd, SW_HIDE); return 0;
            case VK_RETURN: LaunchSelected(); return 0;
            case VK_RIGHT: selected = std::min(selected + 1,
                                static_cast<int>(shown.size()) - 1); break;
            case VK_LEFT: selected = std::max(selected - 1, 0); break;
            case VK_DOWN: selected = std::min(selected + columns,
                               static_cast<int>(shown.size()) - 1); break;
            case VK_UP: selected = std::max(selected - columns, 0); break;
            default: return DefWindowProcW(hwnd, msg, wp, lp);
            }
            InvalidateRect(hwnd, nullptr, FALSE);
            return 0;
        case WM_LBUTTONUP: {
            const POINT point{static_cast<short>(LOWORD(lp)),
                              static_cast<short>(HIWORD(lp))};
            RECT client{}; GetClientRect(hwnd, &client);
            const display::Rect grid{24, kTop, client.right - 48, client.bottom - kTop};
            for (int i = 0; i < static_cast<int>(shown.size()); ++i) {
                const auto cell = display::GridCell(grid, i, columns, kCellW, kCellH, kGap);
                const RECT r{cell.x, cell.y, cell.x + cell.width, cell.y + cell.height};
                if (PtInRect(&r, point)) { selected = i; LaunchSelected(); break; }
            }
            return 0;
        }
        case WM_ACTIVATE:
            if (LOWORD(wp) == WA_INACTIVE) ShowWindow(hwnd, SW_HIDE);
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

bool LaunchpadWindow::Create(const ShellOptions& options) {
    impl_ = new Impl();
    impl_->options = options;
    Gdiplus::GdiplusStartupInput startup;
    Gdiplus::GdiplusStartup(&impl_->gdiplusToken, &startup, nullptr);
    WNDCLASSW wc{};
    wc.lpfnWndProc = Impl::Proc;
    wc.hInstance = GetModuleHandleW(nullptr);
    wc.lpszClassName = L"DeskBrainLaunchpad";
    wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    RegisterClassW(&wc);
    const HWND hwnd = CreateWindowExW(WS_EX_TOOLWINDOW | WS_EX_TOPMOST,
        wc.lpszClassName, L"DeskBrain 启动台", WS_POPUP, 0, 0, 960, 680,
        nullptr, nullptr, wc.hInstance, impl_);
    if (!hwnd) { delete impl_; impl_ = nullptr; return false; }
    impl_->search = CreateWindowExW(0, L"EDIT", L"",
        WS_CHILD | WS_VISIBLE | ES_AUTOHSCROLL, 24, 24, 912, 40,
        hwnd, reinterpret_cast<HMENU>(static_cast<INT_PTR>(kSearchId)),
        wc.hInstance, nullptr);
    SendMessageW(impl_->search, EM_SETCUEBANNER, TRUE,
                 reinterpret_cast<LPARAM>(L"搜索应用（支持拼音首字母）"));
    return true;
}
void LaunchpadWindow::Toggle() {
    if (!impl_) return;
    if (IsWindowVisible(impl_->hwnd)) ShowWindow(impl_->hwnd, SW_HIDE);
    else impl_->Show();
}
void LaunchpadWindow::Destroy() {
    if (!impl_) return;
    DestroyWindow(impl_->hwnd);
    Gdiplus::GdiplusShutdown(impl_->gdiplusToken);
    delete impl_; impl_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool LaunchpadWindow::Create(const ShellOptions&) { return false; }
void LaunchpadWindow::Toggle() {}
void LaunchpadWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
