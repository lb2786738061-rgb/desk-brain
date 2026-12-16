#include "deskbrain/widget_layout.h"
#include "test_framework.h"
using namespace deskbrain::widgets;
int main() {
    Grid grid{12, 8};
    std::vector<Placement> layout = {{"clock", 0, 0, 4, 2}, {"weather", 4, 0, 4, 2}};
    CHECK(IsValidLayout(grid, layout));
    CHECK(Overlaps({"a", 0, 0, 2, 2}, {"b", 1, 1, 2, 2}));
    CHECK(!Overlaps({"a", 0, 0, 2, 2}, {"b", 2, 0, 2, 2}));
    auto spot = FindFreeSpot(grid, layout, 4, 2, "calendar");
    CHECK(spot.has_value() && spot->x == 8 && spot->y == 0);
    CHECK(!TryMove(grid, layout, "weather", 0, 0));   // collision rejected
    CHECK(TryMove(grid, layout, "weather", 8, 0));
    CHECK(!TryMove(grid, layout, "weather", 10, 0));  // leaves grid
    CHECK(!FindFreeSpot(grid, layout, 13, 1).has_value());
    return dbtest::Report("widget_layout");
}
