#pragma once
#include <optional>
#include <string>
namespace deskbrain::taskbar {
// Hard rule, learned from the original project: DeskBrain NEVER makes the
// Windows taskbar fully hidden. There is deliberately no FullyHidden mode in
// this enum, so no setting, migration or Dock state can request one. The
// only hiding ever applied is Windows' native ABS_AUTOHIDE, which always
// reveals the taskbar when the pointer reaches the screen edge.
enum class HideMode { Never, NativeAutoHide };
struct Preferences {
    bool userAutoHide = false; // explicit user opt-in, default off
    bool dockEnabled = true;   // must NOT influence the taskbar (see Decide)
};
struct OriginalState {
    bool autoHide = false; // user's ABS_AUTOHIDE before DeskBrain touched it
    bool known = false;
};
struct Decision {
    bool applyAutoHide = false; // set ABS_AUTOHIDE on the taskbar
    bool forceVisible = false;  // ensure taskbar windows are shown (SW_SHOW)
    bool changedFromOriginal = false;
};
// Dock enabled alone never hides the taskbar. Only the user's explicit
// auto-hide preference does, and only via native auto-hide.
Decision Decide(const Preferences& prefs, const OriginalState& original);
// One-key rescue: taskbar visible, auto-hide off, regardless of preferences.
Decision Rescue();
// What to apply on exit / crash recovery: the user's original state,
// but only if DeskBrain actually changed it.
std::optional<Decision> RestoreOnExit(const OriginalState& original, bool weChanged);
// Parse a persisted hide-mode string. "fully-hidden" (and anything unknown)
// is rejected so legacy/imported settings can never resurrect full hiding.
std::optional<HideMode> ParseHideMode(const std::string& value);
std::string ToString(HideMode mode);
// Crash-recovery record persisted before DeskBrain changes the taskbar, so a
// later launch can restore the user's original state after a crash.
struct RecoveryRecord {
    bool originalAutoHide = false;
    bool weChanged = false;
};
std::string SerializeRecovery(const RecoveryRecord& record);
std::optional<RecoveryRecord> ParseRecovery(const std::string& json);
} // namespace deskbrain::taskbar
