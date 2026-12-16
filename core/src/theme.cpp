#include "deskbrain/theme.h"
#include <cctype>
namespace deskbrain::theme {
const std::vector<std::string>& RequiredTokens() {
    static const std::vector<std::string> tokens = {
        "accent", "accent-2", "background", "surface", "surface-glass",
        "text", "text-muted", "border", "success", "warning", "danger",
        "radius", "blur", "shadow"};
    return tokens;
}
bool IsHexColor(const std::string& v) {
    if (v.size() != 4 && v.size() != 7 && v.size() != 9) return false;
    if (v[0] != '#') return false;
    for (std::size_t i = 1; i < v.size(); ++i)
        if (!std::isxdigit(static_cast<unsigned char>(v[i]))) return false;
    return true;
}
namespace {
// Minimal JSON string-field extractor for our own flat theme format.
std::optional<std::string> StringField(const std::string& json, const std::string& key,
                                       std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return std::nullopt;
    std::string out;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) { out += json[++i]; continue; }
        if (json[i] == '"') return out;
        out += json[i];
    }
    return std::nullopt;
}
} // namespace
std::optional<Theme> ParseThemeJson(const std::string& json) {
    Theme theme;
    auto id = StringField(json, "id");
    auto name = StringField(json, "name");
    if (!id || !name) return std::nullopt;
    theme.id = *id;
    theme.name = *name;
    theme.dark = json.find("\"dark\": true") != std::string::npos ||
                 json.find("\"dark\":true") != std::string::npos;
    const auto tokensPos = json.find("\"tokens\"");
    if (tokensPos == std::string::npos) return std::nullopt;
    for (const auto& token : RequiredTokens())
        if (auto value = StringField(json, token, tokensPos)) theme.tokens[token] = *value;
    // Also accept extra tokens present in the file (forward compatibility).
    return theme;
}
std::vector<std::string> Validate(const Theme& theme) {
    std::vector<std::string> problems;
    if (theme.id.empty()) problems.push_back("missing id");
    if (theme.name.empty()) problems.push_back("missing name");
    for (const auto& token : RequiredTokens()) {
        auto it = theme.tokens.find(token);
        if (it == theme.tokens.end()) { problems.push_back("missing token: " + token); continue; }
        const bool colorToken = token != "radius" && token != "blur" && token != "shadow" &&
                                token != "surface-glass";
        if (colorToken && !IsHexColor(it->second))
            problems.push_back("token not a hex color: " + token + "=" + it->second);
        if (it->second.empty()) problems.push_back("empty token: " + token);
    }
    return problems;
}
std::string ToCssVariables(const Theme& theme) {
    std::string out = ":root{\n";
    for (const auto& [k, v] : theme.tokens) out += "  --db-" + k + ": " + v + ";\n";
    out += "}\n";
    return out;
}
} // namespace deskbrain::theme
