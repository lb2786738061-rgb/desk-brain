#include "deskbrain/desktop_organizer.h"
#include "test_framework.h"
using namespace deskbrain::organizer;
static DesktopItem Item(const char* name, const char* path) {
    DesktopItem item; item.name = name; item.path = path; return item;
}
int main() {
    // Extension parsing.
    CHECK(ExtensionOf("报告.DOCX") == "docx");
    CHECK(ExtensionOf("archive.tar.gz") == "gz");
    CHECK(ExtensionOf(".gitignore").empty());
    CHECK(ExtensionOf("noext").empty());
    CHECK(ExtensionOf("trailing.").empty());

    // Built-in classification across every category.
    CHECK(Classify(Item("报告.docx", "d")) == Category::Documents);
    CHECK(Classify(Item("a.pdf", "d")) == Category::Documents);
    CHECK(Classify(Item("photo.JPG", "d")) == Category::Images);
    CHECK(Classify(Item("clip.mp4", "d")) == Category::Videos);
    CHECK(Classify(Item("song.flac", "d")) == Category::Audio);
    CHECK(Classify(Item("pack.7z", "d")) == Category::Archives);
    CHECK(Classify(Item("setup.exe", "d")) == Category::Programs);
    CHECK(Classify(Item("微信.lnk", "d")) == Category::Shortcuts);
    CHECK(Classify(Item("mystery.xyz", "d")) == Category::Other);
    DesktopItem folder = Item("项目", "d"); folder.isDirectory = true;
    CHECK(Classify(folder) == Category::Folders);
    CHECK(CategoryLabel(Category::Documents) == "文档");
    CHECK(ParseCategory("images") == Category::Images);
    CHECK(!ParseCategory("bogus"));

    // System icons are never organizable, by flag or known label.
    DesktopItem bin = Item("回收站", "shell:bin");
    CHECK(!IsOrganizable(bin));
    DesktopItem pc = Item("This PC", "shell:pc"); pc.isSystemIcon = true;
    CHECK(!IsOrganizable(pc));
    CHECK(Classify(bin) == Category::Other);
    CHECK(IsOrganizable(Item("报告.docx", "d")));

    // Custom rules beat built-ins, higher priority first.
    std::vector<Rule> rules = {
        {"r1", MatchKind::NameContains, "发票", Category::Documents, 10},
        {"r2", MatchKind::Extension, "png", Category::Documents, 5},
        {"r3", MatchKind::Wildcard, "IMG_*.jpg", Category::Other, 20},
        {"r4", MatchKind::NamePrefix, "tmp-", Category::Other, 1},
    };
    CHECK(Classify(Item("发票扫描.png", "d"), rules) == Category::Documents);
    CHECK(Classify(Item("IMG_2026.jpg", "d"), rules) == Category::Other);
    CHECK(Classify(Item("tmp-notes.txt", "d"), rules) == Category::Other);
    CHECK(Classify(Item("普通.png", "d"), rules) == Category::Documents);
    CHECK(Classify(Item("普通.jpg", "d"), rules) == Category::Images);
    CHECK(RuleMatches(rules[2], Item("img_1.JPG", "d")));
    CHECK(!RuleMatches(rules[2], Item("IMG_1.png", "d")));

    // Sorting modes with name tie-break.
    auto a = Item("b.txt", "1"); a.modifiedAt = 10; a.sizeBytes = 5;
    auto b = Item("A.txt", "2"); b.modifiedAt = 30; b.sizeBytes = 1;
    auto c = Item("c.md", "3"); c.modifiedAt = 20; c.sizeBytes = 9;
    CHECK(SortItems({a, b, c}, SortMode::Name)[0].name == "A.txt");
    CHECK(SortItems({a, b, c}, SortMode::ModifiedDesc)[0].name == "A.txt");
    CHECK(SortItems({a, b, c}, SortMode::SizeDesc)[0].name == "c.md");
    CHECK(SortItems({a, b, c}, SortMode::Type)[0].name == "c.md");
    CHECK(ParseSortMode("modified") == SortMode::ModifiedDesc);

    // Opacity clamp + default fences fit the work area.
    CHECK(ClampOpacity(0.05) == 0.2 && ClampOpacity(2) == 1.0);
    auto fences = DefaultFences({0, 0, 1920, 1040});
    CHECK(fences.size() == 4); // 5th would overflow 1040px height
    CHECK(fences[0].title == "文档" && fences[0].rect.x == 24);
    CHECK(DefaultFences({0, 0, 1920, 1600}).size() == 5);

    // Conflict renaming is deterministic and case-insensitive.
    CHECK(ResolveConflictName("报告.docx", {}) == "报告.docx");
    CHECK(ResolveConflictName("报告.docx", {"报告.DOCX"}) == "报告 (2).docx");
    CHECK(ResolveConflictName("报告.docx", {"报告.docx", "报告 (2).docx"}) ==
          "报告 (3).docx");
    CHECK(ResolveConflictName("LICENSE", {"license"}) == "LICENSE (2)");

    // Plan: moves only, system icons + in-place + no-fence skipped,
    // conflicts against existing and in-plan names renamed.
    Fence docs; docs.id = "f-docs"; docs.category = Category::Documents;
    docs.folderPath = "C:\\Users\\brain\\Desktop\\文档";
    Fence imgs; imgs.id = "f-imgs"; imgs.category = Category::Images;
    imgs.folderPath = "C:\\Users\\brain\\Desktop\\图片";
    std::vector<DesktopItem> items = {
        Item("报告.docx", "C:\\Users\\brain\\Desktop\\报告.docx"),
        Item("报告.docx", "C:\\Users\\brain\\Desktop\\报告副本\\报告.docx"),
        Item("已整理.pdf", "C:\\Users\\brain\\Desktop\\文档\\已整理.pdf"),
        Item("photo.png", "C:\\Users\\brain\\Desktop\\photo.png"),
        Item("song.mp3", "C:\\Users\\brain\\Desktop\\song.mp3"), // no audio fence
        Item("回收站", "shell:bin"),
    };
    auto plan = PlanOrganize(items, {docs, imgs}, {}, {"报告.docx"});
    CHECK(plan.moves.size() == 3);
    CHECK(plan.skipped.size() == 3);
    CHECK(plan.moves[0].to == "C:\\Users\\brain\\Desktop\\文档\\报告 (2).docx");
    CHECK(plan.moves[1].to == "C:\\Users\\brain\\Desktop\\文档\\报告 (3).docx");
    CHECK(plan.moves[2].fenceId == "f-imgs");
    // Planning is pure: same input, same plan, nothing executed.
    auto again = PlanOrganize(items, {docs, imgs}, {}, {"报告.docx"});
    CHECK(again.moves.size() == plan.moves.size() &&
          again.moves[0].to == plan.moves[0].to);

    // Undo record reverses the plan and round-trips through JSON.
    UndoRecord undo = MakeUndo(plan, 1700000000);
    CHECK(undo.moves.size() == 3);
    CHECK(undo.moves[0].from == plan.moves[2].to);
    CHECK(undo.moves[0].to == plan.moves[2].from);
    auto parsedUndo = ParseUndo(SerializeUndo(undo));
    CHECK(parsedUndo && parsedUndo->createdAt == 1700000000);
    CHECK(parsedUndo && parsedUndo->moves.size() == 3 &&
          parsedUndo->moves[2].to == plan.moves[0].from);
    CHECK(!ParseUndo("{}"));

    // Snapshot round-trip: fences (incl. items/opacity/collapsed) + rules.
    Snapshot snapshot;
    Fence fence = docs;
    fence.title = "文档 \"重要\"";
    fence.rect = {24, 24, 320, 240};
    fence.collapsed = true;
    fence.opacity = 0.6;
    fence.sort = SortMode::ModifiedDesc;
    fence.itemPaths = {"C:\\Desktop\\报告.docx", "C:\\Desktop\\a,b.txt"};
    snapshot.fences = {fence, imgs};
    snapshot.rules = rules;
    auto parsed = ParseSnapshot(SerializeSnapshot(snapshot));
    CHECK(parsed && parsed->fences.size() == 2 && parsed->rules.size() == 4);
    CHECK(parsed && parsed->fences[0].title == "文档 \"重要\"");
    CHECK(parsed && parsed->fences[0].collapsed);
    CHECK(parsed && parsed->fences[0].opacity > 0.59 &&
          parsed->fences[0].opacity < 0.61);
    CHECK(parsed && parsed->fences[0].sort == SortMode::ModifiedDesc);
    CHECK(parsed && parsed->fences[0].itemPaths.size() == 2 &&
          parsed->fences[0].itemPaths[1] == "C:\\Desktop\\a,b.txt");
    CHECK(parsed && parsed->rules[2].match == MatchKind::Wildcard &&
          parsed->rules[2].priority == 20);
    CHECK(!ParseSnapshot("not json"));
    return dbtest::Report("desktop_organizer");
}
