#pragma once
#include <cstdint>
#include <functional>
#include <string>
#include <vector>
namespace deskbrain::dock {
// One open top-level window, as reported by the platform layer.
struct ProgramWindow {
    std::string executable;   // resolved exe path (UNC allowed)
    std::string title;        // may be empty; never a filter
    std::uint64_t handle = 0; // opaque platform handle (HWND on Windows)
    bool minimized = false;
};
// One running application (grouped windows sharing an executable).
struct RunningApp {
    std::string executable;
    std::string name;
    bool asWindows = false; // shown as window thumbnails instead of an icon
    std::uint64_t frontWindow = 0;
    std::vector<std::uint64_t> windows;
};
enum class Kind { Pinned, Running, Window, Separator, Launchpad, Trash };
struct Item {
    Kind kind = Kind::Pinned;
    std::string path;
    std::string name;
    bool running = false;      // running indicator dot
    std::uint64_t window = 0;  // front window / thumbnail window
    bool minimized = false;
};
struct Preferences {
    std::vector<std::string> pinned; // shortcut or exe paths, in order
    bool showRunning = true;
    bool runningAsWindows = false;   // preview thumbnails vs icons
    bool showLaunchpad = true;
    bool showTrash = true;
};
using PathKey = std::function<std::string(const std::string&)>;
// Case/separator-insensitive key; keeps UNC prefixes distinct from drives.
std::string DefaultPathKey(const std::string& path);
std::string EntryName(const std::string& path);
// Build the full Dock item list. Pinned items get running dots; running apps
// not already pinned appear after a separator, deduplicated by executable.
std::vector<Item> BuildItems(const Preferences& prefs,
                             const std::vector<std::string>& pinnedTargets,
                             const std::vector<RunningApp>& running,
                             const PathKey& key = DefaultPathKey);
// Append window thumbnails (preview mode) after a separator.
void AppendWindows(std::vector<Item>& items, const std::vector<ProgramWindow>& windows);
} // namespace deskbrain::dock
