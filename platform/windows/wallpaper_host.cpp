#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <objbase.h> // IUnknown/REFIID (excluded by WIN32_LEAN_AND_MEAN)
#include <wtsapi32.h>
#include <string>
namespace deskbrain::platform::windows {
namespace {
std::wstring Widen(const std::string& utf8) {
    const int size = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, nullptr, 0);
    if (size <= 0) return {};
    std::wstring wide(static_cast<size_t>(size), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, wide.data(), size);
    wide.pop_back(); // drop the NUL MultiByteToWideChar counted
    return wide;
}

// --- Minimal WebView2 COM surface (loader DLL is probed at runtime, so no
// SDK headers or import library are needed; vtable order follows the
// public WebView2 IDL). Any failure falls back to the static wallpaper.
struct ICoreWebView2;
struct ICoreWebView2Controller;
struct ICoreWebView2Environment;
struct ICreateControllerHandler : IUnknown {
    virtual HRESULT STDMETHODCALLTYPE Invoke(HRESULT, ICoreWebView2Controller*) = 0;
};
struct ICreateEnvironmentHandler : IUnknown {
    virtual HRESULT STDMETHODCALLTYPE Invoke(HRESULT, ICoreWebView2Environment*) = 0;
};
struct ICoreWebView2Environment : IUnknown {
    virtual HRESULT STDMETHODCALLTYPE CreateCoreWebView2Controller(
        HWND, ICreateControllerHandler*) = 0;
};
struct ICoreWebView2Controller : IUnknown {
    virtual HRESULT STDMETHODCALLTYPE get_IsVisible(BOOL*) = 0;
    virtual HRESULT STDMETHODCALLTYPE put_IsVisible(BOOL) = 0;
    virtual HRESULT STDMETHODCALLTYPE get_Bounds(RECT*) = 0;
    virtual HRESULT STDMETHODCALLTYPE put_Bounds(RECT) = 0;
    virtual HRESULT STDMETHODCALLTYPE get_ZoomFactor(double*) = 0;
    virtual HRESULT STDMETHODCALLTYPE put_ZoomFactor(double) = 0;
    virtual HRESULT STDMETHODCALLTYPE add_ZoomFactorChanged(void*, void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE remove_ZoomFactorChanged(void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE SetBoundsAndZoomFactor(RECT, double) = 0;
    virtual HRESULT STDMETHODCALLTYPE MoveFocus(int) = 0;
    virtual HRESULT STDMETHODCALLTYPE add_MoveFocusRequested(void*, void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE remove_MoveFocusRequested(void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE add_GotFocus(void*, void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE remove_GotFocus(void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE add_LostFocus(void*, void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE remove_LostFocus(void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE add_AcceleratorKeyPressed(void*, void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE remove_AcceleratorKeyPressed(void*) = 0;
    virtual HRESULT STDMETHODCALLTYPE get_ParentWindow(HWND*) = 0;
    virtual HRESULT STDMETHODCALLTYPE put_ParentWindow(HWND) = 0;
    virtual HRESULT STDMETHODCALLTYPE NotifyParentWindowPositionChanged() = 0;
    virtual HRESULT STDMETHODCALLTYPE Close() = 0;
    virtual HRESULT STDMETHODCALLTYPE get_CoreWebView2(ICoreWebView2**) = 0;
};
struct ICoreWebView2 : IUnknown {
    virtual HRESULT STDMETHODCALLTYPE get_Settings(void**) = 0;
    virtual HRESULT STDMETHODCALLTYPE get_Source(LPWSTR*) = 0;
    virtual HRESULT STDMETHODCALLTYPE Navigate(LPCWSTR) = 0;
};
using CreateEnvironmentFn = HRESULT(WINAPI*)(PCWSTR, PCWSTR, void*,
                                             ICreateEnvironmentHandler*);

template <typename Fn>
struct HandlerBase : Fn {
    LONG refs = 1;
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        if (iid == IID_IUnknown) { *out = static_cast<IUnknown*>(this); AddRef(); return S_OK; }
        *out = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return InterlockedIncrement(&refs); }
    ULONG STDMETHODCALLTYPE Release() override {
        const LONG left = InterlockedDecrement(&refs);
        if (left == 0) delete this;
        return static_cast<ULONG>(left);
    }
};

// Explorer's desktop icon layer: ask Progman to spawn a WorkerW (the
// long-standing 0x052C message), then find the WorkerW that sits behind
// SHELLDLL_DefView. Falls back to Progman itself when the spawn/search
// fails (some Windows builds keep icons directly on Progman).
HWND DesktopHostWindow() {
    HWND progman = FindWindowW(L"Progman", nullptr);
    if (!progman) return nullptr;
    DWORD_PTR result = 0;
    SendMessageTimeoutW(progman, 0x052C, 0, 0, SMTO_NORMAL, 1000, &result);
    HWND worker = nullptr;
    EnumWindows([](HWND top, LPARAM data) -> BOOL {
        HWND defView = FindWindowExW(top, nullptr, L"SHELLDLL_DefView", nullptr);
        if (!defView) return TRUE;
        // The wallpaper WorkerW is the sibling right after the icon host.
        HWND sibling = FindWindowExW(nullptr, top, L"WorkerW", nullptr);
        *reinterpret_cast<HWND*>(data) = sibling;
        return FALSE;
    }, reinterpret_cast<LPARAM>(&worker));
    return worker ? worker : progman;
}

bool ForegroundIsFullscreen() {
    HWND fg = GetForegroundWindow();
    if (!fg) return false;
    wchar_t cls[64]{};
    GetClassNameW(fg, cls, 64);
    if (!wcscmp(cls, L"Progman") || !wcscmp(cls, L"WorkerW") ||
        !wcscmp(cls, L"Shell_TrayWnd"))
        return false;
    RECT rect{};
    if (!GetWindowRect(fg, &rect)) return false;
    MONITORINFO info{}; info.cbSize = sizeof(info);
    if (!GetMonitorInfoW(MonitorFromWindow(fg, MONITOR_DEFAULTTONEAREST), &info))
        return false;
    return rect.left <= info.rcMonitor.left && rect.top <= info.rcMonitor.top &&
           rect.right >= info.rcMonitor.right && rect.bottom >= info.rcMonitor.bottom;
}
} // namespace

struct WallpaperHost::Impl {
    HWND host = nullptr;
    ICoreWebView2Controller* controller = nullptr;
    ICoreWebView2* webview = nullptr;
    HMODULE loader = nullptr;
    dynamic_wallpaper::Scene scene;
    dynamic_wallpaper::Preferences prefs;
    bool locked = false;
    bool playing = false;
    static constexpr UINT_PTR kTimer = 1;

    void ApplyPolicy() {
        SYSTEM_POWER_STATUS power{};
        const bool havePower = GetSystemPowerStatus(&power) != FALSE;
        dynamic_wallpaper::Environment env;
        env.fullscreenApp = ForegroundIsFullscreen();
        env.onBattery = havePower && power.ACLineStatus == 0;
        env.batterySaver = havePower && power.SystemStatusFlag != 0;
        env.sessionLocked = locked;
        env.monitorCount = GetSystemMetrics(SM_CMONITORS);
        const auto decision = dynamic_wallpaper::Decide(scene, prefs, env);
        if (controller && decision.play != playing) {
            controller->put_IsVisible(decision.play ? TRUE : FALSE);
            playing = decision.play;
        }
    }
    static LRESULT CALLBACK WndProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
        auto* self = reinterpret_cast<Impl*>(
            GetWindowLongPtrW(hwnd, GWLP_USERDATA));
        switch (msg) {
            case WM_TIMER:
                if (self && wp == kTimer) self->ApplyPolicy();
                return 0;
            case WM_WTSSESSION_CHANGE:
                if (self) {
                    if (wp == WTS_SESSION_LOCK) self->locked = true;
                    if (wp == WTS_SESSION_UNLOCK) self->locked = false;
                    self->ApplyPolicy();
                }
                return 0;
            case WM_SIZE:
                if (self && self->controller) {
                    RECT bounds{0, 0, LOWORD(lp), HIWORD(lp)};
                    self->controller->put_Bounds(bounds);
                }
                return 0;
            default:
                return DefWindowProcW(hwnd, msg, wp, lp);
        }
    }
};

WallpaperHost::~WallpaperHost() { StopDynamic(); }

bool WallpaperHost::SetWallpaper(const std::string& imagePath) {
    const std::wstring wide = Widen(imagePath);
    if (wide.empty()) return false;
    return SystemParametersInfoW(SPI_SETDESKWALLPAPER, 0,
                                 const_cast<wchar_t*>(wide.c_str()),
                                 SPIF_UPDATEINIFILE | SPIF_SENDCHANGE) != FALSE;
}

bool WallpaperHost::StartDynamic(const std::string& sceneHtmlPath,
                                 const std::string& fallbackImagePath,
                                 const dynamic_wallpaper::Scene& scene,
                                 const dynamic_wallpaper::Preferences& prefs) {
    StopDynamic();
    auto* impl = new Impl();
    impl->scene = scene;
    impl->prefs = prefs;
    impl_ = impl;
    const auto fallback = [&] {
        mode_ = SetWallpaper(fallbackImagePath) ? Mode::StaticFallback : Mode::None;
        return mode_ == Mode::StaticFallback;
    };
    // WebView2 first: probe the loader DLL shipped with the runtime.
    impl->loader = LoadLibraryW(L"WebView2Loader.dll");
    if (!impl->loader) return fallback();
    const auto createEnv = reinterpret_cast<CreateEnvironmentFn>(
        GetProcAddress(impl->loader, "CreateCoreWebView2EnvironmentWithOptions"));
    if (!createEnv) return fallback();
    HWND parent = DesktopHostWindow();
    if (!parent) return fallback();
    static const wchar_t* kClass = L"DeskBrainDynamicWallpaper";
    WNDCLASSW wc{};
    wc.lpfnWndProc = Impl::WndProc;
    wc.hInstance = GetModuleHandleW(nullptr);
    wc.lpszClassName = kClass;
    RegisterClassW(&wc); // already-registered is fine
    RECT screen{GetSystemMetrics(SM_XVIRTUALSCREEN), GetSystemMetrics(SM_YVIRTUALSCREEN),
                GetSystemMetrics(SM_XVIRTUALSCREEN) + GetSystemMetrics(SM_CXVIRTUALSCREEN),
                GetSystemMetrics(SM_YVIRTUALSCREEN) + GetSystemMetrics(SM_CYVIRTUALSCREEN)};
    impl->host = CreateWindowExW(WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW, kClass,
                                 L"DeskBrain Dynamic Wallpaper", WS_CHILD | WS_VISIBLE,
                                 screen.left, screen.top,
                                 screen.right - screen.left,
                                 screen.bottom - screen.top,
                                 parent, nullptr, wc.hInstance, nullptr);
    if (!impl->host) return fallback();
    SetWindowLongPtrW(impl->host, GWLP_USERDATA,
                      reinterpret_cast<LONG_PTR>(impl));
    WTSRegisterSessionNotification(impl->host, NOTIFY_FOR_THIS_SESSION);

    struct ControllerHandler : HandlerBase<ICreateControllerHandler> {
        Impl* impl;
        std::wstring url;
        HRESULT STDMETHODCALLTYPE Invoke(HRESULT hr,
                                         ICoreWebView2Controller* controller) override {
            if (FAILED(hr) || !controller) return hr;
            impl->controller = controller;
            controller->AddRef();
            RECT bounds{};
            GetClientRect(impl->host, &bounds);
            controller->put_Bounds(bounds);
            if (SUCCEEDED(controller->get_CoreWebView2(&impl->webview)) &&
                impl->webview) {
                impl->webview->Navigate(url.c_str());
                impl->playing = true;
                impl->ApplyPolicy();
            }
            return S_OK;
        }
    };
    struct EnvironmentHandler : HandlerBase<ICreateEnvironmentHandler> {
        Impl* impl;
        std::wstring url;
        HRESULT STDMETHODCALLTYPE Invoke(HRESULT hr,
                                         ICoreWebView2Environment* env) override {
            if (FAILED(hr) || !env) return hr;
            auto* handler = new ControllerHandler();
            handler->impl = impl;
            handler->url = url;
            const HRESULT created =
                env->CreateCoreWebView2Controller(impl->host, handler);
            handler->Release();
            return created;
        }
    };
    const int fps = dynamic_wallpaper::BaseFps(scene, prefs);
    std::wstring url = L"file:///" + Widen(sceneHtmlPath);
    for (auto& ch : url) if (ch == L'\\') ch = L'/';
    url += L"?fps=" + std::to_wstring(fps);
    auto* handler = new EnvironmentHandler();
    handler->impl = impl;
    handler->url = url;
    const std::wstring userData = AppDataDir() + L"\\webview2-wallpaper";
    const HRESULT hr = createEnv(nullptr, userData.c_str(), nullptr, handler);
    handler->Release();
    if (FAILED(hr)) return fallback();
    SetTimer(impl->host, Impl::kTimer, 2000, nullptr);
    mode_ = Mode::DynamicWebView2;
    return true;
}

void WallpaperHost::StopDynamic() {
    if (!impl_) { mode_ = Mode::None; return; }
    if (impl_->host) {
        KillTimer(impl_->host, Impl::kTimer);
        WTSUnRegisterSessionNotification(impl_->host);
    }
    if (impl_->controller) { impl_->controller->Close(); impl_->controller->Release(); }
    if (impl_->webview) impl_->webview->Release();
    if (impl_->host) DestroyWindow(impl_->host);
    if (impl_->loader) FreeLibrary(impl_->loader);
    delete impl_;
    impl_ = nullptr;
    mode_ = Mode::None;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
WallpaperHost::~WallpaperHost() = default;
bool WallpaperHost::SetWallpaper(const std::string&) { return false; }
bool WallpaperHost::StartDynamic(const std::string&, const std::string&,
                                 const dynamic_wallpaper::Scene&,
                                 const dynamic_wallpaper::Preferences&) {
    return false;
}
void WallpaperHost::StopDynamic() { mode_ = Mode::None; }
} // namespace deskbrain::platform::windows
#endif
