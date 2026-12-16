#pragma once
#include <cstdint>
#include <map>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::backup {
// Backup + local-folder sync (batch 8). Offline-first by design: a
// .dbbackup is a zip file the user owns, and "sync" means pointing
// DeskBrain at a folder the user already syncs (OneDrive / 坚果云 /
// a NAS share). There is no DeskBrain account and no server; see
// docs/BACKUP_SYNC.md. Everything here is pure logic -- the Windows
// host owns zip bytes, SHA-256 and the filesystem, and asks this
// module what may be exported, imported, kept or synced.
// Privacy boundary, enforced in ValidateManifest: a backup never
// contains passwords, tokens or credentials; entries whose path looks
// like a secret are refused on export and on import.
inline constexpr int kBackupFormatVersion = 1;

enum class ItemKind { Settings, Layouts, PackList, PluginList, Profiles };
std::string ToString(ItemKind kind); // "settings" | "layouts" | ...
std::optional<ItemKind> ParseItemKind(const std::string& value);
// Archive-relative root each kind lives under ("settings.json",
// "layouts/", "manifests/packs.json", ...). Entries outside the roots
// of the kinds the manifest declares are refused.
std::string ItemRoot(ItemKind kind);
bool IsSecretLikePath(const std::string& path);

struct BackupEntry {
    std::string path;    // archive-relative, forward slashes
    std::string sha256;  // lowercase hex, 64 chars
    std::int64_t bytes = 0;
    bool isSymlink = false;
};
struct BackupManifest {
    int formatVersion = kBackupFormatVersion;
    std::string appVersion;   // DeskBrain version that wrote it, semver
    std::int64_t createdAt = 0; // unix seconds, host-supplied
    std::string deviceName;
    bool restorePoint = false; // auto-backup restore point vs manual export
    std::vector<ItemKind> items;
    std::vector<BackupEntry> entries;
    std::string note;
};
struct Limits {
    std::size_t maxFiles = 5000;
    std::int64_t maxFileBytes = 64LL * 1024 * 1024;
    std::int64_t maxTotalBytes = 512LL * 1024 * 1024;
};
// Human-readable problems; empty means the backup may be imported.
// Reuses pack_manager path safety (no ../, absolute, drive, backslash,
// symlink) and adds: format version must not be newer than supported,
// app version must not be newer than the host (a newer DeskBrain may
// write settings this build cannot read), entries must live under the
// declared item roots, and secret-like paths are always refused.
std::vector<std::string> ValidateManifest(const BackupManifest& manifest,
                                          const std::string& hostAppVersion,
                                          const Limits& limits = Limits{});
std::string SerializeManifest(const BackupManifest& manifest);
std::optional<BackupManifest> ParseManifest(const std::string& json);

// Export planning: the host lists candidate files with hashes; core
// decides the deterministic entry set (sorted, de-duplicated) and
// reports anything that must not go into a backup.
struct Selection {
    bool settings = true;
    bool layouts = true;
    bool packList = true;
    bool pluginList = true;
    bool profiles = true;
};
struct SourceFile {
    ItemKind kind = ItemKind::Settings;
    std::string path; // archive-relative target path
    std::string sha256;
    std::int64_t bytes = 0;
    bool isSymlink = false;
};
struct ExportPlan {
    BackupManifest manifest;
    std::vector<std::string> problems; // non-empty: do not write the file
};
ExportPlan PlanExport(const Selection& selection,
                      const std::vector<SourceFile>& candidates,
                      const std::string& appVersion, std::int64_t createdAt,
                      const std::string& deviceName, bool restorePoint);

// Hash verification, same contract as pack_manager: missing, extra or
// mismatching files are problems.
std::vector<std::string> VerifyHashes(
    const BackupManifest& manifest,
    const std::map<std::string, std::string>& actualSha256ByPath);

// Import planning. Existing files are given as path -> sha256.
enum class ConflictPolicy { Overwrite, Merge, Skip };
enum class ImportAction {
    Write,          // new file, or overwrite per policy
    Merge,          // mergeable JSON (settings/profiles): host merges keys
    KeepExisting,   // policy Skip, or identical content already present
    WriteConflictCopy // merge policy but not mergeable: keep both
};
struct ImportStep {
    std::string path;
    ImportAction action = ImportAction::Write;
    std::string targetPath; // == path, except conflict copies
    std::string reason;
};
std::vector<ImportStep> PlanImport(
    const BackupManifest& manifest,
    const std::map<std::string, std::string>& existingSha256ByPath,
    ConflictPolicy policy);

// Deterministic backup file name from a unix timestamp (UTC):
// "deskbrain-backup-20261216-210900.dbbackup", restore points get
// "deskbrain-restore-...". Pure civil-date conversion, no timezone.
std::string BackupFileName(std::int64_t createdAtUnix, bool restorePoint);

// Auto-backup retention: keep the newest `keep` restore points, plan
// deletion of the rest. Manual exports are never auto-deleted, and the
// newest restore point is always kept even when keep < 1.
struct BackupFile {
    std::string path;
    std::int64_t createdAt = 0;
    std::int64_t bytes = 0;
    bool restorePoint = false;
};
std::vector<BackupFile> PlanRetention(std::vector<BackupFile> files, int keep);

// Local-folder sync, three-way: local and remote folder states plus
// the hashes both sides agreed on at the last sync. Changed on one
// side only -> propagate; changed on both with different content ->
// conflict, keep both (remote copy renamed, never overwritten);
// deleted on one side and untouched on the other -> propagate the
// delete; deleted vs modified -> keep the modified file.
struct SyncFileState {
    std::string sha256;
    std::int64_t modifiedAt = 0;
    std::int64_t bytes = 0;
};
enum class SyncAction {
    InSync, Upload, Download, ConflictKeepBoth,
    DeleteRemote, DeleteLocal, KeepModified
};
struct SyncStep {
    std::string path;
    SyncAction action = SyncAction::InSync;
    std::string conflictCopyPath; // ConflictKeepBoth only
    std::string reason;
};
std::vector<SyncStep> PlanSync(
    const std::map<std::string, SyncFileState>& local,
    const std::map<std::string, SyncFileState>& remote,
    const std::map<std::string, std::string>& lastSyncedSha256,
    const std::string& deviceName);
} // namespace deskbrain::backup
