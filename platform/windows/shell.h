#pragma once
// Windows shell surfaces. Skeleton stage: window creation, message loop and
// rendering land here; all state/logic stays in core + ui. Each surface is
// created hidden and shown by the app host once settings are loaded.
#include <string>
namespace deskbrain::platform::windows {
struct ShellOptions {
    std::string dockEdge = "bottom"; // bottom|left|right
    int dockIconSize = 52;
    bool taskbarAutoHide = false;
    bool dynamicIsland = true;
};
class DockWindow {
public:
    bool Create(const ShellOptions& options);
    void Refresh();  // re-enumerate running apps, rebuild via core dock model
    void Destroy();
private:
    void* handle_ = nullptr; // HWND
};
class Taskbar {
public:
    bool Apply(const ShellOptions& options); // transparency / auto-hide
    void Restore();                          // always restore on exit
};
class WallpaperHost {
public:
    // Static image/SVG wallpaper on Win10 22H2 + Win11 (no 25H2-only APIs).
    bool SetWallpaper(const std::string& imagePath);
};
class DynamicIsland {
public:
    bool Create();
    void ShowMessage(const std::string& title, const std::string& body);
    void Destroy();
private:
    void* handle_ = nullptr; // HWND
};
} // namespace deskbrain::platform::windows
