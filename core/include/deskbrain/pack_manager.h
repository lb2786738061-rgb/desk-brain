#pragma once
#include "deskbrain/plugin_registry.h"
#include <cstdint>
#include <map>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::packs {
// .dbpack resource packs + the offline local store (batch 6).
// A .dbpack is a zip container with a pack.json manifest at the root; see
// docs/PACK_FORMAT.md. Everything here is pure logic: the Windows importer
// owns the zip bytes, SHA-256 computation and the filesystem, and asks this
// module whether a pack may be installed and what to do with it.
// Offline-first: the "store" is a local catalog file, never a server.
enum class PackType {
    Theme, Wallpaper, Icons, WidgetSkin, Cursor, Sound, Dynamic, Bundle
};
std::optional<PackType> ParsePackType(const std::string& value);
std::string ToString(PackType type);   // "theme" | "wallpaper" | ...
std::string PackTypeLabel(PackType type); // 主题 | 壁纸 | ...

struct ContentEntry {
    std::string path;    // package-relative, forward slashes
    std::string sha256;  // lowercase hex, 64 chars
    std::int64_t bytes = 0;
    bool isSymlink = false; // zip entry marked as a Unix symlink
};
struct PackManifest {
    std::string id;      // reverse-domain, same rule as plugin ids
    std::string name;
    std::string version; // semver "1.0.0"
    std::string author;
    PackType type = PackType::Theme;
    std::string minDeskBrain = "0.6.0";
    std::string description;
    std::string preview; // optional content path of the preview image
    // Only bundle packs (which may embed widget plugins) may declare
    // permissions; they reuse the plugin permission model verbatim and are
    // shown to the user before install. Default: zero permissions.
    std::vector<plugins::Permission> permissions;
    std::vector<ContentEntry> contents;
    // Optional detached signature placeholder (docs/PACK_FORMAT.md):
    // content hashes are always verified; a signature, when present, is
    // carried through but not yet cryptographically checked.
    std::string signature;
};

struct Limits {
    std::size_t maxFiles = 2000;
    std::int64_t maxFileBytes = 64LL * 1024 * 1024;
    std::int64_t maxTotalBytes = 256LL * 1024 * 1024;
};

// A content path is safe only as a plain relative path: no absolute paths,
// no drive letters, no backslashes, no "." / ".." components, no empty
// components, no NUL. Anything else is rejected before extraction, so a
// pack can never write outside its install directory (zip-slip).
bool IsSafeContentPath(const std::string& path);
bool IsSha256Hex(const std::string& value);

// Human-readable problems; empty means the manifest may be installed.
std::vector<std::string> ValidateManifest(const PackManifest& manifest,
                                          const plugins::Version& hostVersion,
                                          const Limits& limits = Limits{});

// Deterministic identity of the content set (sorted "path:sha256" lines,
// FNV-1a hex). Two packs with the same id+version but different digests are
// a conflict, not a silent overwrite.
std::string ContentDigest(const PackManifest& manifest);

// Hash verification: the host computes SHA-256 for every extracted file and
// hands the map back; missing, extra or mismatching files are problems.
struct HashCheck {
    std::string path;
    std::string expectedSha256;
    std::int64_t bytes = 0;
};
std::vector<HashCheck> BuildHashPlan(const PackManifest& manifest);
std::vector<std::string> VerifyHashes(
    const PackManifest& manifest,
    const std::map<std::string, std::string>& actualSha256ByPath);

struct InstalledPack {
    std::string id;
    std::string name;
    std::string version;
    PackType type = PackType::Theme;
    std::int64_t installedAt = 0; // unix seconds, host-supplied
    std::int64_t totalBytes = 0;
    std::string contentDigest;
};
enum class InstallAction {
    FreshInstall,
    Upgrade,
    ReinstallSameVersion,   // same id+version+digest: idempotent
    ConflictSameVersion,    // same id+version, different digest: refuse
    Downgrade,              // only when explicitly allowed
    BlockedDowngrade
};
struct InstallDecision {
    InstallAction action = InstallAction::FreshInstall;
    std::string reason;
    bool MayProceed() const {
        return action != InstallAction::ConflictSameVersion &&
               action != InstallAction::BlockedDowngrade;
    }
};
InstallDecision DecideInstall(const PackManifest& manifest,
                              const std::optional<InstalledPack>& installed,
                              bool allowDowngrade = false);
InstalledPack ToInstalled(const PackManifest& manifest, std::int64_t nowUnix);

// Installed-pack registry, persisted by the host as JSON
// (%APPDATA%/DeskBrain/packs/registry.json on Windows).
class InstalledRegistry {
public:
    void Add(const InstalledPack& pack); // replaces same id
    bool Remove(const std::string& packId);
    const InstalledPack* Find(const std::string& packId) const;
    std::vector<InstalledPack> List() const; // sorted by id
    std::size_t Size() const { return packs_.size(); }
    std::string Serialize() const;
    static std::optional<InstalledRegistry> Parse(const std::string& json);
private:
    std::map<std::string, InstalledPack> packs_;
};

// Local store catalog entry (store/catalog.json). Rating/downloads in the
// shipped catalog are clearly-labelled sample data, not live numbers.
struct StoreEntry {
    std::string id;
    std::string name;
    std::string author;
    PackType type = PackType::Theme;
    std::string version;
    std::string description;
    std::string category;
    std::vector<std::string> tags;
    double rating = 0.0;        // 0..5, sample data in shipped catalog
    std::int64_t downloads = 0; // sample data in shipped catalog
    std::int64_t sizeBytes = 0;
    bool featured = false;
    std::string packPath; // local .dbpack source dir / file, offline only
};
enum class StoreSort { Featured, Rating, Downloads, Name, Size };
// Case-insensitive substring search over name/author/description/tags,
// optional type + category filters. Empty query matches everything.
std::vector<StoreEntry> SearchStore(const std::vector<StoreEntry>& entries,
                                    const std::string& query,
                                    std::optional<PackType> type = std::nullopt,
                                    const std::string& category = "");
std::vector<StoreEntry> SortStore(std::vector<StoreEntry> entries,
                                  StoreSort sort);
} // namespace deskbrain::packs
