#include "deskbrain/settings.h"
#include "test_framework.h"
using namespace deskbrain::settings;
int main() {
    auto v1 = ParseAndMigrate(R"({"version":1,"theme":"paper-light","wallpaper":"geo-03"})");
    CHECK(v1.version == kCurrentVersion);
    CHECK(v1.themeId == "paper-light" && v1.wallpaperId == "geo-03");
    CHECK(v1.dockShowRunning); // default from later schema
    auto v3 = ParseAndMigrate(
        R"({"version":3,"themeId":"neon","dockIconSize":500,"dockEdge":"top","pinnedApps":["a.exe","b.exe"]})");
    CHECK(v3.dockIconSize == 96);       // clamped
    CHECK(v3.dockEdge == "bottom");     // invalid edge repaired
    CHECK(v3.pinnedApps.size() == 2);
    auto roundTrip = ParseAndMigrate(Serialize(v3));
    CHECK(roundTrip.themeId == "neon" && roundTrip.pinnedApps.size() == 2);
    auto empty = ParseAndMigrate("{}");
    CHECK(empty.themeId == "midnight-aurora");
    return dbtest::Report("settings");
}
