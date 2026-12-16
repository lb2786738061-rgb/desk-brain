#include "shell.h"
#include "window_enumeration.h"
#include "deskbrain/dock_model.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
namespace deskbrain::platform::windows {
// Skeleton: creates a layered, topmost, no-activate Dock window and refreshes
// its item model from core. Rendering (Direct2D/WebView2 host) is the next
// milestone; see docs/ROADMAP in README. Not yet verified on a real desktop.
bool DockWindow::Create(const ShellOptions& options) {
    (void)options;
    handle_ = CreateWindowExW(WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE |
                                  WS_EX_TOPMOST,
                              L"STATIC", L"DeskBrain Dock", WS_POPUP,
                              0, 0, 0, 0, nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    return handle_ != nullptr;
}
void DockWindow::Refresh() {
    dock::Preferences prefs;
    const auto running = EnumerateRunningApps();
    const auto items = dock::BuildItems(prefs, {}, running);
    (void)items; // handed to the renderer in the next milestone
}
void DockWindow::Destroy() {
    if (handle_) DestroyWindow(static_cast<HWND>(handle_));
    handle_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool DockWindow::Create(const ShellOptions&) { return false; }
void DockWindow::Refresh() {}
void DockWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
