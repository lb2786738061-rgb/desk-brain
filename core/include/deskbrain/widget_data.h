#pragma once
#include <cstdint>
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::widget_data {
// Pure data models behind the built-in widgets. Hosts (Windows shell, UI
// prototype) feed raw samples in; every rule that can be tested without a
// desktop lives here. Times are Unix epoch seconds unless stated otherwise.

// --- Clock / calendar -------------------------------------------------------
bool IsLeapYear(int year);
int DaysInMonth(int year, int month);          // month 1..12, 0 if invalid
int Weekday(int year, int month, int day);     // 0=Sunday .. 6=Saturday
struct MonthGrid {
    int firstWeekday = 0; // weekday of day 1
    int days = 0;
};
MonthGrid CalendarMonth(int year, int month);
// Lunar calendar is a provider interface: the offline core ships a null
// provider (available=false) and the host may inject a real converter
// without widgets changing. Never fabricate a lunar date.
struct LunarDate {
    bool available = false;
    std::string text; // e.g. "腊月初八" when a provider supplies it
};
struct ILunarProvider {
    virtual ~ILunarProvider() = default;
    virtual LunarDate FromSolar(int year, int month, int day) const = 0;
};
struct NullLunarProvider : ILunarProvider {
    LunarDate FromSolar(int, int, int) const override { return {}; }
};

// --- Weather cache ----------------------------------------------------------
struct WeatherSnapshot {
    double temperatureC = 0;
    std::string condition;
    std::int64_t fetchedAt = 0;
    std::int64_t ttlSeconds = 1800;
};
bool WeatherIsStale(const WeatherSnapshot& snapshot, std::int64_t now);
std::int64_t WeatherAgeSeconds(const WeatherSnapshot& snapshot, std::int64_t now);

// --- Todo -------------------------------------------------------------------
struct TodoItem {
    std::string id;
    std::string title;
    bool done = false;
    int priority = 0;              // higher first
    std::int64_t dueAt = 0;        // 0 = no deadline
};
// Undone first (priority desc, then earliest due), done last.
std::vector<TodoItem> SortTodos(std::vector<TodoItem> items);
double TodoCompletionRatio(const std::vector<TodoItem>& items); // 0..1
int TodoOverdueCount(const std::vector<TodoItem>& items, std::int64_t now);

// --- Countdown --------------------------------------------------------------
struct CountdownBreakdown {
    bool reached = false;
    std::int64_t days = 0, hours = 0, minutes = 0, seconds = 0;
};
CountdownBreakdown CountdownTo(std::int64_t target, std::int64_t now);
double CountdownProgress(std::int64_t start, std::int64_t target,
                         std::int64_t now); // clamped 0..1

// --- System monitor ---------------------------------------------------------
// Exponential smoothing so 1s samples do not make gauges jitter.
double SmoothSample(double previous, double sample, double alpha);
struct SampleWindow {
    std::vector<double> values;
    std::size_t capacity = 60;
    void Push(double value);
    double Average() const;
    double Min() const;
    double Max() const;
};
std::string FormatBytes(std::uint64_t bytes); // "512 B", "3.4 MB", ...
double PercentUsed(std::uint64_t used, std::uint64_t total); // clamped 0..100

// --- Music session ----------------------------------------------------------
enum class PlaybackState { Stopped, Playing, Paused };
struct MusicSession {
    std::string title;
    std::string artist;
    PlaybackState state = PlaybackState::Stopped;
    double positionSeconds = 0;
    double durationSeconds = 0;
};
double MusicProgressRatio(const MusicSession& session); // clamped 0..1
// Advance playback by elapsed wall time; paused/stopped do not move, the
// position clamps at duration and the state flips to Stopped at the end.
MusicSession AdvanceMusic(MusicSession session, double elapsedSeconds);
} // namespace deskbrain::widget_data
