#include "deskbrain/dock_model.h"
#include "test_framework.h"
using namespace deskbrain::dock;
int main() {
    Preferences prefs;
    prefs.pinned = {"C:\\Apps\\Code.lnk", "C:\\Apps\\Browser.exe"};
    std::vector<std::string> targets = {"C:\\Apps\\Code.exe", "C:\\Apps\\Browser.exe"};
    std::vector<RunningApp> running = {
        {"c:/apps/code.exe", "Code", false, 11, {11}},               // pinned, running dot
        {"C:\\Windows\\SystemApps\\Calc.exe", "Calculator", false, 22, {22}}, // UWP resolved
        {"C:\\Windows\\SystemApps\\Calc.exe", "Calculator", false, 23, {23}}, // duplicate
        {"\\\\nas\\share\\Tool.exe", "Tool", false, 33, {33}},        // UNC program
    };
    auto items = BuildItems(prefs, targets, running);
    int runningCount = 0;
    bool codeDot = false, calcShown = false, uncShown = false;
    for (const auto& item : items) {
        if (item.kind == Kind::Running) ++runningCount;
        if (item.name == "Code") codeDot = item.running;
        if (item.name == "Calculator") calcShown = true;
        if (item.name == "Tool") uncShown = true;
    }
    CHECK(codeDot);
    CHECK(calcShown);          // opened UWP app is findable in running area
    CHECK(uncShown);           // opened UNC program is findable
    CHECK(runningCount == 2);  // deduped, pinned not repeated
    CHECK(items.front().kind == Kind::Launchpad);
    CHECK(items.back().kind == Kind::Trash);

    // Preview mode: thumbnails stand for running apps, empty titles kept.
    prefs.runningAsWindows = true;
    auto preview = BuildItems(prefs, targets, running);
    AppendWindows(preview, {{"C:\\Apps\\Code.exe", "", 11, true},
                            {"C:\\Apps\\Browser.exe", "Docs", 44, false}});
    int windows = 0;
    bool emptyTitleKept = false, minimizedKept = false;
    for (const auto& item : preview) {
        if (item.kind != Kind::Window) continue;
        ++windows;
        if (item.name == "Code") emptyTitleKept = true;
        if (item.minimized) minimizedKept = true;
    }
    CHECK(windows == 2);
    CHECK(emptyTitleKept);
    CHECK(minimizedKept);
    CHECK(DefaultPathKey("C:/Apps/Code.EXE") == DefaultPathKey("c:\\apps\\code.exe"));
    CHECK(EntryName("\\\\nas\\share\\Tool.exe") == "Tool");
    return dbtest::Report("dock_model");
}
