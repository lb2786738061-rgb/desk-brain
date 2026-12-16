#include "deskbrain/launchpad.h"
#include <algorithm>
#include <cctype>
namespace deskbrain::launchpad {
namespace {
std::string Lower(std::string s) {
    for (auto& c : s) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return s;
}
bool Subsequence(const std::string& needle, const std::string& hay) {
    std::size_t i = 0;
    for (char c : hay) if (i < needle.size() && c == needle[i]) ++i;
    return i == needle.size();
}
int Score(const AppEntry& app, const std::string& q) {
    const std::string name = Lower(app.name);
    const std::string initials = Lower(app.pinyinInitials.empty() ? InitialsFor(app.name)
                                                                  : app.pinyinInitials);
    if (name.rfind(q, 0) == 0) return 100;
    for (std::size_t i = 1; i < name.size(); ++i)
        if ((name[i - 1] == ' ' || name[i - 1] == '-') && name.compare(i, q.size(), q) == 0) return 80;
    if (!initials.empty() && initials.rfind(q, 0) == 0) return 70;
    if (name.find(q) != std::string::npos) return 50;
    if (Subsequence(q, name) || Subsequence(q, initials)) return 20;
    return 0;
}
} // namespace
std::string InitialsFor(const std::string& name) {
    std::string out;
    bool wordStart = true;
    for (unsigned char c : name) {
        if (c < 128 && std::isalnum(c)) {
            if (wordStart) out += static_cast<char>(std::tolower(c));
            wordStart = false;
        } else if (c == ' ' || c == '-' || c == '_') wordStart = true;
    }
    return out;
}
std::vector<AppEntry> Search(const std::vector<AppEntry>& apps, const std::string& query,
                             std::size_t limit) {
    const std::string q = Lower(query);
    std::vector<std::pair<int, AppEntry>> scored;
    for (const auto& app : apps) {
        const int s = q.empty() ? 1 : Score(app, q);
        if (s > 0) scored.push_back({s, app});
    }
    std::stable_sort(scored.begin(), scored.end(), [](const auto& a, const auto& b) {
        if (a.first != b.first) return a.first > b.first;
        if (a.second.lastUsedUnix != b.second.lastUsedUnix)
            return a.second.lastUsedUnix > b.second.lastUsedUnix;
        if (a.second.launchCount != b.second.launchCount)
            return a.second.launchCount > b.second.launchCount;
        return a.second.name < b.second.name;
    });
    std::vector<AppEntry> out;
    for (auto& [s, app] : scored) {
        if (out.size() >= limit) break;
        out.push_back(std::move(app));
    }
    return out;
}
std::vector<AppEntry> Recent(const std::vector<AppEntry>& apps, std::size_t limit) {
    std::vector<AppEntry> out = apps;
    std::stable_sort(out.begin(), out.end(), [](const AppEntry& a, const AppEntry& b) {
        if (a.lastUsedUnix != b.lastUsedUnix) return a.lastUsedUnix > b.lastUsedUnix;
        return a.launchCount > b.launchCount;
    });
    if (out.size() > limit) out.resize(limit);
    return out;
}
} // namespace deskbrain::launchpad
