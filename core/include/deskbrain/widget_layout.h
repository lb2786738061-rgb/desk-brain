#pragma once
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::widgets {
// Desktop widget grid. Cells are unit squares; widgets span w x h cells.
struct Placement {
    std::string widgetId;
    int x = 0, y = 0, w = 1, h = 1;
};
struct Grid {
    int columns = 12;
    int rows = 8;
};
bool Overlaps(const Placement& a, const Placement& b);
bool Inside(const Grid& grid, const Placement& p);
// All placements valid and pairwise non-overlapping.
bool IsValidLayout(const Grid& grid, const std::vector<Placement>& placements);
// First free position (row-major) for a w x h widget, if any.
std::optional<Placement> FindFreeSpot(const Grid& grid,
                                      const std::vector<Placement>& placements,
                                      int w, int h, const std::string& widgetId = {});
// Move a widget; returns false (unchanged) if the target collides or leaves
// the grid.
bool TryMove(const Grid& grid, std::vector<Placement>& placements,
             const std::string& widgetId, int x, int y);
} // namespace deskbrain::widgets
