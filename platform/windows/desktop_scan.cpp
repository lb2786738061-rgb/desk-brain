#include "shell.h"
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <shlobj.h>
#include <algorithm>
#include <string>
namespace deskbrain::platform::windows {
namespace {
std::wstring Widen(const std::string& utf8) {
    const int size = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, nullptr, 0);
    if (size <= 0) return {};
    std::wstring wide(static_cast<size_t>(size), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), -1, wide.data(), size);
    wide.pop_back();
    return wide;
}
std::string Narrow(const std::wstring& wide) {
    const int size = WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, nullptr,
                                         0, nullptr, nullptr);
    if (size <= 0) return {};
    std::string utf8(static_cast<size_t>(size), '\0');
    WideCharToMultiByte(CP_UTF8, 0, wide.c_str(), -1, utf8.data(), size,
                        nullptr, nullptr);
    utf8.pop_back();
    return utf8;
}
std::wstring KnownFolder(REFKNOWNFOLDERID id) {
    PWSTR raw = nullptr;
    std::wstring path;
    if (SUCCEEDED(SHGetKnownFolderPath(id, 0, nullptr, &raw)) && raw)
        path = raw;
    if (raw) CoTaskMemFree(raw);
    return path;
}
void ScanFolder(const std::wstring& folder,
                std::vector<organizer::DesktopItem>& out) {
    if (folder.empty()) return;
    WIN32_FIND_DATAW data{};
    HANDLE find = FindFirstFileW((folder + L"\\*").c_str(), &data);
    if (find == INVALID_HANDLE_VALUE) return;
    do {
        const std::wstring name = data.cFileName;
        if (name == L"." || name == L".." || name == L"desktop.ini") continue;
        if (data.dwFileAttributes & FILE_ATTRIBUTE_HIDDEN) continue;
        organizer::DesktopItem item;
        item.name = Narrow(name);
        item.path = Narrow(folder + L"\\" + name);
        item.isDirectory = (data.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) != 0;
        // Shell namespace icons （此电脑/回收站/网络） do not live in these
        // folders, so they can never be scanned or moved; the name check in
        // core is a second line of defence.
        item.isSystemIcon = organizer::IsSystemIconName(item.name);
        item.sizeBytes = (static_cast<std::uint64_t>(data.nFileSizeHigh) << 32) |
                         data.nFileSizeLow;
        ULARGE_INTEGER ticks{};
        ticks.LowPart = data.ftLastWriteTime.dwLowDateTime;
        ticks.HighPart = data.ftLastWriteTime.dwHighDateTime;
        item.modifiedAt = static_cast<std::int64_t>(ticks.QuadPart / 10000000ULL -
                                                    11644473600ULL);
        out.push_back(item);
    } while (FindNextFileW(find, &data));
    FindClose(find);
}
bool EnsureParentDir(const std::wstring& filePath) {
    const std::size_t pos = filePath.find_last_of(L"\\/");
    if (pos == std::wstring::npos) return true;
    const std::wstring dir = filePath.substr(0, pos);
    // SHCreateDirectoryExW creates intermediate folders; ALREADY_EXISTS ok.
    const int rc = SHCreateDirectoryExW(nullptr, dir.c_str(), nullptr);
    return rc == ERROR_SUCCESS || rc == ERROR_ALREADY_EXISTS;
}
int ExecuteMoves(const std::vector<organizer::MoveStep>& moves) {
    int done = 0;
    for (const organizer::MoveStep& step : moves) {
        const std::wstring from = Widen(step.from);
        const std::wstring to = Widen(step.to);
        if (!EnsureParentDir(to)) continue;
        // No MOVEFILE_REPLACE_EXISTING: a conflict that appeared after the
        // preview fails that step instead of overwriting user data.
        if (MoveFileExW(from.c_str(), to.c_str(),
                        MOVEFILE_COPY_ALLOWED | MOVEFILE_WRITE_THROUGH))
            ++done;
    }
    return done;
}
} // namespace

std::vector<organizer::DesktopItem> ScanDesktop() {
    std::vector<organizer::DesktopItem> items;
    ScanFolder(KnownFolder(FOLDERID_Desktop), items);       // user desktop
    ScanFolder(KnownFolder(FOLDERID_PublicDesktop), items); // all-users
    return items;
}
std::vector<std::string> ScanFolderNames(const std::string& folderPath) {
    std::vector<organizer::DesktopItem> items;
    ScanFolder(Widen(folderPath), items);
    std::vector<std::string> names;
    for (const auto& item : items) names.push_back(item.name);
    return names;
}
int ExecutePlan(const organizer::OrganizePlan& plan,
                organizer::UndoRecord* undoOut) {
    // Caller contract: the user previewed this exact plan and confirmed.
    // Fill the undo record first so the host can persist it before moving.
    if (undoOut) *undoOut = organizer::MakeUndo(plan, 0);
    return ExecuteMoves(plan.moves);
}
int ExecuteUndo(const organizer::UndoRecord& undo) {
    return ExecuteMoves(undo.moves);
}
} // namespace deskbrain::platform::windows
#else
namespace deskbrain::platform::windows {
std::vector<organizer::DesktopItem> ScanDesktop() { return {}; }
std::vector<std::string> ScanFolderNames(const std::string&) { return {}; }
int ExecutePlan(const organizer::OrganizePlan&, organizer::UndoRecord*) { return 0; }
int ExecuteUndo(const organizer::UndoRecord&) { return 0; }
} // namespace deskbrain::platform::windows
#endif
