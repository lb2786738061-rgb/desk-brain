#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <bcrypt.h>
#include <commctrl.h>
#include <commdlg.h>
#include <shellapi.h>
#include <algorithm>
#include <cstdint>
#include <optional>
#include <cstdio>
#include <cstring>
#include <ctime>
#include <map>
#include <string>
#include <utility>
#include <vector>
// Settings center + backup/sync host (batch 8). All decisions (what a
// setting may be, what a backup may contain, how conflicts resolve)
// live in core settings/backup/profiles and are unit-tested; this file
// owns HWNDs, zip bytes, SHA-256 and the filesystem only.
// NOT yet verified on a real Windows desktop.
namespace deskbrain::platform::windows {
namespace {
constexpr const char* kAppVersion = "0.8.0";
std::wstring Widen(const std::string& utf8) {
    const int size = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1,
                                         nullptr, 0);
    if (size <= 0) return {};
    std::wstring wide(static_cast<size_t>(size), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, wide.data(), size);
    wide.pop_back();
    return wide;
}
std::string Narrow(const std::wstring& wide) {
    const int size = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1,
                                         nullptr, 0, nullptr, nullptr);
    if (size <= 0) return {};
    std::string utf8(static_cast<size_t>(size), '\0');
    WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, utf8.data(), size,
                        nullptr, nullptr);
    utf8.pop_back();
    return utf8;
}
bool ReadBytes(const std::wstring& path, std::vector<unsigned char>& out) {
    HANDLE file = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ,
                              nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL,
                              nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    LARGE_INTEGER size{};
    bool ok = GetFileSizeEx(file, &size) && size.QuadPart >= 0 &&
              size.QuadPart <= 512LL * 1024 * 1024;
    if (ok) {
        out.resize(static_cast<size_t>(size.QuadPart));
        DWORD read = 0;
        ok = out.empty() ||
             (ReadFile(file, out.data(), static_cast<DWORD>(out.size()),
                       &read, nullptr) &&
              read == out.size());
    }
    CloseHandle(file);
    return ok;
}
bool WriteBytes(const std::wstring& path,
                const std::vector<unsigned char>& data) {
    HANDLE file = CreateFileW(path.c_str(), GENERIC_WRITE, 0, nullptr,
                              CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    DWORD written = 0;
    const bool ok = data.empty() ||
                    (WriteFile(file, data.data(),
                               static_cast<DWORD>(data.size()), &written,
                               nullptr) &&
                     written == data.size());
    CloseHandle(file);
    return ok;
}
bool WriteText(const std::wstring& path, const std::string& text) {
    return WriteBytes(path,
                      std::vector<unsigned char>(text.begin(), text.end()));
}
std::string ReadText(const std::wstring& path) {
    std::vector<unsigned char> bytes;
    if (!ReadBytes(path, bytes)) return {};
    return std::string(bytes.begin(), bytes.end());
}
void EnsureDir(const std::wstring& dir) {
    // Create each path component (absolute paths only).
    std::wstring current;
    for (size_t i = 0; i < dir.size(); ++i) {
        current += dir[i];
        if ((dir[i] == L'\\' || dir[i] == L'/') && current.size() > 3)
            CreateDirectoryW(current.c_str(), nullptr);
    }
    CreateDirectoryW(dir.c_str(), nullptr);
}
void EnsureParentDir(const std::wstring& filePath) {
    const auto slash = filePath.find_last_of(L"\\/");
    if (slash != std::wstring::npos) EnsureDir(filePath.substr(0, slash));
}
std::string Sha256Hex(const unsigned char* data, size_t size) {
    BCRYPT_ALG_HANDLE alg = nullptr;
    if (BCryptOpenAlgorithmProvider(&alg, BCRYPT_SHA256_ALGORITHM,
                                    nullptr, 0) < 0)
        return {};
    unsigned char digest[32]{};
    const auto status = BCryptHash(alg, nullptr, 0,
                                       const_cast<PUCHAR>(data),
                                       static_cast<ULONG>(size), digest,
                                       sizeof(digest));
    BCryptCloseAlgorithmProvider(alg, 0);
    if (status < 0) return {};
    char hex[65];
    for (int i = 0; i < 32; ++i)
        std::snprintf(hex + i * 2, 3, "%02x", digest[i]);
    return std::string(hex, 64);
}
std::string Sha256Hex(const std::vector<unsigned char>& data) {
    return Sha256Hex(data.data(), data.size());
}
std::uint32_t Crc32(const unsigned char* data, size_t size) {
    std::uint32_t crc = 0xFFFFFFFFu;
    for (size_t i = 0; i < size; ++i) {
        crc ^= data[i];
        for (int bit = 0; bit < 8; ++bit)
            crc = (crc >> 1) ^ (0xEDB88320u & (0u - (crc & 1u)));
    }
    return crc ^ 0xFFFFFFFFu;
}
std::int64_t NowUnix() { return static_cast<std::int64_t>(std::time(nullptr)); }
std::string DeviceName() {
    wchar_t name[MAX_COMPUTERNAME_LENGTH + 1]{};
    DWORD size = ARRAYSIZE(name);
    return GetComputerNameW(name, &size) ? Narrow(name) : "windows-pc";
}
// Stored-zip writer/reader (same container rules as .dbpack: stored
// entries only, anything else refused explicitly, never half-read).
void AppendU16(std::vector<unsigned char>& out, std::uint16_t v) {
    out.push_back(static_cast<unsigned char>(v & 0xFF));
    out.push_back(static_cast<unsigned char>((v >> 8) & 0xFF));
}
void AppendU32(std::vector<unsigned char>& out, std::uint32_t v) {
    for (int i = 0; i < 4; ++i)
        out.push_back(static_cast<unsigned char>((v >> (8 * i)) & 0xFF));
}
bool WriteStoredZip(
    const std::wstring& path,
    const std::vector<std::pair<std::string, std::vector<unsigned char>>>&
        entries) {
    std::vector<unsigned char> out;
    struct Central { std::string name; std::uint32_t crc, size, offset; };
    std::vector<Central> centrals;
    for (const auto& [name, data] : entries) {
        Central central{name, Crc32(data.data(), data.size()),
                        static_cast<std::uint32_t>(data.size()),
                        static_cast<std::uint32_t>(out.size())};
        AppendU32(out, 0x04034b50u);
        AppendU16(out, 20); AppendU16(out, 0x0800); // UTF-8 names
        AppendU16(out, 0);                          // stored
        AppendU16(out, 0); AppendU16(out, 0x21);    // time/date placeholder
        AppendU32(out, central.crc);
        AppendU32(out, central.size);
        AppendU32(out, central.size);
        AppendU16(out, static_cast<std::uint16_t>(name.size()));
        AppendU16(out, 0);
        out.insert(out.end(), name.begin(), name.end());
        out.insert(out.end(), data.begin(), data.end());
        centrals.push_back(central);
    }
    const auto centralAt = static_cast<std::uint32_t>(out.size());
    for (const auto& central : centrals) {
        AppendU32(out, 0x02014b50u);
        AppendU16(out, 20); AppendU16(out, 20); AppendU16(out, 0x0800);
        AppendU16(out, 0); AppendU16(out, 0); AppendU16(out, 0x21);
        AppendU32(out, central.crc);
        AppendU32(out, central.size);
        AppendU32(out, central.size);
        AppendU16(out, static_cast<std::uint16_t>(central.name.size()));
        AppendU16(out, 0); AppendU16(out, 0); AppendU16(out, 0);
        AppendU16(out, 0);
        AppendU32(out, 0); // external attributes (never a symlink)
        AppendU32(out, central.offset);
        out.insert(out.end(), central.name.begin(), central.name.end());
    }
    AppendU32(out, 0x06054b50u);
    AppendU16(out, 0); AppendU16(out, 0);
    AppendU16(out, static_cast<std::uint16_t>(centrals.size()));
    AppendU16(out, static_cast<std::uint16_t>(centrals.size()));
    AppendU32(out, static_cast<std::uint32_t>(out.size()) - centralAt);
    AppendU32(out, centralAt);
    AppendU16(out, 0);
    EnsureParentDir(path);
    return WriteBytes(path, out);
}
struct ZipEntryData {
    std::string name;
    std::vector<unsigned char> data;
    bool isSymlink = false;
};
std::uint16_t U16(const std::vector<unsigned char>& b, size_t at) {
    return static_cast<std::uint16_t>(b[at] | (b[at + 1] << 8));
}
std::uint32_t U32(const std::vector<unsigned char>& b, size_t at) {
    return static_cast<std::uint32_t>(b[at]) |
           (static_cast<std::uint32_t>(b[at + 1]) << 8) |
           (static_cast<std::uint32_t>(b[at + 2]) << 16) |
           (static_cast<std::uint32_t>(b[at + 3]) << 24);
}
bool ReadStoredZip(const std::wstring& path,
                   std::vector<ZipEntryData>& entries,
                   std::vector<std::string>& problems) {
    std::vector<unsigned char> b;
    if (!ReadBytes(path, b)) {
        problems.push_back("无法读取文件");
        return false;
    }
    size_t eocd = std::string::npos;
    if (b.size() >= 22)
        for (size_t i = b.size() - 22;; --i) {
            if (U32(b, i) == 0x06054b50u) { eocd = i; break; }
            if (i == 0 || b.size() - i > 65557) break;
        }
    if (eocd == std::string::npos) {
        problems.push_back("不是合法的 zip 容器");
        return false;
    }
    const std::uint16_t count = U16(b, eocd + 10);
    size_t at = U32(b, eocd + 16);
    for (std::uint16_t i = 0; i < count; ++i) {
        if (at + 46 > b.size() || U32(b, at) != 0x02014b50u) {
            problems.push_back("zip 中央目录损坏");
            return false;
        }
        const std::uint16_t method = U16(b, at + 10);
        const std::uint32_t rawSize = U32(b, at + 24);
        const std::uint16_t nameLen = U16(b, at + 28);
        const std::uint16_t extraLen = U16(b, at + 30);
        const std::uint16_t commentLen = U16(b, at + 32);
        const std::uint32_t extAttr = U32(b, at + 38);
        const std::uint32_t localAt = U32(b, at + 42);
        if (at + 46 + nameLen > b.size() || localAt + 30 > b.size() ||
            U32(b, localAt) != 0x04034b50u) {
            problems.push_back("zip 条目损坏");
            return false;
        }
        ZipEntryData entry;
        entry.name.assign(reinterpret_cast<const char*>(b.data() + at + 46),
                          nameLen);
        entry.isSymlink = ((extAttr >> 16) & 0xF000u) == 0xA000u;
        if (method != 0)
            problems.push_back("不支持的压缩方式（仅 stored）: " + entry.name);
        const size_t dataAt = localAt + 30 + U16(b, localAt + 26) +
                              U16(b, localAt + 28);
        if (dataAt + rawSize > b.size()) {
            problems.push_back("条目数据越界: " + entry.name);
            return false;
        }
        entry.data.assign(b.begin() + dataAt, b.begin() + dataAt + rawSize);
        entries.push_back(std::move(entry));
        at += 46 + nameLen + extraLen + commentLen;
    }
    return problems.empty();
}
// Archive path -> file under AppData (single mapping used by export,
// import and sync so they can never disagree).
std::wstring LocalPathFor(const std::string& archivePath) {
    if (archivePath == "manifests/packs.json")
        return AppDataDir() + L"\\packs\\registry.json";
    if (archivePath == "manifests/plugins.json")
        return AppDataDir() + L"\\plugins.json";
    std::wstring rel = Widen(archivePath);
    std::replace(rel.begin(), rel.end(), L'/', L'\\');
    return AppDataDir() + L"\\" + rel;
}
void CollectLayoutFiles(const std::wstring& dir, const std::string& prefix,
                        std::map<std::string, std::vector<unsigned char>>& out) {
    WIN32_FIND_DATAW data{};
    HANDLE find = FindFirstFileW((dir + L"\\*").c_str(), &data);
    if (find == INVALID_HANDLE_VALUE) return;
    do {
        const std::wstring name = data.cFileName;
        if (name == L"." || name == L"..") continue;
        const std::string rel = prefix + Narrow(name);
        if (data.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) {
            if (!(data.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT))
                CollectLayoutFiles(dir + L"\\" + name, rel + "/", out);
        } else {
            std::vector<unsigned char> bytes;
            if (ReadBytes(dir + L"\\" + name, bytes)) out[rel] = bytes;
        }
    } while (FindNextFileW(find, &data));
    FindClose(find);
}
struct Gathered {
    std::vector<backup::SourceFile> candidates;
    std::map<std::string, std::vector<unsigned char>> contents;
};
Gathered Gather(const settings::Settings& settings,
                const profiles::ProfileStore& profiles) {
    Gathered gathered;
    const auto add = [&](backup::ItemKind kind, const std::string& path,
                         const std::string& text) {
        std::vector<unsigned char> bytes(text.begin(), text.end());
        gathered.candidates.push_back(
            {kind, path, Sha256Hex(bytes),
             static_cast<std::int64_t>(bytes.size()), false});
        gathered.contents[path] = std::move(bytes);
    };
    add(backup::ItemKind::Settings, "settings.json",
        settings::Serialize(settings));
    add(backup::ItemKind::Profiles, "profiles.json", profiles.Serialize());
    std::map<std::string, std::vector<unsigned char>> layouts;
    CollectLayoutFiles(AppDataDir() + L"\\layouts", "layouts/", layouts);
    for (const auto& [path, bytes] : layouts) {
        gathered.candidates.push_back(
            {backup::ItemKind::Layouts, path, Sha256Hex(bytes),
             static_cast<std::int64_t>(bytes.size()), false});
        gathered.contents[path] = bytes;
    }
    const std::string packs = ReadText(LocalPathFor("manifests/packs.json"));
    if (!packs.empty()) add(backup::ItemKind::PackList, "manifests/packs.json", packs);
    const std::string plugins =
        ReadText(LocalPathFor("manifests/plugins.json"));
    if (!plugins.empty())
        add(backup::ItemKind::PluginList, "manifests/plugins.json", plugins);
    return gathered;
}
} // namespace

