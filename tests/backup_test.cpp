#include "deskbrain/backup.h"
#include "test_framework.h"
#include <string>
using namespace deskbrain::backup;
namespace {
std::string Hash(char c) { return std::string(64, c); }
BackupManifest Sample() {
    BackupManifest m;
    m.appVersion = "0.8.0";
    m.createdAt = 1797410940; // 2026-12-16 21:09:00 UTC-ish fixture
    m.deviceName = "brain-pc";
    m.items = {ItemKind::Settings, ItemKind::Layouts, ItemKind::Profiles};
    m.entries = {
        {"settings.json", Hash('a'), 1200, false},
        {"layouts/widgets.json", Hash('b'), 800, false},
        {"profiles.json", Hash('c'), 2400, false},
    };
    return m;
}
} // namespace
int main() {
    const auto manifest = Sample();
    CHECK(ValidateManifest(manifest, "0.8.0").empty());
    // Newer app version / format version are refused, older is fine.
    CHECK(!ValidateManifest(manifest, "0.7.0").empty());
    auto future = manifest;
    future.formatVersion = 99;
    CHECK(!ValidateManifest(future, "0.8.0").empty());
    // Path safety reuses pack rules; secrets never enter a backup.
    auto evil = manifest;
    evil.entries.push_back({"layouts/../evil.json", Hash('d'), 10, false});
    CHECK(!ValidateManifest(evil, "0.8.0").empty());
    auto secret = manifest;
    secret.entries.push_back({"layouts/token.json", Hash('d'), 10, false});
    CHECK(!ValidateManifest(secret, "0.8.0").empty());
    CHECK(IsSecretLikePath("a/passwords.txt") && IsSecretLikePath("x.pem"));
    CHECK(!IsSecretLikePath("settings.json"));
    auto symlink = manifest;
    symlink.entries[0].isSymlink = true;
    CHECK(!ValidateManifest(symlink, "0.8.0").empty());
    auto outside = manifest; // entry outside declared item roots
    outside.entries.push_back({"manifests/packs.json", Hash('d'), 10, false});
    CHECK(!ValidateManifest(outside, "0.8.0").empty());
    auto badHash = manifest;
    badHash.entries[0].sha256 = "xyz";
    CHECK(!ValidateManifest(badHash, "0.8.0").empty());

    // Manifest JSON round trip.
    const auto parsed = ParseManifest(SerializeManifest(manifest));
    CHECK(parsed && parsed->entries.size() == 3 && parsed->items.size() == 3);
    CHECK(parsed && parsed->deviceName == "brain-pc" && !parsed->restorePoint);
    CHECK(parsed && parsed->entries[1].path == "layouts/widgets.json");
    CHECK(!ParseManifest("{}"));

    // Export planning: selection, dedupe, secret exclusion, sorting.
    Selection selection;
    selection.packList = false;
    const std::vector<SourceFile> candidates = {
        {ItemKind::Settings, "settings.json", Hash('a'), 1200, false},
        {ItemKind::Settings, "settings.json", Hash('a'), 1200, false},
        {ItemKind::Layouts, "layouts/fences.json", Hash('b'), 500, false},
        {ItemKind::PackList, "manifests/packs.json", Hash('c'), 300, false},
        {ItemKind::PluginList, "manifests/plugins.json", Hash('d'), 300, false},
        {ItemKind::Profiles, "profiles.json", Hash('e'), 900, false},
        {ItemKind::Layouts, "layouts/secret-token.json", Hash('f'), 10, false},
    };
    const auto plan = PlanExport(selection, candidates, "0.8.0", 1797410940,
                                 "brain-pc", true);
    CHECK(plan.manifest.entries.size() == 4); // pack-list unselected, dupe+secret out
    CHECK(plan.manifest.restorePoint);
    CHECK(plan.manifest.entries.front().path == "layouts/fences.json");
    CHECK(plan.problems.size() == 1); // the secret file, reported not included

    // Hash verification.
    CHECK(VerifyHashes(manifest, {{"settings.json", Hash('a')},
                                  {"layouts/widgets.json", Hash('b')},
                                  {"profiles.json", Hash('c')}}).empty());
    CHECK(!VerifyHashes(manifest, {{"settings.json", Hash('a')}}).empty());
    CHECK(!VerifyHashes(manifest, {{"settings.json", Hash('z')},
                                   {"layouts/widgets.json", Hash('b')},
                                   {"profiles.json", Hash('c')},
                                   {"extra.json", Hash('d')}}).empty());

    // Import policies.
    const std::map<std::string, std::string> existing = {
        {"settings.json", Hash('z')},        // differs
        {"layouts/widgets.json", Hash('b')}, // identical
        // profiles.json missing
    };
    const auto overwrite = PlanImport(manifest, existing, ConflictPolicy::Overwrite);
    CHECK(overwrite[0].action == ImportAction::Write);
    CHECK(overwrite[1].action == ImportAction::KeepExisting);
    CHECK(overwrite[2].action == ImportAction::Write);
    const auto skip = PlanImport(manifest, existing, ConflictPolicy::Skip);
    CHECK(skip[0].action == ImportAction::KeepExisting);
    const auto merge = PlanImport(manifest, existing, ConflictPolicy::Merge);
    CHECK(merge[0].action == ImportAction::Merge); // settings.json mergeable
    BackupManifest layoutOnly = manifest;
    layoutOnly.entries = {{"layouts/widgets.json", Hash('q'), 10, false}};
    const auto mergeLayout = PlanImport(
        layoutOnly, {{"layouts/widgets.json", Hash('b')}}, ConflictPolicy::Merge);
    CHECK(mergeLayout[0].action == ImportAction::WriteConflictCopy);
    CHECK(mergeLayout[0].targetPath != mergeLayout[0].path);

    // Deterministic file names (UTC civil conversion).
    CHECK(BackupFileName(0, false) == "deskbrain-backup-19700101-000000.dbbackup");
    CHECK(BackupFileName(1797410940, true).rfind("deskbrain-restore-2026", 0) == 0);

    // Retention: newest N restore points kept, manual exports untouched.
    std::vector<BackupFile> files;
    for (int i = 0; i < 10; ++i)
        files.push_back({"restore-" + std::to_string(i), 1000 + i, 100, true});
    files.push_back({"manual-old", 10, 100, false});
    const auto prune = PlanRetention(files, 7);
    CHECK(prune.size() == 3);
    CHECK(prune.front().path == "restore-2"); // newest-first order kept
    CHECK(PlanRetention(files, 30).empty());
    CHECK(PlanRetention(files, 0).size() == 9); // newest always kept

    // Three-way sync planning.
    const std::map<std::string, SyncFileState> local = {
        {"same.json", {Hash('a'), 10, 5}},
        {"local-edit.json", {Hash('b'), 20, 5}},
        {"both-edit.json", {Hash('c'), 20, 5}},
        {"local-new.json", {Hash('d'), 20, 5}},
        {"remote-deleted.json", {Hash('e'), 10, 5}},
        {"delete-vs-edit.json", {Hash('f'), 30, 5}},
    };
    const std::map<std::string, SyncFileState> remote = {
        {"same.json", {Hash('a'), 10, 5}},
        {"local-edit.json", {Hash('a'), 10, 5}},
        {"both-edit.json", {Hash('z'), 25, 5}},
        {"remote-new.json", {Hash('g'), 20, 5}},
        {"local-deleted.json", {Hash('h'), 10, 5}},
        // delete-vs-edit.json deleted remotely, edited locally
    };
    const std::map<std::string, std::string> base = {
        {"same.json", Hash('a')}, {"local-edit.json", Hash('a')},
        {"both-edit.json", Hash('a')}, {"remote-deleted.json", Hash('e')},
        {"local-deleted.json", Hash('h')}, {"delete-vs-edit.json", Hash('a')},
    };
    const auto steps = PlanSync(local, remote, base, "brain-pc");
    const auto actionOf = [&](const std::string& path) {
        for (const auto& step : steps)
            if (step.path == path) return step.action;
        return SyncAction::InSync;
    };
    CHECK(actionOf("same.json") == SyncAction::InSync);
    CHECK(actionOf("local-edit.json") == SyncAction::Upload);
    CHECK(actionOf("both-edit.json") == SyncAction::ConflictKeepBoth);
    CHECK(actionOf("local-new.json") == SyncAction::Upload);
    CHECK(actionOf("remote-new.json") == SyncAction::Download);
    CHECK(actionOf("remote-deleted.json") == SyncAction::DeleteLocal);
    CHECK(actionOf("local-deleted.json") == SyncAction::DeleteRemote);
    CHECK(actionOf("delete-vs-edit.json") == SyncAction::KeepModified);
    for (const auto& step : steps)
        if (step.action == SyncAction::ConflictKeepBoth)
            CHECK(step.conflictCopyPath.find("brain-pc") != std::string::npos);
    return dbtest::Report("backup");
}
