#include "deskbrain/display_layout.h"
#include <algorithm>
namespace deskbrain::display {
Edge ParseEdge(const std::string& value) {
    if (value == "left") return Edge::Left;
    if (value == "right") return Edge::Right;
    return Edge::Bottom;
}
int ScaleForDpi(int value, int dpi) {
    if (dpi <= 0) dpi = 96;
    return std::max(1, (value * dpi + 48) / 96);
}
DockPlacement PlaceDock(const Monitor& m, Edge edge, int itemCount, int designIconSize) {
    DockPlacement p;
    p.iconSize = ScaleForDpi(std::clamp(designIconSize, 32, 96), m.dpi);
    const int gap = ScaleForDpi(8, m.dpi);
    const int pad = ScaleForDpi(10, m.dpi);
    p.itemPitch = p.iconSize + gap;
    const int count = std::max(1, itemCount);
    const int length = pad * 2 + count * p.iconSize + (count - 1) * gap;
    const int thickness = pad * 2 + p.iconSize;
    const Rect& w = m.workArea.width > 0 ? m.workArea : m.bounds;
    if (edge == Edge::Bottom) {
        const int width = std::min(length, w.width);
        p.rect = {w.x + (w.width - width) / 2, w.y + w.height - thickness, width, thickness};
    } else {
        const int height = std::min(length, w.height);
        const int x = edge == Edge::Left ? w.x : w.x + w.width - thickness;
        p.rect = {x, w.y + (w.height - height) / 2, thickness, height};
    }
    return p;
}
int GridColumns(int availableWidth, int cellWidth, int gap) {
    if (cellWidth <= 0) return 1;
    return std::max(1, (availableWidth + gap) / (cellWidth + gap));
}
Rect GridCell(const Rect& grid, int index, int columns, int cellWidth, int cellHeight, int gap) {
    columns = std::max(1, columns);
    const int col = index % columns, row = index / columns;
    return {grid.x + col * (cellWidth + gap), grid.y + row * (cellHeight + gap),
            cellWidth, cellHeight};
}
int MonitorAtPoint(const std::vector<Monitor>& monitors, int x, int y) {
    for (int i = 0; i < static_cast<int>(monitors.size()); ++i) {
        const Rect& b = monitors[i].bounds;
        if (x >= b.x && x < b.x + b.width && y >= b.y && y < b.y + b.height) return i;
    }
    for (int i = 0; i < static_cast<int>(monitors.size()); ++i)
        if (monitors[i].primary) return i;
    return monitors.empty() ? -1 : 0;
}
} // namespace deskbrain::display