profiles::ProfileStore LoadProfiles() {
    const std::string json = ReadText(AppDataDir() + L"\\profiles.json");
    if (!json.empty())
        if (const auto parsed = profiles::ProfileStore::Parse(json))
            return *parsed;
    return profiles::ProfileStore{};
}
bool SaveProfiles(const profiles::ProfileStore& store) {
    EnsureDir(AppDataDir());
    return WriteText(AppDataDir() + L"\\profiles.json", store.Serialize());
}
BackupReport ExportBackup(const std::wstring& destDbbackup,
                          const backup::Selection& selection,
                          const settings::Settings& settings,
                          const profiles::ProfileStore& profiles) {
    BackupReport report;
    const Gathered gathered = Gather(settings, profiles);
    const auto plan = backup::PlanExport(selection, gathered.candidates,
                                         kAppVersion, NowUnix(), DeviceName(),
                                         false);
    report.lines = plan.problems;
    if (plan.manifest.entries.empty()) {
        report.lines.push_back("没有可备份的内容，已取消");
        return report;
    }
    std::vector<std::pair<std::string, std::vector<unsigned char>>> entries;
    const std::string manifestJson = backup::SerializeManifest(plan.manifest);
    entries.emplace_back(
        "backup.json",
        std::vector<unsigned char>(manifestJson.begin(), manifestJson.end()));
    for (const auto& entry : plan.manifest.entries)
        entries.emplace_back(entry.path, gathered.contents.at(entry.path));
    report.ok = WriteStoredZip(destDbbackup, entries);
    report.lines.push_back(report.ok
        ? "已导出 " + std::to_string(plan.manifest.entries.size()) +
              " 个文件到备份（不含任何密码/token）"
        : "写入备份文件失败");
    return report;
}
BackupReport ImportBackup(const std::wstring& srcDbbackup,
                          backup::ConflictPolicy policy,
                          settings::Settings* settingsOut,
                          profiles::ProfileStore* profilesOut) {
    BackupReport report;
    std::vector<ZipEntryData> entries;
    if (!ReadStoredZip(srcDbbackup, entries, report.lines)) return report;
    const ZipEntryData* manifestEntry = nullptr;
    std::map<std::string, const ZipEntryData*> byPath;
    for (const auto& entry : entries) {
        byPath[entry.name] = &entry;
        if (entry.name == "backup.json") manifestEntry = &entry;
    }
    if (!manifestEntry) {
        report.lines.push_back("缺少 backup.json，不是 DeskBrain 备份");
        return report;
    }
    const auto manifest = backup::ParseManifest(std::string(
        manifestEntry->data.begin(), manifestEntry->data.end()));
    if (!manifest) {
        report.lines.push_back("backup.json 无法解析");
        return report;
    }
    // Core validation + hash verification before anything is written.
    auto problems = backup::ValidateManifest(*manifest, kAppVersion);
    std::map<std::string, std::string> actual;
    for (const auto& entry : entries)
        if (entry.name != "backup.json")
            actual[entry.name] = Sha256Hex(entry.data);
    const auto hashProblems = backup::VerifyHashes(*manifest, actual);
    problems.insert(problems.end(), hashProblems.begin(), hashProblems.end());
    for (const auto& entry : entries)
        if (entry.isSymlink)
            problems.push_back("拒绝符号链接条目: " + entry.name);
    if (!problems.empty()) {
        report.lines = problems;
        report.lines.push_back("校验未通过，未恢复任何文件");
        return report;
    }
    std::map<std::string, std::string> existing;
    for (const auto& entry : manifest->entries) {
        std::vector<unsigned char> bytes;
        if (ReadBytes(LocalPathFor(entry.path), bytes))
            existing[entry.path] = Sha256Hex(bytes);
    }
    settings::Settings settings = LoadSettings();
    profiles::ProfileStore profiles = LoadProfiles();
    const auto steps = backup::PlanImport(*manifest, existing, policy);
    for (const auto& step : steps) {
        const ZipEntryData* entry = byPath[step.path];
        const std::string text(entry->data.begin(), entry->data.end());
        switch (step.action) {
        case backup::ImportAction::KeepExisting:
            report.lines.push_back("保留现有: " + step.path + "（" + step.reason + "）");
            break;
        case backup::ImportAction::Merge:
            if (step.path == "settings.json") {
                const auto incoming = settings::ParseAndMigrate(text);
                for (const auto& d : settings::Catalog())
                    if (const auto value = settings::GetValue(incoming, d.key))
                        settings::SetValue(settings, d.key, *value);
                for (const auto& pin : incoming.pinnedApps)
                    if (std::find(settings.pinnedApps.begin(),
                                  settings.pinnedApps.end(), pin) ==
                        settings.pinnedApps.end())
                        settings.pinnedApps.push_back(pin);
                SaveSettings(settings);
            } else if (step.path == "profiles.json") {
                if (const auto incoming = profiles::ProfileStore::Parse(text))
                    for (const auto& profile : incoming->List())
                        if (!profiles.Find(profile.id)) profiles.Add(profile);
                SaveProfiles(profiles);
            }
            report.lines.push_back("已合并: " + step.path);
            break;
        case backup::ImportAction::Write:
        case backup::ImportAction::WriteConflictCopy: {
            const std::wstring target = LocalPathFor(step.targetPath);
            EnsureParentDir(target);
            const bool ok = WriteBytes(target, entry->data);
            report.lines.push_back(std::string(ok ? "已恢复: " : "恢复失败: ") +
                                   step.targetPath + "（" + step.reason + "）");
            if (!ok) return report;
            break;
        }
        }
    }
    if (settingsOut) *settingsOut = LoadSettings();
    if (profilesOut) *profilesOut = LoadProfiles();
    report.ok = true;
    return report;
}
bool CreateRestorePoint(const settings::Settings& settings,
                        const profiles::ProfileStore& profiles) {
    const std::wstring dir = AppDataDir() + L"\\backups";
    EnsureDir(dir);
    const Gathered gathered = Gather(settings, profiles);
    const auto plan = backup::PlanExport(backup::Selection{},
                                         gathered.candidates, kAppVersion,
                                         NowUnix(), DeviceName(), true);
    if (plan.manifest.entries.empty()) return false;
    std::vector<std::pair<std::string, std::vector<unsigned char>>> entries;
    const std::string manifestJson = backup::SerializeManifest(plan.manifest);
    entries.emplace_back(
        "backup.json",
        std::vector<unsigned char>(manifestJson.begin(), manifestJson.end()));
    for (const auto& entry : plan.manifest.entries)
        entries.emplace_back(entry.path, gathered.contents.at(entry.path));
    return WriteStoredZip(
        dir + L"\\" + Widen(backup::BackupFileName(NowUnix(), true)), entries);
}
int PruneRestorePoints(int keep) {
    const std::wstring dir = AppDataDir() + L"\\backups";
    std::vector<backup::BackupFile> files;
    WIN32_FIND_DATAW data{};
    HANDLE find = FindFirstFileW((dir + L"\\*.dbbackup").c_str(), &data);
    if (find == INVALID_HANDLE_VALUE) return 0;
    do {
        const std::string name = Narrow(data.cFileName);
        ULARGE_INTEGER stamp{};
        stamp.LowPart = data.ftLastWriteTime.dwLowDateTime;
        stamp.HighPart = data.ftLastWriteTime.dwHighDateTime;
        // FILETIME (100ns since 1601) -> unix seconds.
        const std::int64_t created =
            static_cast<std::int64_t>(stamp.QuadPart / 10000000ULL) -
            11644473600LL;
        files.push_back({name, created,
                         static_cast<std::int64_t>(data.nFileSizeLow),
                         name.rfind("deskbrain-restore-", 0) == 0});
    } while (FindNextFileW(find, &data));
    FindClose(find);
    int removed = 0;
    for (const auto& file : backup::PlanRetention(files, keep))
        if (DeleteFileW((dir + L"\\" + Widen(file.path)).c_str())) ++removed;
    return removed;
}
BackupReport SyncToFolder(const settings::Settings& settings,
                          const profiles::ProfileStore& profiles) {
    BackupReport report;
    if (!settings.syncEnabled || settings.syncFolder.empty()) {
        report.lines.push_back("未开启同步或未选择同步文件夹");
        return report;
    }
    const std::wstring folder = Widen(settings.syncFolder);
    EnsureDir(folder);
    const Gathered gathered = Gather(settings, profiles);
    std::map<std::string, backup::SyncFileState> local, remote;
    for (const auto& file : gathered.candidates) {
        if (file.kind == backup::ItemKind::PackList ||
            file.kind == backup::ItemKind::PluginList)
            continue; // lists stay local; settings/profiles/layouts sync
        local[file.path] = {file.sha256, NowUnix(), file.bytes};
    }
    const auto remotePath = [&](const std::string& path) {
        std::wstring rel = Widen(path);
        std::replace(rel.begin(), rel.end(), L'/', L'\\');
        return folder + L"\\" + rel;
    };
    std::map<std::string, std::vector<unsigned char>> remoteContents;
    for (const auto& [path, state] : local) {
        std::vector<unsigned char> bytes;
        if (ReadBytes(remotePath(path), bytes)) {
            remote[path] = {Sha256Hex(bytes), 0,
                            static_cast<std::int64_t>(bytes.size())};
            remoteContents[path] = bytes;
        }
    }
    // Remote-only files under the synced roots.
    std::map<std::string, std::vector<unsigned char>> remoteLayouts;
    CollectLayoutFiles(folder + L"\\layouts", "layouts/", remoteLayouts);
    for (const auto& [path, bytes] : remoteLayouts)
        if (!remote.count(path)) {
            remote[path] = {Sha256Hex(bytes), 0,
                            static_cast<std::int64_t>(bytes.size())};
            remoteContents[path] = bytes;
        }
    for (const char* name : {"settings.json", "profiles.json"}) {
        std::vector<unsigned char> bytes;
        if (!remote.count(name) && ReadBytes(remotePath(name), bytes)) {
            remote[name] = {Sha256Hex(bytes), 0,
                            static_cast<std::int64_t>(bytes.size())};
            remoteContents[name] = bytes;
        }
    }
    // Last-sync state: {"path": "sha256", ...} in AppData.
    std::map<std::string, std::string> base;
    {
        const std::string json = ReadText(AppDataDir() + L"\\sync-state.json");
        std::size_t pos = 0;
        while (true) {
            const auto q1 = json.find('"', pos);
            if (q1 == std::string::npos) break;
            const auto q2 = json.find('"', q1 + 1);
            if (q2 == std::string::npos) break;
            const auto colon = json.find(':', q2);
            if (colon == std::string::npos) break;
            const auto q3 = json.find('"', colon);
            if (q3 == std::string::npos) break;
            const auto q4 = json.find('"', q3 + 1);
            if (q4 == std::string::npos) break;
            base[json.substr(q1 + 1, q2 - q1 - 1)] =
                json.substr(q3 + 1, q4 - q3 - 1);
            pos = q4 + 1;
        }
    }
    const auto steps = backup::PlanSync(local, remote, base, DeviceName());
    std::map<std::string, std::string> newBase;
    for (const auto& step : steps) {
        const auto localIt = gathered.contents.find(step.path);
        switch (step.action) {
        case backup::SyncAction::InSync:
            if (local.count(step.path)) newBase[step.path] = local[step.path].sha256;
            break;
        case backup::SyncAction::Upload:
        case backup::SyncAction::KeepModified:
            if (localIt != gathered.contents.end()) {
                EnsureParentDir(remotePath(step.path));
                WriteBytes(remotePath(step.path), localIt->second);
                newBase[step.path] = local[step.path].sha256;
                report.lines.push_back("已同步到文件夹: " + step.path);
            } else if (remoteContents.count(step.path)) {
                const std::wstring target = LocalPathFor(step.path);
                EnsureParentDir(target);
                WriteBytes(target, remoteContents[step.path]);
                newBase[step.path] = remote[step.path].sha256;
                report.lines.push_back("已从文件夹恢复: " + step.path);
            }
            break;
        case backup::SyncAction::Download: {
            const std::wstring target = LocalPathFor(step.path);
            EnsureParentDir(target);
            WriteBytes(target, remoteContents[step.path]);
            newBase[step.path] = remote[step.path].sha256;
            report.lines.push_back("已从文件夹拉回: " + step.path);
            break;
        }
        case backup::SyncAction::ConflictKeepBoth: {
            // Local version wins the canonical name; the remote version
            // is preserved as a conflict copy on both sides.
            const std::wstring copyLocal = LocalPathFor(step.conflictCopyPath);
            EnsureParentDir(copyLocal);
            WriteBytes(copyLocal, remoteContents[step.path]);
            EnsureParentDir(remotePath(step.conflictCopyPath));
            WriteBytes(remotePath(step.conflictCopyPath),
                       remoteContents[step.path]);
            WriteBytes(remotePath(step.path), localIt->second);
            newBase[step.path] = local[step.path].sha256;
            report.lines.push_back("冲突已保留两份: " + step.path + " / " +
                                   step.conflictCopyPath);
            break;
        }
        case backup::SyncAction::DeleteRemote:
            DeleteFileW(remotePath(step.path).c_str());
            report.lines.push_back("已同步删除（文件夹）: " + step.path);
            break;
        case backup::SyncAction::DeleteLocal:
            DeleteFileW(LocalPathFor(step.path).c_str());
            report.lines.push_back("已同步删除（本地）: " + step.path);
            break;
        }
    }
    std::string stateJson = "{";
    bool first = true;
    for (const auto& [path, hash] : newBase) {
        if (!first) stateJson += ",";
        first = false;
        stateJson += "\n  \"" + path + "\": \"" + hash + "\"";
    }
    stateJson += "\n}\n";
    WriteText(AppDataDir() + L"\\sync-state.json", stateJson);
    if (report.lines.empty()) report.lines.push_back("已是最新，无需同步");
    report.ok = true;
    return report;
}

