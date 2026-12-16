#include "window_enumeration.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <dwmapi.h>
#include <psapi.h>
#include <propkey.h>
#include <propsys.h> // IPropertyStore
#include <shlobj.h>
#include <wrl/client.h>
#include <algorithm>
#include <filesystem>
#include <map>
namespace deskbrain::platform::windows {
namespace {
std::wstring ImagePath(DWORD pid) {
    HANDLE process = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (!process) return {};
    std::wstring path(32768, L'\0');
    DWORD size = static_cast<DWORD>(path.size());
    if (QueryFullProcessImageNameW(process, 0, path.data(), &size)) {
        CloseHandle(process);
        path.resize(size);
        return path;
    }
    // Restricted processes may still expose a device path.
    const DWORD len = GetProcessImageFileNameW(process, path.data(),
                                               static_cast<DWORD>(path.size()));
    CloseHandle(process);
    if (!len) return {};
    path.resize(len);
    wchar_t drives[512]{};
    const DWORD total = GetLogicalDriveStringsW(ARRAYSIZE(drives), drives);
    if (!total || total >= ARRAYSIZE(drives)) return {};
    for (const wchar_t* drive = drives; *drive; drive += wcslen(drive) + 1) {
        wchar_t name[3]{drive[0], drive[1], L'\0'};
        wchar_t device[MAX_PATH]{};
        if (!QueryDosDeviceW(name, device, ARRAYSIZE(device))) continue;
        const std::size_t deviceLen = wcslen(device);
        if (path.size() > deviceLen && _wcsnicmp(path.c_str(), device, deviceLen) == 0 &&
            path[deviceLen] == L'\\')
            return std::wstring(name) + path.substr(deviceLen);
    }
    return {};
}
bool SameFileName(const std::wstring& path, const wchar_t* name) {
    return _wcsicmp(std::filesystem::path(path).filename().c_str(), name) == 0;
}
std::string Utf8(const std::wstring& wide) {
    if (wide.empty()) return {};
    const int size = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, nullptr, 0, nullptr, nullptr);
    std::string out(size > 0 ? size - 1 : 0, '\0');
    if (size > 1) WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, out.data(), size, nullptr, nullptr);
    return out;
}
std::wstring AppUserModelId(HWND frame) {
    Microsoft::WRL::ComPtr<IPropertyStore> properties;
    if (FAILED(SHGetPropertyStoreForWindow(frame, IID_PPV_ARGS(&properties)))) return {};
    PROPVARIANT id{};
    std::wstring result;
    if (SUCCEEDED(properties->GetValue(PKEY_AppUserModel_ID, &id)) &&
        id.vt == VT_LPWSTR && id.pwszVal)
        result = id.pwszVal;
    PropVariantClear(&id);
    return result;
}
// Resolve an ApplicationFrameHost frame to the hosted app's real executable.
// Works for every UWP/store app; the AppUserModelID cache keeps the Dock item
// alive while the app is minimized/suspended and its CoreWindow is detached.
std::wstring HostedApplication(HWND frame, DWORD hostPid) {
    static std::map<std::wstring, std::wstring> byAppId;
    static std::map<HWND, std::wstring> byFrame;
    const std::wstring appId = AppUserModelId(frame);
    struct Search {
        DWORD host;
        std::map<DWORD, std::wstring> images;
        std::wstring best;
        long long bestScore = -1;
    } search{hostPid};
    EnumChildWindows(frame, [](HWND child, LPARAM data) -> BOOL {
        auto& result = *reinterpret_cast<Search*>(data);
        DWORD pid = 0;
        GetWindowThreadProcessId(child, &pid);
        if (!pid || pid == result.host) return TRUE;
        auto found = result.images.find(pid);
        if (found == result.images.end())
            found = result.images.emplace(pid, ImagePath(pid)).first;
        const auto& image = found->second;
        if (image.empty() || SameFileName(image, L"ApplicationFrameHost.exe") ||
            SameFileName(image, L"RuntimeBroker.exe"))
            return TRUE;
        wchar_t className[96]{};
        GetClassNameW(child, className, ARRAYSIZE(className));
        RECT rect{};
        GetWindowRect(child, &rect);
        const long long area = std::max<LONG>(0, rect.right - rect.left) *
                               std::max<LONG>(0, rect.bottom - rect.top);
        long long score = std::min<long long>(area / 10000, 50);
        if (wcscmp(className, L"Windows.UI.Core.CoreWindow") == 0) score += 100;
        if (IsWindowVisible(child)) score += 20;
        if (GetWindowTextLengthW(child)) score += 5;
        if (score > result.bestScore) { result.bestScore = score; result.best = image; }
        return TRUE;
    }, reinterpret_cast<LPARAM>(&search));
    if (!search.best.empty()) {
        if (byAppId.size() > 256 || byFrame.size() > 256) { byAppId.clear(); byFrame.clear(); }
        if (!appId.empty()) byAppId[appId] = search.best;
        byFrame[frame] = search.best;
        return search.best;
    }
    if (!appId.empty()) {
        auto cached = byAppId.find(appId);
        if (cached != byAppId.end()) return cached->second;
    }
    auto cached = byFrame.find(frame);
    return cached == byFrame.end() ? std::wstring{} : cached->second;
}
bool IsTaskbarWindow(HWND window) {
    if (!IsWindowVisible(window)) return false;
    const auto extended = GetWindowLongPtrW(window, GWL_EXSTYLE);
    if (GetWindow(window, GW_OWNER) && !(extended & WS_EX_APPWINDOW)) return false;
    if ((extended & WS_EX_TOOLWINDOW) && !(extended & WS_EX_APPWINDOW)) return false;
    if ((extended & WS_EX_NOACTIVATE) && !(extended & WS_EX_APPWINDOW)) return false;
    DWORD cloaked = 0;
    if (SUCCEEDED(DwmGetWindowAttribute(window, DWMWA_CLOAKED, &cloaked, sizeof(cloaked))) &&
        cloaked)
        return false; // other virtual desktop / suspended shell surface
    // NOTE: no title requirement. Title-less app windows are real programs.
    wchar_t name[64]{};
    GetClassNameW(window, name, ARRAYSIZE(name));
    for (const auto* shell : {L"Progman", L"WorkerW", L"Shell_TrayWnd", L"Shell_SecondaryTrayWnd"})
        if (!wcscmp(name, shell)) return false;
    DWORD pid = 0;
    GetWindowThreadProcessId(window, &pid);
    return pid && pid != GetCurrentProcessId();
}
struct RawWindow { HWND handle; std::wstring image; };
std::vector<RawWindow> RawWindows() {
    std::vector<RawWindow> windows;
    std::map<DWORD, std::wstring> images;
    struct Context { std::vector<RawWindow>* windows; std::map<DWORD, std::wstring>* images; };
    Context context{&windows, &images};
    EnumWindows([](HWND window, LPARAM data) -> BOOL {
        auto& ctx = *reinterpret_cast<Context*>(data);
        if (!IsTaskbarWindow(window)) return TRUE;
        DWORD pid = 0;
        GetWindowThreadProcessId(window, &pid);
        auto found = ctx.images->find(pid);
        if (found == ctx.images->end()) found = ctx.images->emplace(pid, ImagePath(pid)).first;
        std::wstring image = found->second;
        if (SameFileName(image, L"ApplicationFrameHost.exe"))
            image = HostedApplication(window, pid);
        if (image.empty()) return TRUE;
        ctx.windows->push_back({window, image});
        return TRUE;
    }, reinterpret_cast<LPARAM>(&context));
    return windows;
}
} // namespace
std::vector<dock::ProgramWindow> EnumerateProgramWindows() {
    std::vector<dock::ProgramWindow> out;
    for (const auto& raw : RawWindows()) {
        wchar_t title[256]{};
        GetWindowTextW(raw.handle, title, ARRAYSIZE(title));
        out.push_back({Utf8(raw.image), Utf8(title),
                       reinterpret_cast<std::uint64_t>(raw.handle),
                       IsIconic(raw.handle) != FALSE});
    }
    return out;
}
std::vector<dock::RunningApp> EnumerateRunningApps() {
    std::vector<dock::RunningApp> apps;
    std::map<std::string, std::size_t> seen;
    for (const auto& window : EnumerateProgramWindows()) {
        const std::string key = dock::DefaultPathKey(window.executable);
        auto found = seen.find(key);
        if (found != seen.end()) {
            apps[found->second].windows.push_back(window.handle);
            continue;
        }
        seen.emplace(key, apps.size());
        apps.push_back({window.executable, dock::EntryName(window.executable),
                        false, window.handle, {window.handle}});
    }
    return apps;
}
bool ActivateWindow(std::uint64_t handle) {
    const HWND window = reinterpret_cast<HWND>(handle);
    if (!IsWindow(window)) return false;
    if (IsIconic(window)) ShowWindow(window, SW_RESTORE);
    return SetForegroundWindow(window) != FALSE || GetForegroundWindow() == window;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
std::vector<dock::ProgramWindow> EnumerateProgramWindows() { return {}; }
std::vector<dock::RunningApp> EnumerateRunningApps() { return {}; }
bool ActivateWindow(std::uint64_t) { return false; }
} // namespace deskbrain::platform::windows
#endif
