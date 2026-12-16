#pragma once
#include <cstddef>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::lyrics {
// LRC lyrics model (batch 7). Pure parsing + lookup: the host supplies
// .lrc text (local file or a pack), core decides which line is current.
// No lyrics are fetched from any platform API.

// One word of an enhanced-LRC line (<mm:ss.xx>word). Placeholder-grade:
// parsed and exposed so a karaoke renderer can light words up, but the
// media center only needs line-level timing today.
struct Word {
    double timeSeconds = 0;
    std::string text;
};
struct Line {
    double timeSeconds = 0; // effective time, offset already applied
    std::string text;       // word tags stripped
    std::string translation; // filled by PairTranslation, may stay empty
    std::vector<Word> words;
};
struct Document {
    std::string title;  // [ti:]
    std::string artist; // [ar:]
    std::string album;  // [al:]
    std::string by;     // [by:]
    // [offset:] in seconds. Positive offset shifts lyrics earlier
    // (effective = tag time - offset), the common player convention.
    double offsetSeconds = 0;
    std::vector<Line> lines; // sorted by timeSeconds, stable for ties
    bool Empty() const { return lines.empty(); }
};

// Parse LRC text: [mm:ss], [mm:ss.xx], [mm:ss.xxx] time tags, several
// tags on one line (chorus repeats), metadata tags, [offset:+/-ms],
// enhanced word tags. Lines without a time tag are ignored; a timed
// line with empty text is kept (instrumental break marker).
Document ParseLrc(const std::string& text);

// Index of the line current at `positionSeconds` (last line whose time
// is <= position), via binary search. nullopt before the first line.
std::optional<std::size_t> CurrentLineIndex(const Document& doc,
                                            double positionSeconds);

struct Window {
    std::optional<Line> current;
    std::optional<Line> next; // preview of the upcoming line
    // How far through the current line we are, 0..1. Measured against
    // the next line's start, or `durationSeconds` for the last line;
    // 0 when neither is known.
    double lineProgress = 0;
};
Window WindowAt(const Document& doc, double positionSeconds,
                double durationSeconds = 0);

// Attach translations from a second document: each main line takes the
// nearest translation line within `toleranceSeconds` (one-to-one, in
// order). Returns how many lines got a translation. Placeholder pairing
// for the common "same timestamps" translation files.
std::size_t PairTranslation(Document& main, const Document& translation,
                            double toleranceSeconds = 0.5);
} // namespace deskbrain::lyrics