// ---- Settings center window: renders core Catalog(), nothing more. ----
namespace {
constexpr int kCtlGroups = 200, kCtlSearch = 201, kCtlProfile = 202;
constexpr int kCtlProfileSwitch = 203, kCtlProfileCopy = 204;
constexpr int kCtlStatus = 206, kCtlPolicy = 207;
constexpr int kBtnExport = 210, kBtnImport = 211, kBtnRestorePoint = 212;
constexpr int kBtnSync = 213, kBtnResetAll = 214, kBtnRescue = 215;
constexpr int kBtnClose = 216, kBtnResetGroup = 217;
constexpr int kItemBase = 1000, kRecordBase = 3000;
constexpr std::size_t kMaxVisibleItems = 10;

std::wstring KeyName(WPARAM vk) {
    if (vk >= 'A' && vk <= 'Z') return std::wstring(1, static_cast<wchar_t>(vk));
    if (vk >= '0' && vk <= '9') return std::wstring(1, static_cast<wchar_t>(vk));
    if (vk >= VK_F1 && vk <= VK_F12)
        return L"F" + std::to_wstring(vk - VK_F1 + 1);
    switch (vk) {
    case VK_SPACE: return L"Space";
    case VK_TAB: return L"Tab";
    case VK_RETURN: return L"Enter";
    case VK_OEM_3: return L"`";
    default: return {};
    }
}
} // namespace
struct SettingsWindow::Impl {
    HINSTANCE instance = nullptr;
    HWND hwnd = nullptr;
    settings::Settings settings;
    profiles::ProfileStore profiles;
    Callbacks callbacks;
    std::string group = "appearance";
    std::string recordingKey; // hotkey key being recorded, empty = idle
    struct ItemControl {
        std::string key;
        HWND control = nullptr;
        HWND label = nullptr;
        HWND record = nullptr;
    };
    std::vector<ItemControl> items;
    HWND groupsList = nullptr, searchEdit = nullptr, profileCombo = nullptr;
    HWND policyCombo = nullptr, statusText = nullptr;

