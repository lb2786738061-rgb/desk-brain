#pragma once
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::resources {
enum class Kind { Wallpaper, Icon, Theme, WidgetSkin, Cursor, Sound,
                  DynamicWallpaper, Unknown };
struct Entry {
    std::string id;
    Kind kind = Kind::Unknown;
    std::string path;      // relative to resources/
    std::string style;     // e.g. aurora, neon, geometric
    std::string palette;   // dominant colors, comma separated hex
    std::string sha256;    // hex digest of file contents (may be empty)
    long long bytes = 0;
};
Kind ParseKind(const std::string& text);
std::string KindName(Kind kind);
// Parse resources/catalog.json ("entries": [ {...}, ... ]).
std::optional<std::vector<Entry>> ParseCatalogJson(const std::string& json);
// Structural validation: unique ids, known kinds, relative paths, hash shape.
std::vector<std::string> Validate(const std::vector<Entry>& entries);
std::vector<Entry> Filter(const std::vector<Entry>& entries, Kind kind,
                          const std::string& style = {});
} // namespace deskbrain::resources
