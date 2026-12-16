#include "deskbrain/taskbar_policy.h"
#include "test_framework.h"
using namespace deskbrain::taskbar;
int main() {
    // Default: taskbar stays visible, no auto-hide.
    auto d = Decide(Preferences{}, OriginalState{false, true});
    CHECK(!d.applyAutoHide && d.forceVisible && !d.changedFromOriginal);
    // Dock enabled must NOT force taskbar auto-hide (original project's bug).
    d = Decide(Preferences{false, true}, OriginalState{false, true});
    CHECK(!d.applyAutoHide);
    d = Decide(Preferences{false, false}, OriginalState{false, true});
    CHECK(!d.applyAutoHide);
    // Explicit user opt-in: native auto-hide only.
    d = Decide(Preferences{true, true}, OriginalState{false, true});
    CHECK(d.applyAutoHide && !d.forceVisible && d.changedFromOriginal);
    // User already had auto-hide: not our change, nothing to restore.
    d = Decide(Preferences{true, true}, OriginalState{true, true});
    CHECK(d.applyAutoHide && !d.changedFromOriginal);
    // Rescue always wins.
    d = Rescue();
    CHECK(!d.applyAutoHide && d.forceVisible);
    // Fully-hidden can never be parsed back in.
    CHECK(!ParseHideMode("fully-hidden").has_value());
    CHECK(!ParseHideMode("hidden").has_value());
    CHECK(ParseHideMode("native-auto-hide") == HideMode::NativeAutoHide);
    CHECK(ParseHideMode("never") == HideMode::Never);
    CHECK(ToString(HideMode::NativeAutoHide) == "native-auto-hide");
    // Exit restore only when we changed something.
    CHECK(!RestoreOnExit(OriginalState{false, true}, false).has_value());
    auto restore = RestoreOnExit(OriginalState{false, true}, true);
    CHECK(restore && !restore->applyAutoHide && restore->forceVisible);
    restore = RestoreOnExit(OriginalState{true, true}, true);
    CHECK(restore && restore->applyAutoHide);
    CHECK(!RestoreOnExit(OriginalState{false, false}, true).has_value());
    // Recovery record round-trip + garbage rejection.
    const auto json = SerializeRecovery(RecoveryRecord{true, true});
    const auto parsed = ParseRecovery(json);
    CHECK(parsed && parsed->originalAutoHide && parsed->weChanged);
    CHECK(!ParseRecovery("{}").has_value());
    CHECK(!ParseRecovery("not json").has_value());
    return dbtest::Report("taskbar_policy");
}