    void SetStatus(const std::string& text) {
        if (statusText) SetWindowTextW(statusText, Widen(text).c_str());
    }
    void NotifyChanged() {
        SaveSettings(settings);
        if (callbacks.onSettingsChanged) callbacks.onSettingsChanged(settings);
        const auto conflicts = settings::HotkeyConflicts(settings);
        if (!conflicts.empty())
            SetStatus("热键冲突: " + conflicts.front().first + " 与 " +
                      conflicts.front().second);
        else
            SetStatus("已保存（settings v4）");
    }
    void ApplyValue(const std::string& key, const std::string& raw) {
        if (!settings::SetValueFromString(settings, key, raw)) {
            SetStatus("取值不合法，已恢复原值: " + key);
            RebuildItems();
            return;
        }
        if (key == "autostart") SetAutostart(settings.autostart);
        NotifyChanged();
    }
    void RefreshProfiles() {
        if (!profileCombo) return;
        SendMessageW(profileCombo, CB_RESETCONTENT, 0, 0);
        int active = 0;
        const auto& list = profiles.List();
        for (std::size_t i = 0; i < list.size(); ++i) {
            SendMessageW(profileCombo, CB_ADDSTRING, 0,
                         reinterpret_cast<LPARAM>(Widen(list[i].name).c_str()));
            if (list[i].id == profiles.ActiveId()) active = static_cast<int>(i);
        }
        SendMessageW(profileCombo, CB_SETCURSEL, active, 0);
    }
    void RebuildItems() {
        for (const auto& item : items) {
            if (item.control) DestroyWindow(item.control);
            if (item.label) DestroyWindow(item.label);
            if (item.record) DestroyWindow(item.record);
        }
        items.clear();
        wchar_t query[128]{};
        if (searchEdit) GetWindowTextW(searchEdit, query, ARRAYSIZE(query));
        std::vector<settings::SettingDescriptor> visible;
        if (query[0]) {
            visible = settings::Search(Narrow(query));
        } else {
            for (const auto& d : settings::Catalog())
                if (d.group == group) visible.push_back(d);
        }
        const bool truncated = visible.size() > kMaxVisibleItems;
        if (truncated) visible.resize(kMaxVisibleItems);
        int y = 118;
        for (std::size_t i = 0; i < visible.size(); ++i) {
            const auto& d = visible[i];
            const int id = kItemBase + static_cast<int>(i);
            ItemControl item;
            item.key = d.key;
            std::string label = d.label;
            if (query[0]) {
                for (const auto& [gid, glabel] : settings::Groups())
                    if (gid == d.group) label = glabel + " · " + label;
            }
            item.label = CreateWindowExW(
                0, L"STATIC", Widen(label).c_str(),
                WS_CHILD | WS_VISIBLE, 216, y + 4, 300, 24, hwnd, nullptr,
                instance, nullptr);
            const auto value = settings::GetValue(settings, d.key);
            const std::string raw =
                value ? settings::ValueToString(*value) : d.defaultValue;
            if (d.type == settings::SettingType::Bool) {
                item.control = CreateWindowExW(
                    0, L"BUTTON", L"", WS_CHILD | WS_VISIBLE | BS_AUTOCHECKBOX,
                    530, y, 24, 24, hwnd,
                    reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)),
                    instance, nullptr);
                SendMessageW(item.control, BM_SETCHECK,
                             raw == "true" ? BST_CHECKED : BST_UNCHECKED, 0);
            } else if (d.type == settings::SettingType::Enum) {
                item.control = CreateWindowExW(
                    0, L"COMBOBOX", L"",
                    WS_CHILD | WS_VISIBLE | CBS_DROPDOWNLIST | WS_VSCROLL,
                    530, y, 180, 200, hwnd,
                    reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)),
                    instance, nullptr);
                int selected = 0;
                for (std::size_t c = 0; c < d.choices.size(); ++c) {
                    SendMessageW(item.control, CB_ADDSTRING, 0,
                                 reinterpret_cast<LPARAM>(
                                     Widen(d.choices[c]).c_str()));
                    if (d.choices[c] == raw) selected = static_cast<int>(c);
                }
                SendMessageW(item.control, CB_SETCURSEL, selected, 0);
            } else {
                item.control = CreateWindowExW(
                    0, L"EDIT", Widen(raw).c_str(),
                    WS_CHILD | WS_VISIBLE | WS_BORDER | ES_AUTOHSCROLL,
                    530, y, d.group == "hotkeys" ? 120 : 180, 26, hwnd,
                    reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)),
                    instance, nullptr);
                if (d.group == "hotkeys")
                    item.record = CreateWindowExW(
                        0, L"BUTTON", L"录制",
                        WS_CHILD | WS_VISIBLE | BS_PUSHBUTTON, 656, y, 54, 26,
                        hwnd,
                        reinterpret_cast<HMENU>(static_cast<INT_PTR>(
                            kRecordBase + static_cast<int>(i))),
                        instance, nullptr);
            }
            items.push_back(item);
            y += 36;
        }
        if (truncated)
            SetStatus("搜索结果较多，仅显示前 10 项，请细化关键词");
    }
    std::wstring PickFile(bool save, const wchar_t* filter,
                          const wchar_t* defaultName) {
        wchar_t path[MAX_PATH * 2]{};
        if (defaultName) wcscpy_s(path, defaultName);
        OPENFILENAMEW dialog{};
        dialog.lStructSize = sizeof(dialog);
        dialog.hwndOwner = hwnd;
        dialog.lpstrFilter = filter;
        dialog.lpstrFile = path;
        dialog.nMaxFile = ARRAYSIZE(path);
        dialog.lpstrDefExt = L"dbbackup";
        dialog.Flags = save ? OFN_OVERWRITEPROMPT
                            : OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST;
        const bool ok = save ? GetSaveFileNameW(&dialog)
                             : GetOpenFileNameW(&dialog);
        return ok ? std::wstring(path) : std::wstring{};
    }
    void ShowReport(const BackupReport& report) {
        std::string text;
        for (const auto& line : report.lines) {
            if (!text.empty()) text += "；";
            text += line;
        }
        SetStatus(text.empty() ? (report.ok ? "完成" : "失败") : text);
    }
    void Command(int id, int notify) {
        if (id >= kRecordBase &&
            id < kRecordBase + static_cast<int>(items.size())) {
            recordingKey = items[id - kRecordBase].key;
            SetStatus("按下组合键录制（Esc 取消）: " + recordingKey);
            SetFocus(hwnd);
            return;
        }
        if (id >= kItemBase && id < kItemBase + static_cast<int>(items.size())) {
            const auto& item = items[id - kItemBase];
            const auto* descriptor = settings::Find(item.key);
            if (!descriptor) return;
            if (descriptor->type == settings::SettingType::Bool) {
                const bool checked =
                    SendMessageW(item.control, BM_GETCHECK, 0, 0) == BST_CHECKED;
                ApplyValue(item.key, checked ? "true" : "false");
            } else if (descriptor->type == settings::SettingType::Enum) {
                if (notify != CBN_SELCHANGE) return;
                const auto index = static_cast<int>(
                    SendMessageW(item.control, CB_GETCURSEL, 0, 0));
                if (index >= 0 &&
                    index < static_cast<int>(descriptor->choices.size()))
                    ApplyValue(item.key, descriptor->choices[index]);
            } else if (notify == EN_KILLFOCUS) {
                wchar_t buffer[512]{};
                GetWindowTextW(item.control, buffer, ARRAYSIZE(buffer));
                ApplyValue(item.key, Narrow(buffer));
            }
            return;
        }
        switch (id) {
        case kCtlGroups:
            if (notify == LBN_SELCHANGE) {
                const auto index = static_cast<int>(
                    SendMessageW(groupsList, LB_GETCURSEL, 0, 0));
                if (index >= 0 &&
                    index < static_cast<int>(settings::Groups().size())) {
                    group = settings::Groups()[index].first;
                    if (searchEdit) SetWindowTextW(searchEdit, L"");
                    RebuildItems();
                }
            }
            break;
        case kCtlSearch:
            if (notify == EN_CHANGE) RebuildItems();
            break;
        case kCtlProfileSwitch: {
            const auto index = static_cast<int>(
                SendMessageW(profileCombo, CB_GETCURSEL, 0, 0));
            if (index < 0 ||
                index >= static_cast<int>(profiles.List().size()))
                break;
            const std::string target = profiles.List()[index].id;
            if (const auto applied = profiles.Switch(target, settings)) {
                settings = *applied;
                SaveProfiles(profiles);
                NotifyChanged();
                RebuildItems();
                SetStatus("已切换方案: " + profiles.Active()->name);
            }
            break;
        }
        case kCtlProfileCopy: {
            std::string newId = profiles.ActiveId() + "-copy";
            int suffix = 2;
            while (profiles.Find(newId))
                newId = profiles.ActiveId() + "-copy-" +
                        std::to_string(suffix++);
            if (profiles.Duplicate(profiles.ActiveId(), newId,
                                   profiles.Active()->name + " 副本")) {
                SaveProfiles(profiles);
                RefreshProfiles();
                SetStatus("已复制方案: " + newId);
            }
            break;
        }
        case kBtnExport: {
            const auto path = PickFile(
                true, L"DeskBrain 备份 (*.dbbackup)\0*.dbbackup\0",
                Widen(backup::BackupFileName(NowUnix(), false)).c_str());
            if (!path.empty())
                ShowReport(ExportBackup(path, backup::Selection{}, settings,
                                        profiles));
            break;
        }
        case kBtnImport: {
            const auto path = PickFile(
                false, L"DeskBrain 备份 (*.dbbackup)\0*.dbbackup\0", nullptr);
            if (path.empty()) break;
            const auto policyIndex = static_cast<int>(
                SendMessageW(policyCombo, CB_GETCURSEL, 0, 0));
            const auto policy = policyIndex == 1
                ? backup::ConflictPolicy::Overwrite
                : policyIndex == 2 ? backup::ConflictPolicy::Skip
                                   : backup::ConflictPolicy::Merge;
            settings::Settings restored;
            profiles::ProfileStore restoredProfiles;
            const auto report =
                ImportBackup(path, policy, &restored, &restoredProfiles);
            ShowReport(report);
            if (report.ok) {
                settings = restored;
                profiles = restoredProfiles;
                RefreshProfiles();
                NotifyChanged();
                RebuildItems();
            }
            break;
        }
        case kBtnRestorePoint:
            if (CreateRestorePoint(settings, profiles)) {
                PruneRestorePoints(settings.autoBackupKeep);
                SetStatus("恢复点已创建（保留 " +
                          std::to_string(settings.autoBackupKeep) + " 份）");
            } else {
                SetStatus("恢复点创建失败");
            }
            break;
        case kBtnSync: ShowReport(SyncToFolder(settings, profiles)); break;
        case kBtnResetGroup:
            if (settings::ResetGroup(settings, group)) {
                NotifyChanged();
                RebuildItems();
                SetStatus("本组已恢复默认");
            }
            break;
        case kBtnResetAll:
            settings::ResetAll(settings);
            NotifyChanged();
            RebuildItems();
            SetStatus("全部设置已恢复默认（固定应用保留）");
            break;
        case kBtnRescue:
            if (callbacks.onRescueTaskbar) callbacks.onRescueTaskbar();
            break;
        case kBtnClose: ShowWindow(hwnd, SW_HIDE); break;
        }
    }
    LRESULT Handle(HWND window, UINT msg, WPARAM wp, LPARAM lp) {
        switch (msg) {
        case WM_COMMAND:
            Command(LOWORD(wp), HIWORD(wp));
            return 0;
        case WM_KEYDOWN:
            if (!recordingKey.empty()) {
                if (wp == VK_ESCAPE) {
                    recordingKey.clear();
                    SetStatus("已取消录制");
                    return 0;
                }
                if (wp == VK_CONTROL || wp == VK_SHIFT || wp == VK_MENU ||
                    wp == VK_LWIN || wp == VK_RWIN)
                    return 0; // wait for the real key
                const std::wstring key = KeyName(wp);
                if (!key.empty()) {
                    std::string chord;
                    if (GetKeyState(VK_CONTROL) & 0x8000) chord += "Ctrl+";
                    if (GetKeyState(VK_MENU) & 0x8000) chord += "Alt+";
                    if (GetKeyState(VK_SHIFT) & 0x8000) chord += "Shift+";
                    chord += Narrow(key);
                    const std::string target = recordingKey;
                    recordingKey.clear();
                    ApplyValue(target, chord);
                    RebuildItems();
                }
                return 0;
            }
            break;
        case WM_CLOSE:
            ShowWindow(window, SW_HIDE); // settings window hides, app lives on
            return 0;
        case WM_DESTROY:
            hwnd = nullptr;
            return 0;
        }
        return DefWindowProcW(window, msg, wp, lp);
    }
    static LRESULT CALLBACK Proc(HWND window, UINT msg, WPARAM wp, LPARAM lp) {
        Impl* impl = nullptr;
        if (msg == WM_NCCREATE) {
            const auto* create = reinterpret_cast<CREATESTRUCTW*>(lp);
            impl = static_cast<Impl*>(create->lpCreateParams);
            SetWindowLongPtrW(window, GWLP_USERDATA,
                              reinterpret_cast<LONG_PTR>(impl));
        } else {
            impl = reinterpret_cast<Impl*>(
                GetWindowLongPtrW(window, GWLP_USERDATA));
        }
        if (impl) return impl->Handle(window, msg, wp, lp);
        return DefWindowProcW(window, msg, wp, lp);
    }
    HWND MakeButton(const wchar_t* text, int id, int x, int y, int width) {
        return CreateWindowExW(
            0, L"BUTTON", text, WS_CHILD | WS_VISIBLE | BS_PUSHBUTTON, x, y,
            width, 30, hwnd,
            reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)), instance,
            nullptr);
    }
    bool Build() {
        WNDCLASSW windowClass{};
        windowClass.lpfnWndProc = Impl::Proc;
        windowClass.hInstance = instance;
        windowClass.lpszClassName = L"DeskBrainSettingsCenter";
        windowClass.hCursor = LoadCursorW(nullptr, IDC_ARROW);
        windowClass.hbrBackground =
            reinterpret_cast<HBRUSH>(COLOR_WINDOW + 1);
        RegisterClassW(&windowClass); // already-registered is fine
        hwnd = CreateWindowExW(
            0, windowClass.lpszClassName, L"DeskBrain 设置中心",
            WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU, CW_USEDEFAULT,
            CW_USEDEFAULT, 760, 640, nullptr, nullptr, instance, this);
        if (!hwnd) return false;
        searchEdit = CreateWindowExW(
            0, L"EDIT", L"", WS_CHILD | WS_VISIBLE | WS_BORDER | ES_AUTOHSCROLL,
            16, 14, 300, 28, hwnd,
            reinterpret_cast<HMENU>(static_cast<INT_PTR>(kCtlSearch)),
            instance, nullptr);
        SendMessageW(searchEdit, EM_SETCUEBANNER, TRUE,
                     reinterpret_cast<LPARAM>(L"搜索设置（名称/分组/键名）"));
        CreateWindowExW(0, L"STATIC", L"方案", WS_CHILD | WS_VISIBLE, 336, 18,
                        40, 24, hwnd, nullptr, instance, nullptr);
        profileCombo = CreateWindowExW(
            0, L"COMBOBOX", L"",
            WS_CHILD | WS_VISIBLE | CBS_DROPDOWNLIST | WS_VSCROLL, 380, 14,
            150, 200, hwnd,
            reinterpret_cast<HMENU>(static_cast<INT_PTR>(kCtlProfile)),
            instance, nullptr);
        MakeButton(L"切换", kCtlProfileSwitch, 538, 14, 64);
        MakeButton(L"复制方案", kCtlProfileCopy, 610, 14, 90);
        groupsList = CreateWindowExW(
            0, L"LISTBOX", L"",
            WS_CHILD | WS_VISIBLE | WS_BORDER | LBS_NOTIFY, 16, 58, 180, 420,
            hwnd, reinterpret_cast<HMENU>(static_cast<INT_PTR>(kCtlGroups)),
            instance, nullptr);
        for (const auto& [id, label] : settings::Groups())
            SendMessageW(groupsList, LB_ADDSTRING, 0,
                         reinterpret_cast<LPARAM>(Widen(label).c_str()));
        SendMessageW(groupsList, LB_SETCURSEL, 0, 0);
        CreateWindowExW(0, L"STATIC", L"导入冲突策略", WS_CHILD | WS_VISIBLE,
                        216, 492, 100, 24, hwnd, nullptr, instance, nullptr);
        policyCombo = CreateWindowExW(
            0, L"COMBOBOX", L"",
            WS_CHILD | WS_VISIBLE | CBS_DROPDOWNLIST | WS_VSCROLL, 322, 488,
            110, 160, hwnd,
            reinterpret_cast<HMENU>(static_cast<INT_PTR>(kCtlPolicy)),
            instance, nullptr);
        for (const wchar_t* label : {L"合并", L"覆盖", L"跳过"})
            SendMessageW(policyCombo, CB_ADDSTRING, 0,
                         reinterpret_cast<LPARAM>(label));
        SendMessageW(policyCombo, CB_SETCURSEL, 0, 0);
        MakeButton(L"导出备份", kBtnExport, 442, 488, 90);
        MakeButton(L"导入备份", kBtnImport, 540, 488, 90);
        MakeButton(L"创建恢复点", kBtnRestorePoint, 638, 488, 100);
        MakeButton(L"同步到文件夹", kBtnSync, 216, 526, 110);
        MakeButton(L"本组恢复默认", kBtnResetGroup, 334, 526, 110);
        MakeButton(L"全部恢复默认", kBtnResetAll, 452, 526, 110);
        MakeButton(L"找回任务栏", kBtnRescue, 570, 526, 90);
        MakeButton(L"关闭", kBtnClose, 668, 526, 70);
        statusText = CreateWindowExW(
            0, L"STATIC", L"", WS_CHILD | WS_VISIBLE | SS_LEFT, 16, 566, 722,
            40, hwnd,
            reinterpret_cast<HMENU>(static_cast<INT_PTR>(kCtlStatus)),
            instance, nullptr);
        RefreshProfiles();
        RebuildItems();
        return true;
    }
};
bool SettingsWindow::Create(void* instance,
                            const settings::Settings& initial,
                            Callbacks callbacks) {
    Destroy();
    impl_ = new Impl{};
    impl_->instance = static_cast<HINSTANCE>(instance);
    impl_->settings = settings::Clamp(initial);
    impl_->profiles = LoadProfiles();
    impl_->callbacks = std::move(callbacks);
    if (!impl_->Build()) {
        Destroy();
        return false;
    }
    return true;
}
void SettingsWindow::Show() {
    if (!impl_ || !impl_->hwnd) return;
    ShowWindow(impl_->hwnd, SW_SHOW);
    SetForegroundWindow(impl_->hwnd);
}
void SettingsWindow::SetSettings(const settings::Settings& settings) {
    if (!impl_) return;
    impl_->settings = settings::Clamp(settings);
    impl_->RebuildItems();
}
void SettingsWindow::MaybeAutoBackup() {
    if (!impl_ || !impl_->settings.autoBackupEnabled) return;
    // Due when the newest restore point is older than the interval.
    const std::wstring dir = AppDataDir() + L"\\backups";
    std::int64_t newest = 0;
    WIN32_FIND_DATAW data{};
    HANDLE find = FindFirstFileW((dir + L"\\deskbrain-restore-*.dbbackup").c_str(),
                                 &data);
    if (find != INVALID_HANDLE_VALUE) {
        do {
            ULARGE_INTEGER stamp{};
            stamp.LowPart = data.ftLastWriteTime.dwLowDateTime;
            stamp.HighPart = data.ftLastWriteTime.dwHighDateTime;
            newest = std::max(newest,
                              static_cast<std::int64_t>(
                                  stamp.QuadPart / 10000000ULL) -
                                  11644473600LL);
        } while (FindNextFileW(find, &data));
        FindClose(find);
    }
    const std::int64_t interval =
        static_cast<std::int64_t>(impl_->settings.autoBackupIntervalHours) *
        3600;
    if (NowUnix() - newest >= interval &&
        CreateRestorePoint(impl_->settings, impl_->profiles))
        PruneRestorePoints(impl_->settings.autoBackupKeep);
}
void SettingsWindow::Destroy() {
    if (!impl_) return;
    if (impl_->hwnd) DestroyWindow(impl_->hwnd);
    delete impl_;
    impl_ = nullptr;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
profiles::ProfileStore LoadProfiles() { return {}; }
bool SaveProfiles(const profiles::ProfileStore&) { return false; }
BackupReport ExportBackup(const std::wstring&, const backup::Selection&,
                          const settings::Settings&,
                          const profiles::ProfileStore&) { return {}; }
BackupReport ImportBackup(const std::wstring&, backup::ConflictPolicy,
                          settings::Settings*,
                          profiles::ProfileStore*) { return {}; }
bool CreateRestorePoint(const settings::Settings&,
                        const profiles::ProfileStore&) { return false; }
int PruneRestorePoints(int) { return 0; }
BackupReport SyncToFolder(const settings::Settings&,
                          const profiles::ProfileStore&) { return {}; }
bool SettingsWindow::Create(void*, const settings::Settings&, Callbacks) {
    return false;
}
void SettingsWindow::Show() {}
void SettingsWindow::SetSettings(const settings::Settings&) {}
void SettingsWindow::MaybeAutoBackup() {}
void SettingsWindow::Destroy() {}
} // namespace deskbrain::platform::windows
#endif
