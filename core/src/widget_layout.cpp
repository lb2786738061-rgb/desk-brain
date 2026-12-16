#include "deskbrain/widget_layout.h"
namespace deskbrain::widgets {
bool Overlaps(const Placement& a, const Placement& b) {
    return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}
bool Inside(const Grid& grid, const Placement& p) {
    return p.w > 0 && p.h > 0 && p.x >= 0 && p.y >= 0 &&
           p.x + p.w <= grid.columns && p.y + p.h <= grid.rows;
}
bool IsValidLayout(const Grid& grid, const std::vector<Placement>& placements) {
    for (std::size_t i = 0; i < placements.size(); ++i) {
        if (!Inside(grid, placements[i])) return false;
        for (std::size_t j = i + 1; j < placements.size(); ++j)
            if (Overlaps(placements[i], placements[j])) return false;
    }
    return true;
}
std::optional<Placement> FindFreeSpot(const Grid& grid,
                                      const std::vector<Placement>& placements,
                                      int w, int h, const std::string& widgetId) {
    for (int y = 0; y + h <= grid.rows; ++y)
        for (int x = 0; x + w <= grid.columns; ++x) {
            Placement candidate{widgetId, x, y, w, h};
            bool free = true;
            for (const auto& p : placements) free = free && !Overlaps(candidate, p);
            if (free) return candidate;
        }
    return std::nullopt;
}
bool TryMove(const Grid& grid, std::vector<Placement>& placements,
             const std::string& widgetId, int x, int y) {
    for (auto& p : placements) {
        if (p.widgetId != widgetId) continue;
        Placement moved = p;
        moved.x = x;
        moved.y = y;
        if (!Inside(grid, moved)) return false;
        for (const auto& other : placements)
            if (other.widgetId != widgetId && Overlaps(moved, other)) return false;
        p = moved;
        return true;
    }
    return false;
}
} // namespace deskbrain::widgets
