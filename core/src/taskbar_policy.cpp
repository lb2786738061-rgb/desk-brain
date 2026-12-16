#include "deskbrain/taskbar_policy.h"
namespace deskbrain::taskbar {
Decision Decide(const Preferences& prefs, const OriginalState& original) {
    Decision d;
    d.applyAutoHide = prefs.userAutoHide; // dockEnabled intentionally unused
    d.forceVisible = !prefs.userAutoHide;
    d.changedFromOriginal = original.known && d.applyAutoHide != original.autoHide;
    return d;
}
Decision Rescue() { return Decision{false, true, true}; }
std::optional<Decision> RestoreOnExit(const OriginalState& original, bool weChanged) {
    if (!original.known || !weChanged) return std::nullopt;
    return Decision{original.autoHide, !original.autoHide, false};
}
std::optional<HideMode> ParseHideMode(const std::string& value) {
    if (value == "never" || value == "off") return HideMode::Never;
    if (value == "auto-hide" || value == "native-auto-hide") return HideMode::NativeAutoHide;
    return std::nullopt; // includes "fully-hidden": forbidden by design
}
std::string ToString(HideMode mode) {
    return mode == HideMode::NativeAutoHide ? "native-auto-hide" : "never";
}
std::string SerializeRecovery(const RecoveryRecord& r) {
    return std::string("{\"version\":1,\"originalAutoHide\":") +
           (r.originalAutoHide ? "true" : "false") +
           ",\"weChanged\":" + (r.weChanged ? "true" : "false") + "}";
}
namespace {
std::optional<bool> BoolField(const std::string& json, const char* key) {
    const std::string needle = std::string("\"") + key + "\"";
    const auto pos = json.find(needle);
    if (pos == std::string::npos) return std::nullopt;
    const auto colon = json.find(':', pos + needle.size());
    if (colon == std::string::npos) return std::nullopt;
    const auto rest = json.substr(colon + 1);
    const auto first = rest.find_first_not_of(" \t\r\n");
    if (first == std::string::npos) return std::nullopt;
    if (rest.compare(first, 4, "true") == 0) return true;
    if (rest.compare(first, 5, "false") == 0) return false;
    return std::nullopt;
}
} // namespace
std::optional<RecoveryRecord> ParseRecovery(const std::string& json) {
    const auto original = BoolField(json, "originalAutoHide");
    const auto changed = BoolField(json, "weChanged");
    if (!original || !changed) return std::nullopt;
    return RecoveryRecord{*original, *changed};
}
} // namespace deskbrain::taskbar
