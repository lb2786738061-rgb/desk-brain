#include "deskbrain/widget_data.h"
#include <algorithm>
#include <cmath>
#include <cstdio>
namespace deskbrain::widget_data {
bool IsLeapYear(int year) {
    return year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
}
int DaysInMonth(int year, int month) {
    static const int kDays[] = {31,28,31,30,31,30,31,31,30,31,30,31};
    if (month < 1 || month > 12) return 0;
    return kDays[month - 1] + (month == 2 && IsLeapYear(year) ? 1 : 0);
}
int Weekday(int year, int month, int day) {
    // Days since 1970-01-01 (a Thursday) via civil-date arithmetic.
    int y = year - (month <= 2 ? 1 : 0);
    const int era = (y >= 0 ? y : y - 399) / 400;
    const unsigned yoe = static_cast<unsigned>(y - era * 400);
    const unsigned mp = static_cast<unsigned>((month + 9) % 12);
    const unsigned doy = (153 * mp + 2) / 5 + static_cast<unsigned>(day - 1);
    const unsigned doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
    const long long days = static_cast<long long>(era) * 146097 +
                           static_cast<long long>(doe) - 719468;
    long long weekday = (days + 4) % 7; // 1970-01-01 = Thursday (4)
    if (weekday < 0) weekday += 7;
    return static_cast<int>(weekday);
}
MonthGrid CalendarMonth(int year, int month) {
    return {Weekday(year, month, 1), DaysInMonth(year, month)};
}
bool WeatherIsStale(const WeatherSnapshot& s, std::int64_t now) {
    return s.fetchedAt <= 0 || now - s.fetchedAt > s.ttlSeconds;
}
std::int64_t WeatherAgeSeconds(const WeatherSnapshot& s, std::int64_t now) {
    return s.fetchedAt <= 0 ? -1 : std::max<std::int64_t>(0, now - s.fetchedAt);
}
std::vector<TodoItem> SortTodos(std::vector<TodoItem> items) {
    std::stable_sort(items.begin(), items.end(),
        [](const TodoItem& a, const TodoItem& b) {
            if (a.done != b.done) return !a.done;
            if (a.priority != b.priority) return a.priority > b.priority;
            const auto dueA = a.dueAt ? a.dueAt : INT64_MAX;
            const auto dueB = b.dueAt ? b.dueAt : INT64_MAX;
            return dueA < dueB;
        });
    return items;
}
double TodoCompletionRatio(const std::vector<TodoItem>& items) {
    if (items.empty()) return 1.0;
    const auto done = std::count_if(items.begin(), items.end(),
                                    [](const TodoItem& i) { return i.done; });
    return static_cast<double>(done) / static_cast<double>(items.size());
}
int TodoOverdueCount(const std::vector<TodoItem>& items, std::int64_t now) {
    return static_cast<int>(std::count_if(items.begin(), items.end(),
        [&](const TodoItem& i) { return !i.done && i.dueAt && i.dueAt < now; }));
}
CountdownBreakdown CountdownTo(std::int64_t target, std::int64_t now) {
    CountdownBreakdown out;
    std::int64_t rest = target - now;
    out.reached = rest <= 0;
    if (rest < 0) rest = 0;
    out.days = rest / 86400; rest %= 86400;
    out.hours = rest / 3600; rest %= 3600;
    out.minutes = rest / 60;
    out.seconds = rest % 60;
    return out;
}
double CountdownProgress(std::int64_t start, std::int64_t target,
                         std::int64_t now) {
    if (target <= start) return now >= target ? 1.0 : 0.0;
    const double ratio = static_cast<double>(now - start) /
                         static_cast<double>(target - start);
    return std::clamp(ratio, 0.0, 1.0);
}
double SmoothSample(double previous, double sample, double alpha) {
    const double a = std::clamp(alpha, 0.0, 1.0);
    return previous + a * (sample - previous);
}
void SampleWindow::Push(double value) {
    values.push_back(value);
    if (values.size() > capacity)
        values.erase(values.begin(),
                     values.begin() + static_cast<long>(values.size() - capacity));
}
double SampleWindow::Average() const {
    if (values.empty()) return 0;
    double sum = 0;
    for (const double v : values) sum += v;
    return sum / static_cast<double>(values.size());
}
double SampleWindow::Min() const {
    return values.empty() ? 0 : *std::min_element(values.begin(), values.end());
}
double SampleWindow::Max() const {
    return values.empty() ? 0 : *std::max_element(values.begin(), values.end());
}
std::string FormatBytes(std::uint64_t bytes) {
    static const char* kUnits[] = {"B", "KB", "MB", "GB", "TB"};
    double value = static_cast<double>(bytes);
    int unit = 0;
    while (value >= 1024 && unit < 4) { value /= 1024; ++unit; }
    char buffer[32];
    if (unit == 0) std::snprintf(buffer, sizeof(buffer), "%llu B",
                                 static_cast<unsigned long long>(bytes));
    else std::snprintf(buffer, sizeof(buffer), "%.1f %s", value, kUnits[unit]);
    return buffer;
}
double PercentUsed(std::uint64_t used, std::uint64_t total) {
    if (!total) return 0;
    return std::clamp(100.0 * static_cast<double>(used) /
                          static_cast<double>(total), 0.0, 100.0);
}
double MusicProgressRatio(const MusicSession& s) {
    if (s.durationSeconds <= 0) return 0;
    return std::clamp(s.positionSeconds / s.durationSeconds, 0.0, 1.0);
}
MusicSession AdvanceMusic(MusicSession s, double elapsedSeconds) {
    if (s.state != PlaybackState::Playing || elapsedSeconds <= 0) return s;
    s.positionSeconds += elapsedSeconds;
    if (s.durationSeconds > 0 && s.positionSeconds >= s.durationSeconds) {
        s.positionSeconds = s.durationSeconds;
        s.state = PlaybackState::Stopped;
    }
    return s;
}
} // namespace deskbrain::widget_data
