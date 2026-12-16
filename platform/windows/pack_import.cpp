#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <bcrypt.h>
#include <commdlg.h>
#include <shellapi.h>
#include <algorithm>
#include <cstdint>
#include <cstdlib>
#include <optional>
#include <cstdio>
#include <cstring>
#include <ctime>
#include <map>
#include <string>
#include <utility>
#include <vector>
namespace deskbrain::platform::windows {
namespace {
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
bool ReadFileBytes(const std::wstring& path, std::vector<unsigned char>& out) {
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
bool WriteFileBytes(const std::wstring& path,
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
std::uint16_t U16(const std::vector<unsigned char>& b, size_t at) {
    return static_cast<std::uint16_t>(b[at] | (b[at + 1] << 8));
}
std::uint32_t U32(const std::vector<unsigned char>& b, size_t at) {
    return static_cast<std::uint32_t>(b[at]) |
           (static_cast<std::uint32_t>(b[at + 1]) << 8) |
           (static_cast<std::uint32_t>(b[at + 2]) << 16) |
           (static_cast<std::uint32_t>(b[at + 3]) << 24);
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
std::uint32_t Crc32(const unsigned char* data, size_t size) {
    std::uint32_t crc = 0xFFFFFFFFu;
    for (size_t i = 0; i < size; ++i) {
        crc ^= data[i];
        for (int bit = 0; bit < 8; ++bit)
            crc = (crc >> 1) ^ (0xEDB88320u & (0u - (crc & 1u)));
    }
    return crc ^ 0xFFFFFFFFu;
}
// Minimal field extractors for pack.json (our own format, see theme.cpp).
std::optional<std::string> StringField(const std::string& json,
                                       const std::string& key,
                                       size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return std::nullopt;
    std::string out;
    for (size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) { out += json[++i]; continue; }
        if (json[i] == '"') return out;
        out += json[i];
    }
    return std::nullopt;
}
struct ZipEntry {
    std::string name;
    size_t dataAt = 0;
    std::uint32_t size = 0;
    bool isSymlink = false;
};
struct ParsedPack {
    packs::PackManifest manifest;
    std::vector<unsigned char> bytes; // whole .dbpack, entries point into it
    std::vector<ZipEntry> entries;
    std::vector<std::string> problems;
};
ParsedPack ParsePack(const std::wstring& path) {
    ParsedPack parsed;
    if (!ReadFileBytes(path, parsed.bytes)) {
        parsed.problems.push_back("无法读取文件");
        return parsed;
    }
    const auto& b = parsed.bytes;
    // Locate End Of Central Directory (signature 0x06054b50).
    size_t eocd = std::string::npos;
    if (b.size() >= 22)
        for (size_t i = b.size() - 22;; --i) {
            if (U32(b, i) == 0x06054b50u) { eocd = i; break; }
            if (i == 0 || b.size() - i > 65557) break;
        }
    if (eocd == std::string::npos) {
        parsed.problems.push_back("不是合法的 zip 容器");
        return parsed;
    }
    const std::uint16_t count = U16(b, eocd + 10);
    size_t at = U32(b, eocd + 16);
    for (std::uint16_t i = 0; i < count; ++i) {
        if (at + 46 > b.size() || U32(b, at) != 0x02014b50u) {
            parsed.problems.push_back("zip 中央目录损坏");
            return parsed;
        }
        const std::uint16_t method = U16(b, at + 10);
        const std::uint32_t compSize = U32(b, at + 20);
        const std::uint32_t rawSize = U32(b, at + 24);
        const std::uint16_t nameLen = U16(b, at + 28);
        const std::uint16_t extraLen = U16(b, at + 30);
        const std::uint16_t commentLen = U16(b, at + 32);
        const std::uint32_t extAttr = U32(b, at + 38);
        const std::uint32_t localAt = U32(b, at + 42);
        if (at + 46 + nameLen > b.size()) {
            parsed.problems.push_back("zip 中央目录损坏");
            return parsed;
        }
        ZipEntry entry;
        entry.name.assign(reinterpret_cast<const char*>(b.data() + at + 46),
                          nameLen);
        entry.size = rawSize;
        entry.isSymlink = ((extAttr >> 16) & 0xF000u) == 0xA000u;
        if (method != 0)
            parsed.problems.push_back(
                "不支持的压缩方式（仅 stored）: " + entry.name);
        if (compSize != rawSize)
            parsed.problems.push_back("条目大小不一致: " + entry.name);
        if (localAt + 30 > b.size() || U32(b, localAt) != 0x04034b50u) {
            parsed.problems.push_back("zip 本地头损坏: " + entry.name);
            return parsed;
        }
        entry.dataAt = localAt + 30 + U16(b, localAt + 26) +
                       U16(b, localAt + 28);
        if (entry.dataAt + entry.size > b.size()) {
            parsed.problems.push_back("条目数据越界: " + entry.name);
            return parsed;
        }
        parsed.entries.push_back(entry);
        at += 46 + nameLen + extraLen + commentLen;
    }
    const ZipEntry* manifestEntry = nullptr;
    for (const auto& entry : parsed.entries)
        if (entry.name == "pack.json") manifestEntry = &entry;
    if (!manifestEntry) {
        parsed.problems.push_back("缺少 pack.json");
        return parsed;
    }
    const std::string json(
        reinterpret_cast<const char*>(b.data() + manifestEntry->dataAt),
        manifestEntry->size);
    auto& m = parsed.manifest;
    m.id = StringField(json, "id").value_or("");
    m.name = StringField(json, "name").value_or("");
    m.version = StringField(json, "version").value_or("");
    m.author = StringField(json, "author").value_or("");
    m.minDeskBrain = StringField(json, "minDeskBrain").value_or("");
    m.description = StringField(json, "description").value_or("");
    m.preview = StringField(json, "preview").value_or("");
    m.signature = StringField(json, "signature").value_or("");
    const auto type = packs::ParsePackType(StringField(json, "type").value_or(""));
    if (!type) parsed.problems.push_back("type 不合法");
    else m.type = *type;
    // Permissions array (bundle widget permissions, shown before install).
    if (const auto at2 = json.find("\"permissions\"");
        at2 != std::string::npos) {
        const auto begin = json.find('[', at2);
        const auto end = json.find(']', at2);
        if (begin != std::string::npos && end != std::string::npos) {
            size_t cursor = begin;
            while (true) {
                const auto open = json.find('"', cursor);
                if (open == std::string::npos || open > end) break;
                const auto close = json.find('"', open + 1);
                if (close == std::string::npos || close > end) break;
                const std::string value = json.substr(open + 1, close - open - 1);
                if (const auto perm = plugins::ParsePermission(value))
                    m.permissions.push_back(*perm);
                else
                    parsed.problems.push_back("permissions 不合法: " + value);
                cursor = close + 1;
            }
        }
    }
    // Contents array: one {"path","sha256","bytes"} object per file.
    size_t cursor = json.find("\"contents\"");
    if (cursor == std::string::npos) {
        parsed.problems.push_back("缺少 contents 清单");
        return parsed;
    }
    while (true) {
        const auto pathAt = json.find("\"path\"", cursor);
        if (pathAt == std::string::npos) break;
        packs::ContentEntry content;
        content.path = StringField(json, "path", pathAt).value_or("");
        content.sha256 = StringField(json, "sha256", pathAt).value_or("");
        const auto bytesAt = json.find("\"bytes\"", pathAt);
        if (bytesAt != std::string::npos) {
            const auto colon = json.find(':', bytesAt);
            if (colon != std::string::npos)
                content.bytes = std::strtoll(json.c_str() + colon + 1,
                                             nullptr, 10);
        }
        for (const auto& entry : parsed.entries)
            if (entry.name == content.path) content.isSymlink = entry.isSymlink;
        m.contents.push_back(content);
        cursor = pathAt + 6;
    }
    // Core validation + full SHA-256 verification, nothing written yet.
    auto problems = packs::ValidateManifest(m, plugins::Version{0, 6, 0});
    parsed.problems.insert(parsed.problems.end(), problems.begin(),
                           problems.end());
    std::map<std::string, std::string> actual;
    for (const auto& entry : parsed.entries) {
        if (entry.name != "pack.json" &&
            !packs::IsSafeContentPath(entry.name))
            parsed.problems.push_back("不安全的内容路径: " + entry.name);
        actual[entry.name] =
            Sha256Hex(b.data() + entry.dataAt, entry.size);
    }
    problems = packs::VerifyHashes(m, actual);
    parsed.problems.insert(parsed.problems.end(), problems.begin(),
                           problems.end());
    return parsed;
}
std::wstring PacksDir() { return AppDataDir() + L"\\packs"; }
packs::InstalledRegistry LoadRegistry() {
    std::vector<unsigned char> bytes;
    if (ReadFileBytes(PacksDir() + L"\\registry.json", bytes)) {
        const std::string json(reinterpret_cast<const char*>(bytes.data()),
                               bytes.size());
        if (const auto parsed = packs::InstalledRegistry::Parse(json))
            return *parsed;
    }
    return packs::InstalledRegistry{};
}
bool SaveRegistry(const packs::InstalledRegistry& registry) {
    CreateDirectoryW(AppDataDir().c_str(), nullptr);
    CreateDirectoryW(PacksDir().c_str(), nullptr);
    const std::string json = registry.Serialize();
    return WriteFileBytes(PacksDir() + L"\\registry.json",
                          std::vector<unsigned char>(json.begin(), json.end()));
}
bool DeleteTree(const std::wstring& dir) {
    WIN32_FIND_DATAW data{};
    HANDLE find = FindFirstFileW((dir + L"\\*").c_str(), &data);
    if (find != INVALID_HANDLE_VALUE) {
        do {
            const std::wstring name = data.cFileName;
            if (name == L"." || name == L"..") continue;
            const std::wstring child = dir + L"\\" + name;
            if ((data.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) &&
                !(data.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT))
                DeleteTree(child);
            else
                DeleteFileW(child.c_str()); // links deleted, never followed
        } while (FindNextFileW(find, &data));
        FindClose(find);
    }
    return RemoveDirectoryW(dir.c_str()) != FALSE;
}
bool EnsureParentDirs(const std::wstring& filePath) {
    for (size_t i = 0; i < filePath.size(); ++i)
        if (filePath[i] == L'\\' && i > 2)
            CreateDirectoryW(filePath.substr(0, i).c_str(), nullptr);
    return true;
}
PackImportReport ReportFrom(const ParsedPack& parsed) {
    PackImportReport report;
    report.packId = parsed.manifest.id;
    report.name = parsed.manifest.name;
    report.version = parsed.manifest.version;
    report.type = packs::ToString(parsed.manifest.type);
    report.problems = parsed.problems;
    for (const auto perm : parsed.manifest.permissions)
        report.permissions.push_back(plugins::ToString(perm));
    report.ok = parsed.problems.empty();
    return report;
}
} // namespace

PackImportReport PackImporter::Inspect(const std::wstring& dbpackPath) {
    ParsedPack parsed = ParsePack(dbpackPath);
    PackImportReport report = ReportFrom(parsed);
    if (report.ok) {
        const auto registry = LoadRegistry();
        std::optional<packs::InstalledPack> installed;
        if (const auto* found = registry.Find(parsed.manifest.id))
            installed = *found;
        report.decision =
            packs::DecideInstall(parsed.manifest, installed).reason;
    }
    return report;
}
PackImportReport PackImporter::Install(const std::wstring& dbpackPath,
                                       bool allowDowngrade) {
    ParsedPack parsed = ParsePack(dbpackPath);
    PackImportReport report = ReportFrom(parsed);
    if (!report.ok) return report;
    auto registry = LoadRegistry();
    std::optional<packs::InstalledPack> installed;
    if (const auto* found = registry.Find(parsed.manifest.id))
        installed = *found;
    const auto decision =
        packs::DecideInstall(parsed.manifest, installed, allowDowngrade);
    report.decision = decision.reason;
    if (!decision.MayProceed()) {
        report.ok = false;
        report.problems.push_back(decision.reason);
        return report;
    }
    // Extract to staging first; only a fully-written pack replaces the old.
    CreateDirectoryW(AppDataDir().c_str(), nullptr);
    CreateDirectoryW(PacksDir().c_str(), nullptr);
    const std::wstring staging =
        PacksDir() + L"\\.staging-" + Widen(parsed.manifest.id);
    const std::wstring target = PacksDir() + L"\\" + Widen(parsed.manifest.id);
    DeleteTree(staging);
    CreateDirectoryW(staging.c_str(), nullptr);
    for (const auto& entry : parsed.entries) {
        std::wstring relative = Widen(entry.name);
        std::replace(relative.begin(), relative.end(), L'/', L'\\');
        const std::wstring dest = staging + L"\\" + relative;
        EnsureParentDirs(dest);
        const std::vector<unsigned char> data(
            parsed.bytes.begin() + entry.dataAt,
            parsed.bytes.begin() + entry.dataAt + entry.size);
        if (!WriteFileBytes(dest, data)) {
            DeleteTree(staging);
            report.ok = false;
            report.problems.push_back("写入失败: " + entry.name);
            return report;
        }
    }
    DeleteTree(target);
    if (!MoveFileExW(staging.c_str(), target.c_str(), MOVEFILE_WRITE_THROUGH)) {
        DeleteTree(staging);
        report.ok = false;
        report.problems.push_back("安装目录换入失败");
        return report;
    }
    registry.Add(packs::ToInstalled(
        parsed.manifest, static_cast<std::int64_t>(std::time(nullptr))));
    if (!SaveRegistry(registry)) {
        report.ok = false;
        report.problems.push_back("注册表写入失败");
        return report;
    }
    report.installedPath = Narrow(target);
    return report;
}
bool PackImporter::Uninstall(const std::string& packId) {
    if (!plugins::IsValidPluginId(packId)) return false;
    auto registry = LoadRegistry();
    const bool known = registry.Remove(packId);
    DeleteTree(PacksDir() + L"\\" + Widen(packId));
    return known && SaveRegistry(registry);
}
std::vector<packs::InstalledPack> PackImporter::Installed() {
    return LoadRegistry().List();
}
bool PackImporter::ExportCurrentTheme(const std::wstring& destDbpack,
                                      const std::string& themeId,
                                      const std::string& themeName,
                                      const std::string& themeJson) {
    if (!plugins::IsValidPluginId(themeId)) return false;
    const std::string preview =
        "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"640\" "
        "height=\"360\"><rect width=\"640\" height=\"360\" "
        "fill=\"#111827\"/><text x=\"320\" y=\"190\" font-size=\"32\" "
        "fill=\"#ffffff\" text-anchor=\"middle\">" +
        themeName + "</text></svg>\n";
    auto entryJson = [](const std::string& path, const std::string& data) {
        return "{\"path\":\"" + path + "\",\"sha256\":\"" +
               Sha256Hex(reinterpret_cast<const unsigned char*>(data.data()),
                         data.size()) +
               "\",\"bytes\":" + std::to_string(data.size()) + "}";
    };
    const std::string manifest =
        "{\"id\":\"" + themeId + "\",\"name\":\"" + themeName +
        "\",\"version\":\"1.0.0\",\"author\":\"DeskBrain\",\"type\":\"theme\","
        "\"minDeskBrain\":\"0.6.0\",\"description\":\"导出的当前主题\","
        "\"preview\":\"preview.svg\",\"permissions\":[],\"contents\":[" +
        entryJson("preview.svg", preview) + "," +
        entryJson("theme.json", themeJson) + "],\"signature\":\"\"}";
    // Stored zip writer: local headers, central directory, EOCD.
    std::vector<unsigned char> out;
    struct Central { std::string name; std::uint32_t crc, size, offset; };
    std::vector<Central> centrals;
    auto append = [&](const void* data, size_t size) {
        const auto* bytes = static_cast<const unsigned char*>(data);
        out.insert(out.end(), bytes, bytes + size);
    };
    auto append16 = [&](std::uint16_t v) { append(&v, 2); };
    auto append32 = [&](std::uint32_t v) { append(&v, 4); };
    const std::pair<std::string, std::string> files[] = {
        {"pack.json", manifest}, {"preview.svg", preview},
        {"theme.json", themeJson}};
    for (const auto& [name, data] : files) {
        Central central{name,
                        Crc32(reinterpret_cast<const unsigned char*>(data.data()),
                              data.size()),
                        static_cast<std::uint32_t>(data.size()),
                        static_cast<std::uint32_t>(out.size())};
        append32(0x04034b50u); append16(20); append16(0x0800); // UTF-8 flag
        append16(0); append16(0); append16(0x21); // stored, 1980-01-01
        append32(central.crc); append32(central.size); append32(central.size);
        append16(static_cast<std::uint16_t>(name.size())); append16(0);
        append(name.data(), name.size());
        append(data.data(), data.size());
        centrals.push_back(central);
    }
    const std::uint32_t centralAt = static_cast<std::uint32_t>(out.size());
    for (const auto& central : centrals) {
        append32(0x02014b50u); append16(20); append16(20); append16(0x0800);
        append16(0); append16(0); append16(0x21);
        append32(central.crc); append32(central.size); append32(central.size);
        append16(static_cast<std::uint16_t>(central.name.size()));
        append16(0); append16(0); append16(0); append16(0);
        append32(0644u << 16); append32(central.offset);
        append(central.name.data(), central.name.size());
    }
    append32(0x06054b50u); append16(0); append16(0);
    append16(static_cast<std::uint16_t>(centrals.size()));
    append16(static_cast<std::uint16_t>(centrals.size()));
    append32(static_cast<std::uint32_t>(out.size()) - centralAt);
    append32(centralAt); append16(0);
    return WriteFileBytes(destDbpack, out);
}
std::wstring PickPackFile(void* ownerHwnd) {
    wchar_t buffer[MAX_PATH]{};
    OPENFILENAMEW dialog{};
    dialog.lStructSize = sizeof(dialog);
    dialog.hwndOwner = static_cast<HWND>(ownerHwnd);
    dialog.lpstrFilter = L"DeskBrain 资源包 (*.dbpack)\0*.dbpack\0所有文件\0*.*\0";
    dialog.lpstrFile = buffer;
    dialog.nMaxFile = MAX_PATH;
    dialog.Flags = OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST;
    return GetOpenFileNameW(&dialog) ? std::wstring(buffer) : std::wstring{};
}
void EnablePackDrop(void* hwnd) {
    DragAcceptFiles(static_cast<HWND>(hwnd), TRUE);
}
std::vector<std::wstring> DroppedPackPaths(void* hDrop) {
    std::vector<std::wstring> paths;
    HDROP drop = static_cast<HDROP>(hDrop);
    const UINT count = DragQueryFileW(drop, 0xFFFFFFFF, nullptr, 0);
    for (UINT i = 0; i < count; ++i) {
        wchar_t buffer[MAX_PATH]{};
        if (!DragQueryFileW(drop, i, buffer, MAX_PATH)) continue;
        std::wstring path = buffer;
        if (path.size() > 7 &&
            _wcsicmp(path.c_str() + path.size() - 7, L".dbpack") == 0)
            paths.push_back(path);
    }
    DragFinish(drop);
    return paths;
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
PackImportReport PackImporter::Inspect(const std::wstring&) { return {}; }
PackImportReport PackImporter::Install(const std::wstring&, bool) { return {}; }
bool PackImporter::Uninstall(const std::string&) { return false; }
std::vector<packs::InstalledPack> PackImporter::Installed() { return {}; }
bool PackImporter::ExportCurrentTheme(const std::wstring&, const std::string&,
                                      const std::string&, const std::string&) { return false; }
std::wstring PickPackFile(void*) { return {}; }
void EnablePackDrop(void*) {}
std::vector<std::wstring> DroppedPackPaths(void*) { return {}; }
} // namespace deskbrain::platform::windows
#endif // _WIN32
