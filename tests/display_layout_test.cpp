#include "deskbrain/display_layout.h"
#include "test_framework.h"
using namespace deskbrain::display;
int main() {
    Monitor primary{{0, 0, 1920, 1080}, {0, 0, 1920, 1040}, 96, true};
    Monitor second{{1920, 0, 2560, 1440}, {1920, 0, 2560, 1400}, 144, false};
    CHECK(ParseEdge("left") == Edge::Left);
    CHECK(ParseEdge("bogus") == Edge::Bottom);
    CHECK(ScaleForDpi(52, 96) == 52);
    CHECK(ScaleForDpi(52, 144) == 78);
    CHECK(ScaleForDpi(52, 0) == 52);
    // Bottom dock centered in work area, sitting above the taskbar.
    auto p = PlaceDock(primary, Edge::Bottom, 10, 52);
    CHECK(p.rect.y + p.rect.height == 1040);
    CHECK(p.rect.x > 0 && p.rect.x + p.rect.width < 1920);
    CHECK(p.iconSize == 52 && p.itemPitch == 60);
    // Left/right docks hug their edge.
    p = PlaceDock(primary, Edge::Left, 6, 52);
    CHECK(p.rect.x == 0 && p.rect.height > p.rect.width);
    p = PlaceDock(primary, Edge::Right, 6, 52);
    CHECK(p.rect.x + p.rect.width == 1920);
    // Huge item count clamps to the monitor instead of overflowing it.
    p = PlaceDock(primary, Edge::Bottom, 200, 96);
    CHECK(p.rect.width <= 1920 && p.rect.x >= 0);
    // DPI scaling on the second monitor.
    p = PlaceDock(second, Edge::Bottom, 8, 52);
    CHECK(p.iconSize == 78);
    CHECK(p.rect.x >= 1920);
    // Grid math.
    CHECK(GridColumns(1000, 120, 16) == 7);
    CHECK(GridColumns(100, 120, 16) == 1);
    const Rect cell = GridCell({0, 0, 1000, 800}, 8, 7, 120, 130, 16);
    CHECK(cell.x == 136 && cell.y == 146);
    // Monitor lookup incl. fallback to primary.
    const std::vector<Monitor> monitors{primary, second};
    CHECK(MonitorAtPoint(monitors, 100, 100) == 0);
    CHECK(MonitorAtPoint(monitors, 2000, 100) == 1);
    CHECK(MonitorAtPoint(monitors, -50, -50) == 0);
    CHECK(MonitorAtPoint({}, 0, 0) == -1);
    return dbtest::Report("display_layout");
}
