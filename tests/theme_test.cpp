#include "deskbrain/theme.h"
#include "test_framework.h"
using namespace deskbrain::theme;
int main() {
    const std::string json = R"JSON({
      "id": "midnight-aurora", "name": "Midnight Aurora", "dark": true,
      "tokens": {
        "accent": "#7c5cff", "accent-2": "#2dd4bf", "background": "#0b1020",
        "surface": "#151b31", "surface-glass": "rgba(21,27,49,0.55)",
        "text": "#f4f6ff", "text-muted": "#9aa4c7", "border": "#2a3357",
        "success": "#34d399", "warning": "#fbbf24", "danger": "#f87171",
        "radius": "18px", "blur": "24px", "shadow": "0 18px 50px rgba(0,0,0,0.45)"
      }
    })JSON";
    auto theme = ParseThemeJson(json);
    CHECK(theme.has_value());
    CHECK(theme->dark);
    CHECK(Validate(*theme).empty());
    CHECK(ToCssVariables(*theme).find("--db-accent: #7c5cff;") != std::string::npos);
    CHECK(IsHexColor("#abc") && IsHexColor("#aabbcc") && !IsHexColor("red") && !IsHexColor("#xyz"));
    auto broken = ParseThemeJson(R"JSON({"id":"x","name":"X","dark":false,"tokens":{"accent":"red"}})JSON");
    CHECK(broken.has_value());
    CHECK(!Validate(*broken).empty());
    CHECK(!ParseThemeJson("{}").has_value());
    return dbtest::Report("theme");
}
