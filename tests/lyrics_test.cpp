#include "deskbrain/lyrics.h"
#include "test_framework.h"
#include <cmath>
using namespace deskbrain::lyrics;
static bool Near(double a, double b) { return std::abs(a - b) < 1e-9; }
int main() {
    const char* sample =
        "[ti:极光之夜]\n"
        "[ar:DeskBrain Radio]\n"
        "[al:桌面电台]\n"
        "[by:brain]\n"
        "[offset:+500]\n"
        "[00:05.00]城市的灯一盏盏熄灭\n"
        "[00:10.50]极光在窗外慢慢展开\n"
        "[00:16.000][00:48.00]副歌重复这一句\n"
        "[00:22]没有百分秒也可以\n"
        "这一行没有时间标签，会被忽略\n"
        "[00:28.25]\n"
        "[00:34.00]最后一行\n";
    const Document doc = ParseLrc(sample);
    CHECK(doc.title == "极光之夜" && doc.artist == "DeskBrain Radio");
    CHECK(doc.album == "桌面电台" && doc.by == "brain");
    CHECK(Near(doc.offsetSeconds, 0.5));
    // 7 timed lines (chorus counted twice), sorted, offset applied (-0.5s).
    CHECK(doc.lines.size() == 7);
    CHECK(Near(doc.lines[0].timeSeconds, 4.5));
    CHECK(doc.lines[0].text == "城市的灯一盏盏熄灭");
    CHECK(Near(doc.lines[1].timeSeconds, 10.0));
    CHECK(doc.lines[2].text == "副歌重复这一句" &&
          Near(doc.lines[2].timeSeconds, 15.5));
    CHECK(doc.lines[5].text == "最后一行" &&
          Near(doc.lines[5].timeSeconds, 33.5));
    CHECK(doc.lines[6].text == "副歌重复这一句" &&
          Near(doc.lines[6].timeSeconds, 47.5));
    CHECK(doc.lines[4].text.empty()); // instrumental break kept

    // Negative offset shifts later; unsorted input gets sorted.
    const Document shifted = ParseLrc(
        "[offset:-1000]\n[00:20.00]后\n[00:10.00]先\n");
    CHECK(shifted.lines.size() == 2);
    CHECK(shifted.lines[0].text == "先" && Near(shifted.lines[0].timeSeconds, 11));
    CHECK(Near(shifted.lines[1].timeSeconds, 21));

    // Malformed tags do not become lines.
    const Document junk = ParseLrc(
        "[xx:yy]\n[00:99.00]秒数非法\n[abc]无冒号\n[00:03.00]正常\n");
    CHECK(junk.lines.size() == 1 && junk.lines[0].text == "正常");
    CHECK(ParseLrc("").Empty());
    CHECK(ParseLrc("纯文本\n没有标签").Empty());

    // Enhanced word tags: words extracted, plain text reassembled.
    const Document karaoke = ParseLrc(
        "[00:05.00]<00:05.00>极<00:05.40>光<00:05.80>之夜\n");
    CHECK(karaoke.lines.size() == 1);
    CHECK(karaoke.lines[0].text == "极光之夜");
    CHECK(karaoke.lines[0].words.size() == 3);
    CHECK(karaoke.lines[0].words[1].text == "光" &&
          Near(karaoke.lines[0].words[1].timeSeconds, 5.4));

    // Current-line lookup (binary search boundaries).
    CHECK(!CurrentLineIndex(doc, 0));
    CHECK(!CurrentLineIndex(doc, 4.49));
    CHECK(CurrentLineIndex(doc, 4.5) == 0);
    CHECK(CurrentLineIndex(doc, 9.99) == 0);
    CHECK(CurrentLineIndex(doc, 10.0) == 1);
    CHECK(CurrentLineIndex(doc, 1000) == 6);
    CHECK(!CurrentLineIndex(Document{}, 10));

    // Window: current + next preview + intra-line progress.
    Window w = WindowAt(doc, 2.0);
    CHECK(!w.current && w.next && w.next->text == "城市的灯一盏盏熄灭");
    w = WindowAt(doc, 7.25); // halfway between 4.5 and 10.0
    CHECK(w.current && w.current->text == "城市的灯一盏盏熄灭");
    CHECK(w.next && w.next->text == "极光在窗外慢慢展开");
    CHECK(Near(w.lineProgress, 0.5));
    w = WindowAt(doc, 40.0, 60.0); // last-but-one line, next at 47.5
    CHECK(w.current && w.current->text == "最后一行");
    w = WindowAt(doc, 53.75, 60.0); // final line vs track duration
    CHECK(w.current && !w.next && Near(w.lineProgress, 0.5));
    w = WindowAt(doc, 53.75); // no duration known: progress unknown -> 0
    CHECK(w.lineProgress == 0);

    // Translation pairing by nearest timestamp, one-to-one in order.
    Document main = ParseLrc(
        "[00:05.00]hello\n[00:10.00]world\n[00:15.00]again\n");
    const Document translation = ParseLrc(
        "[00:05.20]你好\n[00:10.00]世界\n[00:30.00]太远了\n");
    CHECK(PairTranslation(main, translation) == 2);
    CHECK(main.lines[0].translation == "你好");
    CHECK(main.lines[1].translation == "世界");
    CHECK(main.lines[2].translation.empty());
    return dbtest::Report("lyrics");
}
