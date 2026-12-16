#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <objidl.h>
#include <gdiplus.h>
#include <shellapi.h>
#include <algorithm>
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
std::string Narrow(const std::wstring& wide) {
    const int size = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, nullptr,
                                         0, nullptr, nullptr);
    if (size <= 0) return {};
    std::string utf8(static_cast<size_t>(size), '\0');
    WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, utf8.data(), size,
                        nullptr, nullptr);
    utf8.pop_back();
    return utf8;
}
constexpr int kTitleHeight = 34;
constexpr int kCellW = 76;
constexpr int kCellH = 84;
} // namespace

struct FenceWindow::Impl {
    organizer::Fence fence;
    std::vector<organizer::DesktopItem> items;
    Callbacks callbacks;
    HWND hwnd = nullptr;
    ULONG_PTR gdiplusToken = 0;

    int Height() const {
        return fence.collapsed ? kTitleHeight
                               : std::max(kTitleHeight + 40, fence.rect.height);
    }
    void ApplyGeometry() {
        if (!hwnd) return;
        SetWindowPos(hwnd, HWND_BOTTOM, fence.rect.x, fence.rect.y,
                     fence.rect.width, Height(),
                     SWP_NOACTIVATE | SWP_SHOWWINDOW);
        SetLayeredWindowAttributes(
            hwnd, 0,
            static_cast<BYTE>(255 * organizer::ClampOpacity(fence.opacity)),
            LWA_ALPHA);
        InvalidateRect(hwnd, nullptr, FALSE);
    }
    void Paint(HDC dc, const RECT& client) {
        Gdiplus::Graphics g(dc);
        g.SetSmoothingMode(Gdiplus::SmoothingModeAntiAlias);
        const float w = static_cast<float>(client.right - client.left);
        const float h = static_cast<float>(client.bottom - client.top);
        Gdiplus::GraphicsPath path;
        const float r = 16;
        path.AddArc(0, 0, r * 2, r * 2, 180, 90);
        path.AddArc(w - r * 2, 0, r * 2, r * 2, 270, 90);
        path.AddArc(w - r * 2, h - r * 2, r * 2, r * 2, 0, 90);
        path.AddArc(0, h - r * 2, r * 2, r * 2, 90, 90);
        path.CloseFigure();
        Gdiplus::SolidBrush bg(Gdiplus::Color(200, 21, 27, 49));
        g.FillPath(&bg, &path);
        Gdiplus::FontFamily family(L"Segoe UI");
        Gdiplus::Font titleFont(&family, 14.0f, Gdiplus::FontStyleBold,
                                Gdiplus::UnitPixel);
        Gdiplus::Font itemFont(&family, 11.0f, Gdiplus::FontStyleRegular,
                               Gdiplus::UnitPixel);
        Gdiplus::SolidBrush text(Gdiplus::Color(255, 244, 246, 255));
        Gdiplus::SolidBrush muted(Gdiplus::Color(255, 154, 164, 199));
        const std::wstring title =
            Widen(fence.title) + L"  (" + std::to_wstring(items.size()) + L")";
        g.DrawString(title.c_str(), -1, &titleFont, Gdiplus::PointF(14, 8),
                     &text);
        g.DrawString(fence.collapsed ? L"▸" : L"▾", -1, &titleFont,
                     Gdiplus::PointF(w - 30, 8), &muted);
        if (fence.collapsed) return;
        // Icon grid: glyph tile + name (real shell icons via
        // SHGetFileInfo land with real-desktop verification).
        const int columns = std::max(1, (fence.rect.width - 16) / kCellW);
        const auto sorted = organizer::SortItems(items, fence.sort);
        for (std::size_t i = 0; i < sorted.size(); ++i) {
            const int col = static_cast<int>(i) % columns;
            const int row = static_cast<int>(i) / columns;
            const float x = 12.0f + col * kCellW;
            const float y = kTitleHeight + 8.0f + row * kCellH;
            if (y + kCellH > h) break; // clipped; fence scrolls later
            Gdiplus::SolidBrush tile(Gdiplus::Color(90, 124, 92, 255));
            g.FillRectangle(&tile, x + 14, y, 40.0f, 40.0f);
            const std::wstring name = Widen(sorted[i].name);
            Gdiplus::StringFormat format;
            format.SetAlignment(Gdiplus::StringAlignmentCenter);
            format.SetTrimming(Gdiplus::StringTrimmingEllipsisCharacter);
            g.DrawString(name.c_str(), -1, &itemFont,
                         Gdiplus::RectF(x, y + 44, kCellW - 8.0f, 30.0f),
                         &format, &text);
        }
    }
    static LRESULT CALLBACK Proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        auto* impl = reinterpret_cast<Impl*>(
            GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        if (!impl) return DefWindowProcW(hwnd, msg, wp, lp);
        switch (msg) {
            case WM_NCHITTEST: {
                POINT pt{static_cast<short>(LOWORD(lp)),
                         static_cast<short>(HIWORD(lp))};
                ScreenToClient(hwnd, &pt);
                return pt.y < kTitleHeight ? HTCAPTION : HTCLIENT; // drag title
            }
            case WM_LBUTTONDBLCLK: {
                const int y = static_cast<short>(HIWORD(lp));
                if (y < kTitleHeight) {
                    impl->fence.collapsed = !impl->fence.collapsed;
                    impl->ApplyGeometry();
                    if (impl->callbacks.onToggleCollapsed)
                        impl->callbacks.onToggleCollapsed(impl->fence.id);
                } else if (impl->callbacks.onToggleIcons) {
                    // Double-click body toggles fence/icon visibility.
                    // (Desktop-empty-area hook + taskbar untouched.)
                    impl->callbacks.onToggleIcons();
                }
                return 0;
            }
            case WM_DROPFILES: {
                // Drag in from Explorer/desktop: report each path; the host
                // plans + confirms before anything on disk moves.
                HDROP drop = reinterpret_cast<HDROP>(wp);
                const UINT count = DragQueryFileW(drop, 0xFFFFFFFF, nullptr, 0);
                for (UINT i = 0; i < count; ++i) {
                    wchar_t buffer[MAX_PATH]{};
                    if (DragQueryFileW(drop, i, buffer, MAX_PATH) &&
                        impl->callbacks.onItemMovedIn)
                        impl->callbacks.onItemMovedIn(impl->fence.id,
                                                      Narrow(buffer));
                }
                DragFinish(drop);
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

bool FenceWindow::Create(const organizer::Fence& fence,
                         const std::vector<organizer::DesktopItem>& items,
                         Callbacks callbacks) {
    impl_ = new Impl();
    impl_->fence = fence;
    impl_->items = items;
    impl_->callbacks = std::move(callbacks);
    Gdiplus::GdiplusStartupInput startup;
    Gdiplus::GdiplusStartup(&impl_->gdiplusToken, &startup, nullptr);
    WNDCLASSW wc{};
    wc.lpfnWndProc = Impl::Proc;
    wc.hInstance = GetModuleHandleW(nullptr);
    wc.lpszClassName = L"DeskBrainFence";
    wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    wc.style = CS_DBLCLKS;
    RegisterClassW(&wc); // already-registered is fine
    impl_->hwnd = CreateWindowExW(
        WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_ACCEPTFILES,
        L"DeskBrainFence", Widen(fence.title).c_str(), WS_POPUP,
        fence.rect.x, fence.rect.y, fence.rect.width, impl_->Height(),
        nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    if (!impl_->hwnd) return false;
    SetWindowLongPtrW(impl_->hwnd, GWLP_USERDATA,
                      reinterpret_cast<LONG_PTR>(impl_));
    impl_->ApplyGeometry();
    return true;
}
void FenceWindow::Refresh(const organizer::Fence& fence,
                          const std::vector<organizer::DesktopItem>& items) {
    if (!impl_) return;
    impl_->fence = fence;
    impl_->items = items;
    impl_->ApplyGeometry();
}
void FenceWindow::SetIconsVisible(bool visible) {
    // Fences/icons only. The taskbar is never hidden (batch 2 rule).
    if (impl_ && impl_->hwnd)
        ShowWindow(impl_->hwnd, visible ? SW_SHOWNOACTIVATE : SW_HIDE);
}
void FenceWindow::Destroy() {
    if (!impl_) return;
    if (impl_->hwnd) DestroyWindow(impl_->hwnd);
    if (impl_->gdiplusToken) Gdiplus::GdiplusShutdown(impl_->gdiplusToken);
    delete impl_;
    impl_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool FenceWindow::Create(const organizer::Fence&,
                         const std::vector<organizer::DesktopItem>&,
                         Callbacks) { return false; }
void FenceWindow::Refresh(const organizer::Fence&,
                          const std::vector<organizer::DesktopItem>&) {}
void FenceWindow::SetIconsVisible(bool) {}
void FenceWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
