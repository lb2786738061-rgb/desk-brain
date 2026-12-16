#pragma once
// Window enumeration: the platform half of "opened programs must be findable".
// Boundary: this layer only *reports* windows/apps; all grouping, dedupe and
// Dock layout decisions live in deskbrain::dock (core, unit-tested on Linux).
#include "deskbrain/dock_model.h"
#include <cstdint>
#include <string>
#include <vector>
namespace deskbrain::platform::windows {
// All taskbar-style top-level windows. Empty titles are kept; tool windows,
// owned popups, cloaked (other-desktop) windows and shell surfaces are not.
std::vector<dock::ProgramWindow> EnumerateProgramWindows();
// Running apps grouped by resolved executable. ApplicationFrameHost frames
// are resolved to the real UWP app exe (not just Windows Settings), UNC and
// extended-length paths are normalized, and minimized/suspended UWP apps are
// kept via an AppUserModelID -> exe cache.
std::vector<dock::RunningApp> EnumerateRunningApps();
// Bring a window forward, restoring it first if minimized.
bool ActivateWindow(std::uint64_t handle);
} // namespace deskbrain::platform::windows
