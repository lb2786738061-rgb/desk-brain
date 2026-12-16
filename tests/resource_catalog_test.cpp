#include "deskbrain/resource_catalog.h"
#include "test_framework.h"
using namespace deskbrain::resources;
int main() {
    const std::string json = R"({"version":1,"entries":[
      {"id":"aurora-01","kind":"wallpaper","path":"wallpapers/aurora-01.svg","style":"aurora","palette":"#0b1020,#2dd4bf","sha256":"","bytes":1234},
      {"id":"icon-browser","kind":"icon","path":"icons/browser.svg","style":"line","palette":"#7c5cff","sha256":"","bytes":512}
    ]})";
    auto entries = ParseCatalogJson(json);
    CHECK(entries.has_value() && entries->size() == 2);
    CHECK(Validate(*entries).empty());
    CHECK(Filter(*entries, Kind::Wallpaper).size() == 1);
    CHECK(Filter(*entries, Kind::Wallpaper, "neon").empty());
    std::vector<Entry> bad = {{"a", Kind::Wallpaper, "../escape.svg", "", "", "zz", 0},
                              {"a", Kind::Unknown, "x.svg", "", "", "", 0}};
    CHECK(Validate(bad).size() >= 3);
    CHECK(!ParseCatalogJson("{}").has_value());
    return dbtest::Report("resource_catalog");
}
