#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shellapi.h>
#include <shlobj.h>
#include <fstream>
#include <sstream>
namespace deskbrain::platform::windows {
namespace {
bool ReadAutoHide(bool& value) {
    APPBARDATA data{}; data.cbSize = sizeof(data);
    const auto state = SHAppBarMessage(ABM_GETSTATE, &data);
    value = (state & ABS_AUTOHIDE) != 0;
    return true;
}
bool WriteAutoHide(bool value) {
    APPBARDATA data{}; data.cbSize = sizeof(data);
    const auto current = SHAppBarMessage(ABM_GETSTATE, &data);
    // Preserve ABS_ALWAYSONTOP; only the auto-hide bit is ours to touch.
    data.lParam = value ? (current | ABS_AUTOHIDE)
                        : (current & ~static_cast<UINT_PTR>(ABS_AUTOHIDE));
    SHAppBarMessage(ABM_SETSTATE, &data);
    bool now = false; ReadAutoHide(now);
    return now == value;
}
// Showing is always allowed; hiding the taskbar window is forbidden here.
void EnsureTaskbarsVisible() {
    for (const wchar_t* cls : {L"Shell_TrayWnd", L"Shell_SecondaryTrayWnd"}) {
        HWND tray = nullptr;
        while ((tray = FindWindowExW(nullptr, tray, cls, nullptr)) != nullptr)
            ShowWindow(tray, SW_SHOW);
    }
}
std::wstring RecoveryPath() { return AppDataDir() + L"\\taskbar-recovery.json"; }
bool WriteRecovery(const taskbar::RecoveryRecord& record) {
    std::ofstream out(RecoveryPath(), std::ios::binary | std::ios::trunc);
    if (!out) return false;
    out << taskbar::SerializeRecovery(record);
    return static_cast<bool>(out);
}
bool ReadRecovery(taskbar::RecoveryRecord& record) {
    std::ifstream in(RecoveryPath(), std::ios::binary);
    if (!in) return false;
    std::ostringstream buffer; buffer << in.rdbuf();
    const auto parsed = taskbar::ParseRecovery(buffer.str());
    if (!parsed) return false;
    record = *parsed;
    return true;
}
void DeleteRecovery() { DeleteFileW(RecoveryPath().c_str()); }
// Crash recovery: a leftover record means the previous run died after
// changing the taskbar. Put the user's original state back first.
void RecoverFromCrash() {
    taskbar::RecoveryRecord record;
    if (!ReadRecovery(record)) return;
    if (record.weChanged) {
        WriteAutoHide(record.originalAutoHide);
        if (!record.originalAutoHide) EnsureTaskbarsVisible();
    }
    DeleteRecovery();
}
bool ApplyDecision(const taskbar::Decision& decision) {
    bool ok = WriteAutoHide(decision.applyAutoHide);
    if (decision.forceVisible) EnsureTaskbarsVisible();
    return ok;
}
} // namespace

bool TaskbarGuard::Apply(const ShellOptions& options) {
    if (!applied_) {
        RecoverFromCrash();
        bool current = false;
        if (!ReadAutoHide(current)) return false;
        original_ = taskbar::OriginalState{current, true};
    }
    const auto decision = taskbar::Decide(
        taskbar::Preferences{options.taskbarAutoHide, true}, original_);
    weChanged_ = decision.changedFromOriginal;
    if (weChanged_)
        WriteRecovery(taskbar::RecoveryRecord{original_.autoHide, true});
    applied_ = ApplyDecision(decision);
    if (!weChanged_) DeleteRecovery();
    return applied_;
}
bool TaskbarGuard::Rescue() {
    // 找回任务栏: visible now, auto-hide off, whatever the settings say.
    const bool ok = ApplyDecision(taskbar::Rescue());
    if (ok) { weChanged_ = original_.known && original_.autoHide; }
    return ok;
}
void TaskbarGuard::Restore() {
    if (!applied_) return;
    if (const auto decision = taskbar::RestoreOnExit(original_, weChanged_))
        ApplyDecision(*decision);
    DeleteRecovery();
    applied_ = false;
    weChanged_ = false;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
bool TaskbarGuard::Apply(const ShellOptions&) { return false; }
bool TaskbarGuard::Rescue() { return false; }
void TaskbarGuard::Restore() {}
} // namespace deskbrain::platform::windows
#endif
