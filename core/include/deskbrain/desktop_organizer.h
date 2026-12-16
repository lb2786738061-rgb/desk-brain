#pragma once
#include "deskbrain/display_layout.h"
#include <cstdint>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::organizer {
// Fences-style desktop organization (batch 5). Pure logic: the Windows
// host scans the desktop folders and executes moves; core classifies,
// plans and serializes. Safety rules baked in here and unit-tested:
// - Planning never moves anything: PlanOrganize only returns a plan the
//   user previews and confirms; every executed plan yields an undo record.
// - System icons (此电脑/回收站/网络 etc.) are never organized or moved.
// - Name conflicts rename deterministically ("报告 (2).docx"), never overwrite.

enum class Category {
    Documents, Images, Videos, Audio, Archives, Programs, Shortcuts,
    Folders, Other,
};
std::string ToString(Category category);          // stable id, e.g. "documents"
std::string CategoryLabel(Category category);     // zh label, e.g. "文档"
std::optional<Category> ParseCategory(const std::string& value);

struct DesktopItem {
    std::string name;        // file name with extension
    std::string path;        // full path (host format; core treats as opaque)
    bool isDirectory = false;
    bool isSystemIcon = false; // host-flagged shell namespace icons
    std::int64_t modifiedAt = 0;
    std::uint64_t sizeBytes = 0;
};
// Lowercase extension without the dot; "" for none / dotfiles / folders
// with a trailing dot. "报告.DOCX" -> "docx", ".gitignore" -> "".
std::string ExtensionOf(const std::string& fileName);
bool IsSystemIconName(const std::string& name); // known shell icon labels

enum class MatchKind { Extension, NameContains, NamePrefix, Wildcard };
// Wildcard is the regex placeholder: '*'/'?' glob matching until a host
// injects a real regex engine; patterns are validated, never executed.
struct Rule {
    std::string id;
    MatchKind match = MatchKind::Extension;
    std::string pattern; // extension ("pdf"), substring, prefix or glob
    Category category = Category::Other;
    int priority = 0;    // higher evaluated first; custom beats built-in
};
bool RuleMatches(const Rule& rule, const DesktopItem& item);
// Custom rules (priority desc) first, then built-in extension table.
// Directories -> Folders (unless a custom rule claims them); system
// icons classify as Other and are excluded by IsOrganizable.
Category Classify(const DesktopItem& item, const std::vector<Rule>& rules = {});
bool IsOrganizable(const DesktopItem& item);

enum class SortMode { Name, ModifiedDesc, SizeDesc, Type };
std::string ToString(SortMode mode);
std::optional<SortMode> ParseSortMode(const std::string& value);
std::vector<DesktopItem> SortItems(std::vector<DesktopItem> items, SortMode mode);

struct Fence {
    std::string id;
    std::string title;
    Category category = Category::Other;
    display::Rect rect{};        // desktop coordinates (design px)
    bool collapsed = false;      // title-bar only
    double opacity = 0.85;       // clamped to [0.2, 1] by ClampOpacity
    SortMode sort = SortMode::Name;
    std::string folderPath;      // backing folder for one-click organize
    std::vector<std::string> itemPaths; // members shown in the fence
};
double ClampOpacity(double opacity);
// Default fence set for a fresh desktop (文档/图片/程序/快捷方式/其他),
// laid out in a column; host scales/positions for the real monitor.
std::vector<Fence> DefaultFences(const display::Rect& workArea);

struct MoveStep {
    std::string from;
    std::string to;
    std::string fenceId;
};
struct OrganizePlan {
    std::vector<MoveStep> moves;
    std::vector<std::string> skipped; // paths: system icons, no fence, in place
};
// Build (never execute) the move plan: each organizable item goes to the
// fence of its category's folderPath. `existingNames` are file names
// already present in target folders (host-scanned); conflicts rename to
// "name (2).ext", "name (3).ext", ... Items already inside their target
// folder and system icons are skipped, not moved.
OrganizePlan PlanOrganize(const std::vector<DesktopItem>& items,
                          const std::vector<Fence>& fences,
                          const std::vector<Rule>& rules,
                          const std::vector<std::string>& existingNames);
// Deterministic conflict-free name given taken names (case-insensitive).
std::string ResolveConflictName(const std::string& fileName,
                                const std::vector<std::string>& takenNames);

struct UndoRecord {
    std::vector<MoveStep> moves; // reverse moves, in execution order
    std::int64_t createdAt = 0;
};
UndoRecord MakeUndo(const OrganizePlan& plan, std::int64_t now);
std::string SerializeUndo(const UndoRecord& record);
std::optional<UndoRecord> ParseUndo(const std::string& json);

// Layout snapshot/restore: fences + rules as versioned JSON.
struct Snapshot {
    std::vector<Fence> fences;
    std::vector<Rule> rules;
};
std::string SerializeSnapshot(const Snapshot& snapshot);
std::optional<Snapshot> ParseSnapshot(const std::string& json);
} // namespace deskbrain::organizer
