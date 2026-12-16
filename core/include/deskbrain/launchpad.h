#pragma once
#include <cstdint>
#include <string>
#include <vector>
namespace deskbrain::launchpad {
struct AppEntry {
    std::string name;
    std::string path;
    std::string pinyinInitials; // e.g. "wx" for 微信; filled by platform indexer
    std::int64_t lastUsedUnix = 0;
    int launchCount = 0;
};
// Placeholder interface: platform layer provides pinyin initials for CJK names.
// The default implementation returns ASCII initials only.
std::string InitialsFor(const std::string& name);
// Ranked search: exact prefix > word prefix > initials prefix > substring >
// subsequence. Ties break by recency, then launch count, then name.
std::vector<AppEntry> Search(const std::vector<AppEntry>& apps, const std::string& query,
                             std::size_t limit = 60);
// Most recently used first (for the launchpad "recent" row).
std::vector<AppEntry> Recent(const std::vector<AppEntry>& apps, std::size_t limit = 12);
} // namespace deskbrain::launchpad
