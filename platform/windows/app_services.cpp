#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <shlobj.h>
#include <fstream>
#include <sstream>
namespace deskbrain::platform::windows {
ShellOptions OptionsFromSettings(const settings::Settings& s) {
    ShellOptions o;
    o.dockEdge = s.dockEdge;
    o.dockIconSize = s.dockIconSize;
    o.dockShowRunning = s.dockShowRunning;
    o.dockMagnification = s.dockMagnification;
    o.taskbarAutoHide = s.taskbarAutoHide;
    o.dynamicIsland = s.dynamicIsland;
    o.pinnedApps = s.pinnedApps;
    return o;
}
namespace {
BOOL CALLBACK MonitorProc(HMONITOR monitor, HDC, LPRECT, LPARAM data) {
    auto& out = *reinterpret_cast<std::vector<display::Monitor>*>(data);
    MONITORINFOEXW info{}; info.cbSize = sizeof(info);
    if (!GetMonitorInfoW(monitor, &info)) return TRUE;
    UINT dpiX = 96, dpiY = 96;
    using GetDpiFn = HRESULT(WINAPI*)(HMONITOR, int, UINT*, UINT*);
    if (const HMODULE shcore = LoadLibraryW(L"shcore.dll")) {
        if (const auto fn = reinterpret_cast<GetDpiFn>(
                GetProcAddress(shcore, "GetDpiForMonitor")))
            fn(monitor, 0 /*MDT_EFFECTIVE_DPI*/, &dpiX, &dpiY);
        FreeLibrary(shcore);
    }
    display::Monitor m;
    m.bounds = {info.rcMonitor.left, info.rcMonitor.top,
                info.rcMonitor.right - info.rcMonitor.left,
                info.rcMonitor.bottom - info.rcMonitor.top};
    m.workArea = {info.rcWork.left, info.rcWork.top,
                  info.rcWork.right - info.rcWork.left,
                  info.rcWork.bottom - info.rcWork.top};
    m.dpi = static_cast<int>(dpiX);
    m.primary = (info.dwFlags & MONITORINFOF_PRIMARY) != 0;
    out.push_back(m);
    return TRUE;
}
std::wstring SettingsPath() { return AppDataDir() + L"\\settings.json"; }
} // namespace
std::vector<display::Monitor> EnumerateMonitors() {
    std::vector<display::Monitor> monitors;
    EnumDisplayMonitors(nullptr, nullptr, MonitorProc,
                        reinterpret_cast<LPARAM>(&monitors));
    if (monitors.empty()) {
        display::Monitor fallback;
        fallback.bounds = {0, 0, GetSystemMetrics(SM_CXSCREEN),
                           GetSystemMetrics(SM_CYSCREEN)};
        fallback.workArea = fallback.bounds;
        fallback.primary = true;
        monitors.push_back(fallback);
    }
    return monitors;
}
std::wstring AppDataDir() {
    PWSTR raw = nullptr;
    std::wstring dir;
    if (SUCCEEDED(SHGetKnownFolderPath(FOLDERID_RoamingAppData, 0, nullptr, &raw)) && raw)
        dir = std::wstring(raw) + L"\\DeskBrain";
    CoTaskMemFree(raw);
    if (!dir.empty()) SHCreateDirectoryExW(nullptr, dir.c_str(), nullptr);
    return dir;
}
settings::Settings LoadSettings() {
    std::ifstream in(SettingsPath(), std::ios::binary);
    if (!in) return settings::Settings{};
    std::ostringstream buffer; buffer << in.rdbuf();
    return settings::ParseAndMigrate(buffer.str());
}
bool SaveSettings(const settings::Settings& settings) {
    std::ofstream out(SettingsPath(), std::ios::binary | std::ios::trunc);
    if (!out) return false;
    out << settings::Serialize(settings::Clamp(settings));
    return static_cast<bool>(out);
}
namespace {
const wchar_t* kRunKey = L"Software\\Microsoft\\Windows\\CurrentVersion\\Run";
const wchar_t* kRunValue = L"DeskBrain";
std::wstring ExePath() {
    wchar_t path[MAX_PATH * 2]{};
    GetModuleFileNameW(nullptr, path, ARRAYSIZE(path));
    return path;
}
} // namespace
bool AutostartEnabled() {
    wchar_t value[MAX_PATH * 2]{}; DWORD bytes = sizeof(value);
    return RegGetValueW(HKEY_CURRENT_USER, kRunKey, kRunValue, RRF_RT_REG_SZ,
                        nullptr, value, &bytes) == ERROR_SUCCESS;
}
bool SetAutostart(bool enabled) {
    HKEY key = nullptr;
    if (RegCreateKeyExW(HKEY_CURRENT_USER, kRunKey, 0, nullptr, 0,
                        KEY_SET_VALUE, nullptr, &key, nullptr) != ERROR_SUCCESS)
        return false;
    LONG result;
    if (enabled) {
        const std::wstring command = L"\"" + ExePath() + L"\"";
        result = RegSetValueExW(key, kRunValue, 0, REG_SZ,
            reinterpret_cast<const BYTE*>(command.c_str()),
            static_cast<DWORD>((command.size() + 1) * sizeof(wchar_t)));
    } else {
        result = RegDeleteValueW(key, kRunValue);
        if (result == ERROR_FILE_NOT_FOUND) result = ERROR_SUCCESS;
    }
    RegCloseKey(key);
    return result == ERROR_SUCCESS;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
ShellOptions OptionsFromSettings(const settings::Settings& s) {
    ShellOptions o; o.dockEdge = s.dockEdge; o.dockIconSize = s.dockIconSize;
    o.taskbarAutoHide = s.taskbarAutoHide; o.pinnedApps = s.pinnedApps; return o;
}
std::vector<display::Monitor> EnumerateMonitors() { return {}; }
std::wstring AppDataDir() { return {}; }
settings::Settings LoadSettings() { return {}; }
bool SaveSettings(const settings::Settings&) { return false; }
bool AutostartEnabled() { return false; }
bool SetAutostart(bool) { return false; }
} // namespace deskbrain::platform::windows
#endif
