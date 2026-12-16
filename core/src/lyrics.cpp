#include "deskbrain/lyrics.h"
#include <algorithm>
#include <cctype>
#include <cmath>
namespace deskbrain::lyrics {
namespace {
std::string Trim(const std::string& s) {
    std::size_t begin = 0, end = s.size();
    while (begin < end && std::isspace(static_cast<unsigned char>(s[begin]))) ++begin;
    while (end > begin && std::isspace(static_cast<unsigned char>(s[end - 1]))) --end;
    return s.substr(begin, end - begin);
}
// "mm:ss", "mm:ss.xx", "mm:ss.xxx" (also h:mm:ss from some editors).
bool ParseTimestamp(const std::string& tag, double& seconds) {
    const auto colon = tag.find(':');
    if (colon == std::string::npos || colon == 0) return false;
    for (std::size_t i = 0; i < colon; ++i)
        if (!std::isdigit(static_cast<unsigned char>(tag[i]))) return false;
    const std::string rest = tag.substr(colon + 1);
    if (rest.empty() ||
        !std::isdigit(static_cast<unsigned char>(rest.front())))
        return false;
    try {
        std::size_t used = 0;
        const double minutes = std::stod(tag.substr(0, colon));
        const double secs = std::stod(rest, &used);
        if (used != rest.size() || secs < 0 || secs >= 60) return false;
        seconds = minutes * 60 + secs;
        return true;
    } catch (...) {
        return false;
    }
}
// Split enhanced-LRC word tags <mm:ss.xx>word out of the line text.
void ExtractWords(Line& line, const std::string& raw) {
    std::string plain;
    std::size_t i = 0;
    while (i < raw.size()) {
        if (raw[i] == '<') {
            const auto close = raw.find('>', i);
            double at = 0;
            if (close != std::string::npos &&
                ParseTimestamp(raw.substr(i + 1, close - i - 1), at)) {
                const auto nextTag = raw.find('<', close + 1);
                const std::string word = raw.substr(
                    close + 1,
                    (nextTag == std::string::npos ? raw.size() : nextTag) -
                        close - 1);
                line.words.push_back({at, word});
                plain += word;
                i = close + 1 + word.size();
                continue;
            }
        }
        plain += raw[i++];
    }
    line.text = Trim(plain);
    for (auto& word : line.words) word.text = Trim(word.text);
    line.words.erase(std::remove_if(line.words.begin(), line.words.end(),
                                    [](const Word& w) { return w.text.empty(); }),
                     line.words.end());
}
} // namespace

Document ParseLrc(const std::string& text) {
    Document doc;
    std::vector<Line> pending; // raw tag times; offset applied at the end
    std::size_t start = 0;
    while (start <= text.size()) {
        const auto newline = text.find('\n', start);
        std::string row = Trim(text.substr(
            start, (newline == std::string::npos ? text.size() : newline) - start));
        start = newline == std::string::npos ? text.size() + 1 : newline + 1;
        if (row.empty() || row.front() != '[') continue;
        std::vector<double> times;
        std::size_t pos = 0;
        while (pos < row.size() && row[pos] == '[') {
            const auto close = row.find(']', pos);
            if (close == std::string::npos) break;
            const std::string tag = row.substr(pos + 1, close - pos - 1);
            double at = 0;
            if (ParseTimestamp(tag, at)) {
                times.push_back(at);
            } else if (const auto colon = tag.find(':');
                       colon != std::string::npos) {
                const std::string key = tag.substr(0, colon);
                const std::string value = Trim(tag.substr(colon + 1));
                if (key == "ti") doc.title = value;
                else if (key == "ar") doc.artist = value;
                else if (key == "al") doc.album = value;
                else if (key == "by") doc.by = value;
                else if (key == "offset") {
                    try { doc.offsetSeconds = std::stod(value) / 1000.0; }
                    catch (...) { doc.offsetSeconds = 0; }
                } // length/re/ve/...: recognised shape, ignored
            }
            pos = close + 1;
        }
        if (times.empty()) continue;
        const std::string body = row.substr(pos);
        for (const double at : times) {
            Line line;
            line.timeSeconds = at;
            ExtractWords(line, body);
            pending.push_back(std::move(line));
        }
    }
    for (auto& line : pending) {
        line.timeSeconds = std::max(0.0, line.timeSeconds - doc.offsetSeconds);
        for (auto& word : line.words)
            word.timeSeconds = std::max(0.0, word.timeSeconds - doc.offsetSeconds);
    }
    std::stable_sort(pending.begin(), pending.end(),
                     [](const Line& a, const Line& b) {
                         return a.timeSeconds < b.timeSeconds;
                     });
    doc.lines = std::move(pending);
    return doc;
}

std::optional<std::size_t> CurrentLineIndex(const Document& doc,
                                            double positionSeconds) {
    if (doc.lines.empty() || !std::isfinite(positionSeconds)) return std::nullopt;
    // First line starting after the position; current is the one before.
    const auto it = std::upper_bound(
        doc.lines.begin(), doc.lines.end(), positionSeconds,
        [](double value, const Line& line) { return value < line.timeSeconds; });
    if (it == doc.lines.begin()) return std::nullopt;
    return static_cast<std::size_t>(it - doc.lines.begin()) - 1;
}

Window WindowAt(const Document& doc, double positionSeconds,
                double durationSeconds) {
    Window window;
    const auto index = CurrentLineIndex(doc, positionSeconds);
    if (!index) {
        if (!doc.lines.empty()) window.next = doc.lines.front();
        return window;
    }
    window.current = doc.lines[*index];
    const double lineStart = window.current->timeSeconds;
    double lineEnd = 0;
    if (*index + 1 < doc.lines.size()) {
        window.next = doc.lines[*index + 1];
        lineEnd = window.next->timeSeconds;
    } else if (durationSeconds > lineStart) {
        lineEnd = durationSeconds;
    }
    if (lineEnd > lineStart)
        window.lineProgress = std::clamp(
            (positionSeconds - lineStart) / (lineEnd - lineStart), 0.0, 1.0);
    return window;
}

std::size_t PairTranslation(Document& main, const Document& translation,
                            double toleranceSeconds) {
    std::size_t paired = 0;
    std::size_t cursor = 0; // translation lines are consumed in order
    for (auto& line : main.lines) {
        while (cursor < translation.lines.size() &&
               translation.lines[cursor].timeSeconds <
                   line.timeSeconds - toleranceSeconds)
            ++cursor;
        if (cursor < translation.lines.size() &&
            std::abs(translation.lines[cursor].timeSeconds - line.timeSeconds) <=
                toleranceSeconds) {
            line.translation = translation.lines[cursor].text;
            ++cursor;
            ++paired;
        }
    }
    return paired;
}
} // namespace deskbrain::lyrics
