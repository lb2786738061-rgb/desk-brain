#include "deskbrain/widget_data.h"
#include "test_framework.h"
#include <cmath>
using namespace deskbrain::widget_data;
static bool Near(double a, double b) { return std::fabs(a - b) < 1e-9; }
int main() {
    CHECK(IsLeapYear(2024) && !IsLeapYear(2026) && !IsLeapYear(1900));
    CHECK(DaysInMonth(2024, 2) == 29 && DaysInMonth(2026, 2) == 28);
    CHECK(DaysInMonth(2026, 13) == 0);
    CHECK(Weekday(1970, 1, 1) == 4);   // Thursday
    CHECK(Weekday(2026, 12, 16) == 3); // Wednesday
    CHECK(CalendarMonth(2026, 12).days == 31);
    NullLunarProvider lunar;
    CHECK(!lunar.FromSolar(2026, 12, 16).available);

    WeatherSnapshot weather{18, "晴", 1000, 1800};
    CHECK(!WeatherIsStale(weather, 2000));
    CHECK(WeatherIsStale(weather, 3000));
    CHECK(WeatherAgeSeconds(weather, 1600) == 600);
    CHECK(WeatherIsStale({}, 0));

    std::vector<TodoItem> todos = {
        {"1", "done", true, 9, 0}, {"2", "low", false, 1, 0},
        {"3", "urgent", false, 5, 500}, {"4", "later", false, 5, 900}};
    const auto sorted = SortTodos(todos);
    CHECK(sorted[0].id == "3" && sorted[1].id == "4" && sorted[3].id == "1");
    CHECK(Near(TodoCompletionRatio(todos), 0.25));
    CHECK(TodoOverdueCount(todos, 600) == 1);

    const auto countdown = CountdownTo(90061, 0);
    CHECK(!countdown.reached && countdown.days == 1 && countdown.hours == 1 &&
          countdown.minutes == 1 && countdown.seconds == 1);
    CHECK(CountdownTo(100, 100).reached);
    CHECK(Near(CountdownProgress(0, 200, 50), 0.25));
    CHECK(Near(CountdownProgress(0, 200, 999), 1.0));

    CHECK(Near(SmoothSample(0, 100, 0.5), 50));
    CHECK(Near(SmoothSample(10, 100, 5), 100)); // alpha clamped
    SampleWindow window; window.capacity = 3;
    for (double v : {1, 2, 3, 4}) window.Push(v);
    CHECK(window.values.size() == 3 && Near(window.Average(), 3));
    CHECK(FormatBytes(512) == "512 B");
    CHECK(FormatBytes(1536) == "1.5 KB");
    CHECK(Near(PercentUsed(1, 4), 25));
    CHECK(Near(PercentUsed(9, 4), 100));

    MusicSession music{"Song", "Artist", PlaybackState::Playing, 10, 60};
    CHECK(Near(MusicProgressRatio(music), 10.0 / 60.0));
    CHECK(Near(AdvanceMusic(music, 5).positionSeconds, 15));
    music.state = PlaybackState::Paused;
    CHECK(Near(AdvanceMusic(music, 5).positionSeconds, 10));
    music.state = PlaybackState::Playing;
    const auto ended = AdvanceMusic(music, 999);
    CHECK(ended.state == PlaybackState::Stopped &&
          Near(ended.positionSeconds, 60));
    return dbtest::Report("widget_data");
}
