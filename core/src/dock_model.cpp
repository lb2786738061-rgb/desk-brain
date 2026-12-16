#include "deskbrain/dock_model.h"
#include <algorithm>
#include <cctype>
#include <set>
namespace deskbrain::dock {
std::string DefaultPathKey(const std::string& path) {
    std::string out;
    out.reserve(path.size());
    for (char c : path) {
        if (c == '/') c = '\\';
        out += static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    }
    while (out.size() > 3 && out.back() == '\\') out.pop_back();
    return out;
}
std::string EntryName(const std::string& path) {
    auto pos = path.find_last_of("\\/");
    std::string name = pos == std::string::npos ? path : path.substr(pos + 1);
    if (name.size() > 4) {
        std::string ext = name.substr(name.size() - 4);
        for (auto& c : ext) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
        if (ext == ".exe" || ext == ".lnk") name.resize(name.size() - 4);
    }
    return name.empty() ? path : name;
}
std::vector<Item> BuildItems(const Preferences& prefs,
                             const std::vector<std::string>& pinnedTargets,
                             const std::vector<RunningApp>& running,
                             const PathKey& key) {
    std::vector<Item> items;
    if (prefs.showLaunchpad) items.push_back({Kind::Launchpad, {}, "Launchpad", false, 0, false});
    std::set<std::string> runningKeys;
    for (const auto& app : running) runningKeys.insert(key(app.executable));
    std::set<std::string> pinnedKeys;
    for (std::size_t i = 0; i < prefs.pinned.size(); ++i) {
        const std::string target = i < pinnedTargets.size() && !pinnedTargets[i].empty()
                                       ? pinnedTargets[i] : prefs.pinned[i];
        pinnedKeys.insert(key(target));
        items.push_back({Kind::Pinned, prefs.pinned[i], EntryName(prefs.pinned[i]),
                         runningKeys.count(key(target)) > 0, 0, false});
    }
    if (prefs.showRunning) {
        std::vector<Item> extra;
        std::set<std::string> seen;
        for (const auto& app : running) {
            const std::string k = key(app.executable);
            if (!seen.insert(k).second) continue;      // dedupe by executable
            if (pinnedKeys.count(k)) continue;          // already represented
            if (app.asWindows || prefs.runningAsWindows) continue; // thumbnails stand for it
            extra.push_back({Kind::Running, app.executable,
                             app.name.empty() ? EntryName(app.executable) : app.name,
                             true, app.frontWindow, false});
        }
        if (!extra.empty()) {
            if (!items.empty()) items.push_back({Kind::Separator, {}, {}, false, 0, false});
            items.insert(items.end(), extra.begin(), extra.end());
        }
    }
    if (prefs.showTrash) {
        if (!items.empty() && items.back().kind != Kind::Separator)
            items.push_back({Kind::Separator, {}, {}, false, 0, false});
        items.push_back({Kind::Trash, {}, "Trash", false, 0, false});
    }
    return items;
}
void AppendWindows(std::vector<Item>& items, const std::vector<ProgramWindow>& windows) {
    if (windows.empty()) return;
    if (!items.empty() && items.back().kind != Kind::Separator)
        items.push_back({Kind::Separator, {}, {}, false, 0, false});
    for (const auto& w : windows)
        items.push_back({Kind::Window, w.executable,
                         w.title.empty() ? EntryName(w.executable) : w.title,
                         true, w.handle, w.minimized});
}
} // namespace deskbrain::dock
