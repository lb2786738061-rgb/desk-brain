#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
namespace deskbrain::platform::windows {
// Skeleton: top-center layered pill window. Media-session / notification
// plumbing (WinRT) lands with the real-desktop milestone.
bool DynamicIsland::Create() {
    const int screenWidth = GetSystemMetrics(SM_CXSCREEN);
    handle_ = CreateWindowExW(WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE |
                                  WS_EX_TOPMOST,
                              L"STATIC", L"DeskBrain Island", WS_POPUP,
                              screenWidth / 2 - 90, 12, 180, 36,
                              nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    if (handle_) ShowWindow(static_cast<HWND>(handle_), SW_SHOWNOACTIVATE);
    return handle_ != nullptr;
}
void DynamicIsland::ShowMessage(const std::string&, const std::string&) {}
void DynamicIsland::Destroy() {
    if (handle_) DestroyWindow(static_cast<HWND>(handle_));
    handle_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool DynamicIsland::Create() { return false; }
void DynamicIsland::ShowMessage(const std::string&, const std::string&) {}
void DynamicIsland::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
