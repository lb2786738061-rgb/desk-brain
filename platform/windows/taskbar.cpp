#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
namespace deskbrain::platform::windows {
// Skeleton: auto-hide via the documented appbar state; transparency via
// SetWindowCompositionAttribute is intentionally left for the real-desktop
// milestone because it is undocumented and version-sensitive.
bool Taskbar::Apply(const ShellOptions& options) {
    APPBARDATA data{};
    data.cbSize = sizeof(data);
    data.lParam = options.taskbarAutoHide ? ABS_AUTOHIDE : ABS_ALWAYSONTOP;
    return SHAppBarMessage(ABM_SETSTATE, &data) != 0;
}
void Taskbar::Restore() {
    APPBARDATA data{};
    data.cbSize = sizeof(data);
    data.lParam = ABS_ALWAYSONTOP;
    SHAppBarMessage(ABM_SETSTATE, &data);
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool Taskbar::Apply(const ShellOptions&) { return false; }
void Taskbar::Restore() {}
} // namespace deskbrain::platform::windows
#endif
