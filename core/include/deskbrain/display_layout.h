#pragma once
#include <string>
#include <vector>
namespace deskbrain::display {
struct Rect { int x = 0, y = 0, width = 0, height = 0; };
struct Monitor {
    Rect bounds;   // full monitor rectangle (virtual-screen coordinates)
    Rect workArea; // bounds minus taskbar/appbars
    int dpi = 96;
    bool primary = false;
};
enum class Edge { Bottom, Left, Right };
Edge ParseEdge(const std::string& value); // unknown -> Bottom
int ScaleForDpi(int value, int dpi);      // 96-dpi design units -> physical px
struct DockPlacement {
    Rect rect;
    int iconSize = 52;
    int itemPitch = 60; // icon + gap, physical px
};
// Center the Dock on the chosen edge of one monitor's work area, clamped so
// it never leaves the monitor even with many items or a small display.
DockPlacement PlaceDock(const Monitor& monitor, Edge edge, int itemCount,
                        int designIconSize);
// Launchpad grid: columns that fit a width, and the cell rect for an index.
int GridColumns(int availableWidth, int cellWidth, int gap);
Rect GridCell(const Rect& grid, int index, int columns, int cellWidth,
              int cellHeight, int gap);
// Monitor containing a point (for showing Dock/launchpad where the user is).
int MonitorAtPoint(const std::vector<Monitor>& monitors, int x, int y);
} // namespace deskbrain::display
