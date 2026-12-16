#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <algorithm>
#include <map>
#include <string>
#include <utility>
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
// Same runtime probe as wallpaper_host: no SDK headers, no import lib.
bool WebView2Available() {
    HMODULE loader = LoadLibraryW(L"WebView2Loader.dll");
    if (!loader) return false;
    const bool ok = GetProcAddress(loader, "CreateCoreWebView2Environment") != nullptr;
    FreeLibrary(loader);
    return ok;
}
constexpr int kCellPx = 96;   // one layout grid cell at 96 DPI
constexpr int kGapPx = 12;
LRESULT CALLBACK WidgetProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    if (msg == WM_NCHITTEST) return HTCAPTION; // drag anywhere on the card
    if (msg == WM_PAINT) {
        PAINTSTRUCT ps{};
        HDC dc = BeginPaint(hwnd, &ps);
        RECT rect{}; GetClientRect(hwnd, &rect);
        HBRUSH brush = CreateSolidBrush(RGB(21, 27, 49));
        FillRect(dc, &rect, brush);
        DeleteObject(brush);
        SetBkMode(dc, TRANSPARENT);
        SetTextColor(dc, RGB(244, 246, 255));
        const auto* title = reinterpret_cast<const wchar_t*>(
            GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        if (title) DrawTextW(dc, title, -1, &rect,
                             DT_CENTER | DT_VCENTER | DT_SINGLELINE);
        EndPaint(hwnd, &ps);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}
} // namespace
struct WidgetHost::Impl {
    plugins::Registry* registry = nullptr;
    struct Window {
        InstanceWindow info;
        HWND hwnd = nullptr;
        std::wstring title;
        std::string entryPath;
    };
    std::map<std::string, Window> windows;
    widgets::Grid grid{12, 8};
    bool classRegistered = false;
    bool EnsureClass() {
        if (classRegistered) return true;
        WNDCLASSW wc{};
        wc.lpfnWndProc = WidgetProc;
        wc.hInstance = GetModuleHandleW(nullptr);
        wc.lpszClassName = L"DeskBrainWidget";
        wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
        classRegistered = RegisterClassW(&wc) != 0 ||
                          GetLastError() == ERROR_CLASS_ALREADY_EXISTS;
        return classRegistered;
    }
    bool Spawn(Window& window) {
        if (!EnsureClass()) return false;
        const auto& p = window.info.placement;
        window.hwnd = CreateWindowExW(
            WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE,
            L"DeskBrainWidget", window.title.c_str(), WS_POPUP | WS_VISIBLE,
            40 + p.x * (kCellPx + kGapPx), 40 + p.y * (kCellPx + kGapPx),
            p.w * kCellPx + (p.w - 1) * kGapPx,
            p.h * kCellPx + (p.h - 1) * kGapPx,
            nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
        if (!window.hwnd) return false;
        SetWindowLongPtrW(window.hwnd, GWLP_USERDATA,
                          reinterpret_cast<LONG_PTR>(window.title.c_str()));
        SetLayeredWindowAttributes(window.hwnd, 0, 235, LWA_ALPHA);
        // With WebView2 present the real host navigates to entryPath and
        // injects window.deskBrain; without it the GDI card above is the
        // honest fallback (title + placement), never a blank hole.
        window.info.webView2 = WebView2Available();
        return true;
    }
};
bool WidgetHost::Create(plugins::Registry* registry) {
    impl_ = new Impl();
    impl_->registry = registry;
    return registry != nullptr;
}
bool WidgetHost::AddInstance(const plugins::Instance& instance,
                             const std::string& entryHtmlPath) {
    if (!impl_ || impl_->windows.count(instance.instanceId)) return false;
    Impl::Window window;
    window.info = {instance.instanceId, instance.pluginId, instance.placement, false};
    window.title = Widen(instance.pluginId);
    window.entryPath = entryHtmlPath;
    if (!impl_->Spawn(window)) return false;
    impl_->windows.emplace(instance.instanceId, std::move(window));
    return true;
}
bool WidgetHost::RemoveInstance(const std::string& instanceId) {
    if (!impl_) return false;
    const auto it = impl_->windows.find(instanceId);
    if (it == impl_->windows.end()) return false;
    if (it->second.hwnd) DestroyWindow(it->second.hwnd);
    impl_->windows.erase(it);
    return true;
}
bool WidgetHost::ReloadInstance(const std::string& instanceId) {
    // Crash isolation: only this component's window is recreated.
    if (!impl_) return false;
    const auto it = impl_->windows.find(instanceId);
    if (it == impl_->windows.end()) return false;
    if (it->second.hwnd) DestroyWindow(it->second.hwnd);
    it->second.hwnd = nullptr;
    return impl_->Spawn(it->second);
}
bool WidgetHost::HandleBridgeMessage(const std::string& instanceId,
                                     const std::string& method,
                                     const std::string& /*payloadJson*/) {
    if (!impl_ || !impl_->registry) return false;
    const auto it = impl_->windows.find(instanceId);
    if (it == impl_->windows.end()) return false;
    // Permission gate lives in core and is unit-tested; dispatch to the
    // theme/settings/storage/system/media providers happens only after
    // this returns true. Unknown methods fail closed there.
    return impl_->registry->CanCallBridge(it->second.info.pluginId, method);
}
std::vector<WidgetHost::InstanceWindow> WidgetHost::Instances() const {
    std::vector<InstanceWindow> out;
    if (impl_)
        for (const auto& [id, window] : impl_->windows) out.push_back(window.info);
    return out;
}
void WidgetHost::Destroy() {
    if (!impl_) return;
    for (auto& [id, window] : impl_->windows)
        if (window.hwnd) DestroyWindow(window.hwnd);
    delete impl_;
    impl_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool WidgetHost::Create(plugins::Registry*) { return false; }
bool WidgetHost::AddInstance(const plugins::Instance&, const std::string&) { return false; }
bool WidgetHost::RemoveInstance(const std::string&) { return false; }
bool WidgetHost::ReloadInstance(const std::string&) { return false; }
bool WidgetHost::HandleBridgeMessage(const std::string&, const std::string&,
                                     const std::string&) { return false; }
std::vector<WidgetHost::InstanceWindow> WidgetHost::Instances() const { return {}; }
void WidgetHost::Destroy() {}
} // namespace deskbrain::platform::windows
#endif // _WIN32
