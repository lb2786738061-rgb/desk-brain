#include "deskbrain/pack_manager.h"
#include "test_framework.h"
using namespace deskbrain::packs;
using deskbrain::plugins::Permission;
using deskbrain::plugins::Version;
static std::string Hash(char c) { return std::string(64, c); }
static PackManifest Good() {
    PackManifest m;
    m.id = "com.deskbrain.carbon-lime";
    m.name = "碳黑青柠主题";
    m.version = "1.0.0";
    m.author = "DeskBrain";
    m.type = PackType::Theme;
    m.minDeskBrain = "0.6.0";
    m.preview = "preview.svg";
    m.contents = {{"theme.json", Hash('a'), 100, false},
                  {"preview.svg", Hash('b'), 200, false}};
    return m;
}
int main() {
    const Version host{0, 6, 0};
    // Type round-trip.
    CHECK(ParsePackType("widget-skin") == PackType::WidgetSkin);
    CHECK(ParsePackType("bundle") == PackType::Bundle);
    CHECK(!ParsePackType("exe"));
    CHECK(ToString(PackType::Dynamic) == "dynamic");
    CHECK(PackTypeLabel(PackType::Bundle) == "综合包");

    // Path safety: the zip-slip battery.
    CHECK(IsSafeContentPath("theme.json"));
    CHECK(IsSafeContentPath("wallpapers/aurora-01.svg"));
    CHECK(!IsSafeContentPath("../evil.txt"));
    CHECK(!IsSafeContentPath("a/../../evil.txt"));
    CHECK(!IsSafeContentPath("/etc/passwd"));
    CHECK(!IsSafeContentPath("\\windows\\system32\\evil.dll"));
    CHECK(!IsSafeContentPath("C:/evil.txt"));
    CHECK(!IsSafeContentPath("C:\\evil.txt"));
    CHECK(!IsSafeContentPath("a\\b.txt"));
    CHECK(!IsSafeContentPath("a//b.txt"));
    CHECK(!IsSafeContentPath("./a.txt"));
    CHECK(!IsSafeContentPath("a/./b.txt"));
    CHECK(!IsSafeContentPath(""));
    CHECK(!IsSafeContentPath("a/b/"));
    CHECK(IsSha256Hex(Hash('f')));
    CHECK(!IsSha256Hex(Hash('g')));
    CHECK(!IsSha256Hex("abc"));

    // Manifest validation.
    CHECK(ValidateManifest(Good(), host).empty());
    auto bad = Good(); bad.id = "Not A Domain";
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.version = "1.0";
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.minDeskBrain = "9.0.0";
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.contents.push_back({"../evil", Hash('c'), 1, false});
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.contents.push_back({"link", Hash('c'), 1, true});
    CHECK(!ValidateManifest(bad, host).empty()); // symlink refused
    bad = Good(); bad.contents.push_back({"pack.json", Hash('c'), 1, false});
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.contents.push_back({"theme.json", Hash('c'), 1, false});
    CHECK(!ValidateManifest(bad, host).empty()); // duplicate
    bad = Good(); bad.contents[0].sha256 = "xyz";
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.preview = "missing.png";
    CHECK(!ValidateManifest(bad, host).empty());
    bad = Good(); bad.permissions = {Permission::Network};
    CHECK(!ValidateManifest(bad, host).empty()); // theme may not declare
    bad.type = PackType::Bundle;
    CHECK(ValidateManifest(bad, host).empty());  // bundle may
    Limits tight; tight.maxFiles = 1;
    CHECK(!ValidateManifest(Good(), host, tight).empty());
    tight = Limits{}; tight.maxFileBytes = 50;
    CHECK(!ValidateManifest(Good(), host, tight).empty());
    tight = Limits{}; tight.maxTotalBytes = 250;
    CHECK(!ValidateManifest(Good(), host, tight).empty());

    // Hash plan + verification.
    const auto plan = BuildHashPlan(Good());
    CHECK(plan.size() == 2 && plan[0].path == "preview.svg");
    CHECK(VerifyHashes(Good(), {{"theme.json", Hash('a')},
                                {"preview.svg", Hash('b')}}).empty());
    CHECK(!VerifyHashes(Good(), {{"theme.json", Hash('a')}}).empty());
    CHECK(!VerifyHashes(Good(), {{"theme.json", Hash('d')},
                                 {"preview.svg", Hash('b')}}).empty());
    CHECK(!VerifyHashes(Good(), {{"theme.json", Hash('a')},
                                 {"preview.svg", Hash('b')},
                                 {"extra.txt", Hash('e')}}).empty());
    CHECK(VerifyHashes(Good(), {{"pack.json", Hash('e')},
                                {"theme.json", Hash('a')},
                                {"preview.svg", Hash('b')}}).empty());

    // Install decisions.
    const auto installed = ToInstalled(Good(), 1700000000);
    CHECK(installed.totalBytes == 300);
    CHECK(DecideInstall(Good(), std::nullopt).action ==
          InstallAction::FreshInstall);
    auto newer = Good(); newer.version = "1.1.0";
    CHECK(DecideInstall(newer, installed).action == InstallAction::Upgrade);
    CHECK(DecideInstall(Good(), installed).action ==
          InstallAction::ReinstallSameVersion);
    auto tampered = Good(); tampered.contents[0].sha256 = Hash('d');
    const auto conflict = DecideInstall(tampered, installed);
    CHECK(conflict.action == InstallAction::ConflictSameVersion);
    CHECK(!conflict.MayProceed());
    auto older = Good(); older.version = "0.9.0";
    CHECK(DecideInstall(older, installed).action ==
          InstallAction::BlockedDowngrade);
    CHECK(DecideInstall(older, installed, true).action ==
          InstallAction::Downgrade);
    CHECK(ContentDigest(Good()) == ContentDigest(Good()));
    CHECK(ContentDigest(Good()) != ContentDigest(tampered));

    // Registry round-trip.
    InstalledRegistry registry;
    registry.Add(installed);
    auto other = installed;
    other.id = "com.deskbrain.aurora-walls";
    other.name = "极光壁纸包 \"精选\"";
    other.type = PackType::Wallpaper;
    registry.Add(other);
    CHECK(registry.Size() == 2);
    const auto parsed = InstalledRegistry::Parse(registry.Serialize());
    CHECK(parsed.has_value() && parsed->Size() == 2);
    CHECK(parsed->Find("com.deskbrain.carbon-lime")->totalBytes == 300);
    CHECK(parsed->Find("com.deskbrain.aurora-walls")->name ==
          "极光壁纸包 \"精选\"");
    CHECK(parsed->List()[0].id < parsed->List()[1].id);
    auto mutableRegistry = *parsed;
    CHECK(mutableRegistry.Remove("com.deskbrain.carbon-lime"));
    CHECK(!mutableRegistry.Remove("com.deskbrain.carbon-lime"));
    CHECK(!InstalledRegistry::Parse("not json").has_value());
    CHECK(InstalledRegistry::Parse("{\"version\":1,\"packs\":[]}")->Size() == 0);

    // Store search / filter / sort (sample data).
    StoreEntry theme; theme.id = "a"; theme.name = "Carbon Lime";
    theme.author = "DeskBrain"; theme.type = PackType::Theme;
    theme.category = "深色"; theme.tags = {"碳黑", "青柠"};
    theme.rating = 4.8; theme.downloads = 100; theme.sizeBytes = 500;
    theme.featured = true;
    StoreEntry walls; walls.id = "b"; walls.name = "极光壁纸";
    walls.author = "brain"; walls.type = PackType::Wallpaper;
    walls.category = "自然"; walls.tags = {"极光", "aurora"};
    walls.rating = 4.9; walls.downloads = 50; walls.sizeBytes = 9000;
    const std::vector<StoreEntry> store = {theme, walls};
    CHECK(SearchStore(store, "").size() == 2);
    CHECK(SearchStore(store, "AURORA").size() == 1);
    CHECK(SearchStore(store, "青柠").size() == 1);
    CHECK(SearchStore(store, "不存在").empty());
    CHECK(SearchStore(store, "", PackType::Theme).size() == 1);
    CHECK(SearchStore(store, "", std::nullopt, "自然").size() == 1);
    CHECK(SortStore(store, StoreSort::Featured)[0].id == "a");
    CHECK(SortStore(store, StoreSort::Rating)[0].id == "b");
    CHECK(SortStore(store, StoreSort::Downloads)[0].id == "a");
    CHECK(SortStore(store, StoreSort::Size)[0].id == "a");
    CHECK(SortStore(store, StoreSort::Name)[0].id == "a");
    return dbtest::Report("pack_manager");
}
