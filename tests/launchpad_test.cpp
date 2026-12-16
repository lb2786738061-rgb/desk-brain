#include "deskbrain/launchpad.h"
#include "test_framework.h"
using namespace deskbrain::launchpad;
int main() {
    std::vector<AppEntry> apps = {
        {"Visual Studio Code", "code.exe", "", 100, 50},
        {"VLC", "vlc.exe", "", 200, 5},
        {"WeChat", "wechat.exe", "wx", 300, 90},
        {"Windows Terminal", "wt.exe", "", 50, 10},
    };
    auto byPrefix = Search(apps, "vis");
    CHECK(!byPrefix.empty() && byPrefix[0].name == "Visual Studio Code");
    auto byInitials = Search(apps, "wx");
    CHECK(!byInitials.empty() && byInitials[0].name == "WeChat");
    auto byWord = Search(apps, "term");
    CHECK(!byWord.empty() && byWord[0].name == "Windows Terminal");
    auto bySubseq = Search(apps, "vsc");
    CHECK(!bySubseq.empty() && bySubseq[0].name == "Visual Studio Code");
    CHECK(Search(apps, "zzzz").empty());
    auto recent = Recent(apps, 2);
    CHECK(recent.size() == 2 && recent[0].name == "WeChat" && recent[1].name == "VLC");
    CHECK(InitialsFor("Visual Studio Code") == "vsc");
    return dbtest::Report("launchpad");
}
