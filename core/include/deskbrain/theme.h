#pragma once
#include <map>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::theme {
// Theme tokens shared by core, UI CSS variables and resources/themes/*.json.
struct Theme {
    std::string id;
    std::string name;
    bool dark = true;
    std::map<std::string, std::string> tokens; // e.g. accent -> #7c5cff
};
// Required token names every theme must define.
const std::vector<std::string>& RequiredTokens();
bool IsHexColor(const std::string& value);
// Parse the flat theme JSON format used in resources/themes (string/bool
// fields plus a nested "tokens" object). Returns nullopt on malformed input.
std::optional<Theme> ParseThemeJson(const std::string& json);
// Human-readable validation problems; empty means valid.
std::vector<std::string> Validate(const Theme& theme);
// CSS custom properties block, e.g. for injection into the UI shell.
std::string ToCssVariables(const Theme& theme);
} // namespace deskbrain::theme
