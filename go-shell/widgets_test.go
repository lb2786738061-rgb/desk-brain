package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTodoItemOps(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	items, ok := AddTodoItem(nil, "  写周报  ", now)
	if !ok || len(items) != 1 || items[0].Text != "写周报" || items[0].Done {
		t.Fatalf("add: %+v ok=%v", items, ok)
	}
	if _, ok := AddTodoItem(items, "   ", now); ok {
		t.Fatal("blank todo must be rejected")
	}
	// Same-instant add still gets a unique id.
	items, _ = AddTodoItem(items, "买牛奶", now)
	if items[0].ID == items[1].ID {
		t.Fatal("ids must be unique")
	}
	if PendingTodos(items) != 2 {
		t.Fatalf("pending=%d want 2", PendingTodos(items))
	}
	items, ok = ToggleTodoItem(items, items[0].ID)
	if !ok || !items[0].Done || PendingTodos(items) != 1 {
		t.Fatalf("toggle: %+v", items)
	}
	items, _ = ToggleTodoItem(items, items[0].ID)
	if items[0].Done {
		t.Fatal("second toggle must un-check")
	}
	if _, ok := ToggleTodoItem(items, 424242); ok {
		t.Fatal("toggling a missing id must report false")
	}
	items, ok = DeleteTodoItem(items, items[1].ID)
	if !ok || len(items) != 1 || items[0].Text != "写周报" {
		t.Fatalf("delete: %+v", items)
	}
	if _, ok := DeleteTodoItem(items, 424242); ok {
		t.Fatal("deleting a missing id must report false")
	}
}

func TestTodoAndNotesPersistence(t *testing.T) {
	dir := t.TempDir()
	todoPath := filepath.Join(dir, "todos.json")
	items := []TodoItem{{ID: 1, Text: "a"}, {ID: 2, Text: "b", Done: true}}
	if err := SaveTodos(todoPath, items); err != nil {
		t.Fatal(err)
	}
	got := LoadTodos(todoPath)
	if len(got) != 2 || got[1].Text != "b" || !got[1].Done {
		t.Fatalf("roundtrip: %+v", got)
	}
	if got := LoadTodos(filepath.Join(dir, "missing.json")); len(got) != 0 {
		t.Fatalf("missing file: %+v", got)
	}
	_ = os.WriteFile(todoPath, []byte("{corrupt"), 0o644)
	if got := LoadTodos(todoPath); len(got) != 0 {
		t.Fatalf("corrupt file: %+v", got)
	}

	notesPath := filepath.Join(dir, "notes.txt")
	if err := SaveNotes(notesPath, "第一行\n第二行"); err != nil {
		t.Fatal(err)
	}
	if got := LoadNotes(notesPath); got != "第一行\n第二行" {
		t.Fatalf("notes roundtrip: %q", got)
	}
	if got := LoadNotes(filepath.Join(dir, "missing.txt")); got != "" {
		t.Fatalf("missing notes: %q", got)
	}
}

func TestPomodoroStateMachine(t *testing.T) {
	p := NewPomodoro()
	if p.Phase != PomodoroIdle || p.Running || p.RemainingText() != "25:00" {
		t.Fatalf("initial: %+v %s", p, p.RemainingText())
	}
	if ev := p.Tick(time.Minute); ev != PomodoroNoEvent || p.Remaining != 25*time.Minute {
		t.Fatal("idle tick must not advance")
	}
	p.Start()
	if p.Phase != PomodoroFocus || !p.Running {
		t.Fatalf("after start: %+v", p)
	}
	p.Tick(10 * time.Minute)
	if p.RemainingText() != "15:00" {
		t.Fatalf("remaining=%s want 15:00", p.RemainingText())
	}
	if f := p.Progress(); f < 0.39 || f > 0.41 {
		t.Fatalf("progress=%v want ~0.4", f)
	}
	p.Pause()
	p.Tick(10 * time.Minute)
	if p.RemainingText() != "15:00" {
		t.Fatal("paused tick must not advance")
	}
	p.Toggle() // resume
	if ev := p.Tick(15 * time.Minute); ev != PomodoroFocusDone {
		t.Fatalf("focus completion event=%v", ev)
	}
	if p.Phase != PomodoroBreak || !p.Running || p.Completed != 1 ||
		p.RemainingText() != "05:00" {
		t.Fatalf("break auto-start: %+v %s", p, p.RemainingText())
	}
	if ev := p.Tick(5 * time.Minute); ev != PomodoroBreakDone {
		t.Fatalf("break completion event=%v", ev)
	}
	if p.Phase != PomodoroIdle || p.Running || p.RemainingText() != "25:00" {
		t.Fatalf("after break: %+v", p)
	}
	// Overshooting a phase completes it exactly once.
	p.Start()
	if ev := p.Tick(time.Hour); ev != PomodoroFocusDone || p.Phase != PomodoroBreak {
		t.Fatalf("overshoot: ev=%v %+v", ev, p)
	}
	p.Reset()
	if p.Phase != PomodoroIdle || p.Running || p.RemainingText() != "25:00" ||
		p.Completed != 2 {
		t.Fatalf("reset keeps tally: %+v", p)
	}
	// RemainingText rounds up.
	p.Remaining = 24*time.Minute + 59*time.Second + 500*time.Millisecond
	if p.RemainingText() != "25:00" {
		t.Fatalf("round up: %s", p.RemainingText())
	}
}

func TestAdvancePomodoroSharedTimers(t *testing.T) {
	resetWidgetState(t)
	widgetMu.Lock()
	widgetPomo = Pomodoro{Phase: PomodoroIdle, Remaining: 3 * time.Second,
		Focus: 3 * time.Second, Break: 2 * time.Second}
	widgetMu.Unlock()
	PomodoroToggle() // start
	base := time.Now()
	if ev := advancePomodoro(base.Add(time.Second)); ev != PomodoroNoEvent {
		t.Fatalf("ev=%v", ev)
	}
	// A second timer ticking at (nearly) the same instant must not
	// double-advance: the interval was already consumed.
	advancePomodoro(base.Add(time.Second))
	if got := PomodoroState().Remaining; got > 2*time.Second || got < time.Second {
		t.Fatalf("remaining=%v, double-advance suspected", got)
	}
	if ev := advancePomodoro(base.Add(10 * time.Second)); ev != PomodoroFocusDone {
		t.Fatalf("completion ev=%v", ev)
	}
	if !pomodoroFlashing(base.Add(11 * time.Second)) {
		t.Fatal("flash window should be active right after completion")
	}
	// Paused time never accumulates.
	PomodoroToggle() // pause the break
	before := PomodoroState().Remaining
	advancePomodoro(base.Add(time.Hour))
	if PomodoroState().Remaining != before {
		t.Fatal("paused advance changed remaining")
	}
}

func TestCountdownDays(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 59, 0, 0, time.Local)
	cases := []struct {
		target string
		want   int
	}{
		{"2026-12-17", 0},
		{"2026-12-18", 1},
		{"2027-01-01", 15},
		{"2026-12-16", -1},
		{"2027-12-17", 365},
	}
	for _, c := range cases {
		target, err := ParseCountdownDate(c.target)
		if err != nil {
			t.Fatal(err)
		}
		if got := CountdownDays(target, now); got != c.want {
			t.Errorf("%s: days=%d want %d", c.target, got, c.want)
		}
	}
	// Leap year span.
	a, _ := ParseCountdownDate("2024-02-28")
	b := time.Date(2024, 2, 27, 12, 0, 0, 0, time.Local)
	if got := CountdownDays(a, b); got != 1 {
		t.Errorf("leap span days=%d want 1", got)
	}
	if _, err := ParseCountdownDate("2026/12/17"); err == nil {
		t.Fatal("bad format must error")
	}
	if got := CountdownText("元旦", "2027-01-01", now); got != "距元旦还有 15 天" {
		t.Errorf("text=%q", got)
	}
	if got := CountdownText("生日", "2026-12-17", now); got != "生日就是今天" {
		t.Errorf("text=%q", got)
	}
	if got := CountdownText("纪念日", "2026-12-10", now); got != "纪念日已过 7 天" {
		t.Errorf("text=%q", got)
	}
	if got := CountdownText("目标日", "", now); got != "还没设置目标日期" {
		t.Errorf("text=%q", got)
	}
}

func TestMonthCalendarGrid(t *testing.T) {
	// Dec 2026: Dec 1 is a Tuesday -> one leading blank (Monday-first).
	grid := MonthCalendarGrid(2026, time.December)
	if grid[0] != [7]int{0, 1, 2, 3, 4, 5, 6} {
		t.Fatalf("first week=%v", grid[0])
	}
	last := grid[len(grid)-1]
	found31 := false
	for _, d := range last {
		if d == 31 {
			found31 = true
		}
	}
	if !found31 {
		t.Fatalf("31 missing, last week=%v", last)
	}
	// Feb 2024 is a leap February starting on a Thursday.
	grid = MonthCalendarGrid(2024, time.February)
	if grid[0] != [7]int{0, 0, 0, 1, 2, 3, 4} {
		t.Fatalf("feb2024 first week=%v", grid[0])
	}
	if DaysInMonth(2024, time.February) != 29 ||
		DaysInMonth(2026, time.February) != 28 {
		t.Fatal("days in month wrong")
	}
	if got := WeekdayCN(time.Date(2026, 12, 17, 0, 0, 0, 0, time.Local)); got != "星期四" {
		t.Fatalf("weekday=%q", got)
	}
}

func TestSolarToLunarKnownDates(t *testing.T) {
	cases := []struct {
		y    int
		m    time.Month
		d    int
		want string
	}{
		{1900, 1, 31, "正月初一"},  // table epoch
		{2000, 2, 5, "正月初一"},   // CNY 2000
		{2010, 2, 14, "正月初一"},  // CNY 2010
		{2020, 1, 25, "正月初一"},  // CNY 2020
		{2023, 1, 22, "正月初一"},  // CNY 2023
		{2023, 3, 22, "闰二月初一"}, // 2023 leap 2nd month
		{2023, 9, 29, "八月十五"},  // Mid-Autumn 2023 (after leap month)
		{2024, 2, 10, "正月初一"},  // CNY 2024
		{2024, 9, 17, "八月十五"},  // Mid-Autumn 2024
		{2025, 1, 29, "正月初一"},  // CNY 2025
		{2025, 7, 25, "闰六月初一"}, // 2025 leap 6th month
		{2025, 10, 6, "八月十五"},  // Mid-Autumn 2025
		{2026, 2, 17, "正月初一"},  // CNY 2026
		{2026, 12, 17, "冬月初九"}, // 冬月初一=12-09, 腊月初一=2027-01-07, CNY 2027-02-06
	}
	for _, c := range cases {
		got := LunarDateText(time.Date(c.y, c.m, c.d, 0, 0, 0, 0, time.Local))
		if got != c.want {
			t.Errorf("%d-%02d-%02d lunar=%q want %q", c.y, c.m, c.d, got, c.want)
		}
	}
	// Lunar year/month/day parts + leap flag.
	y, m, d, leap, ok := SolarToLunar(2023, 3, 22)
	if !ok || y != 2023 || m != 2 || d != 1 || !leap {
		t.Fatalf("parts=%d %d %d leap=%v ok=%v", y, m, d, leap, ok)
	}
	// Out of range.
	if _, _, _, _, ok := SolarToLunar(1900, 1, 30); ok {
		t.Fatal("before epoch must be unsupported")
	}
	if got := LunarDateText(time.Date(1899, 6, 1, 0, 0, 0, 0, time.Local)); got != "" {
		t.Fatalf("out of range text=%q", got)
	}
	// Cell label: month name on 初一, day name otherwise.
	if got := LunarCellText(time.Date(2024, 2, 10, 0, 0, 0, 0, time.Local)); got != "正月" {
		t.Fatalf("cell=%q", got)
	}
	if got := LunarCellText(time.Date(2024, 9, 17, 0, 0, 0, 0, time.Local)); got != "十五" {
		t.Fatalf("cell=%q", got)
	}
}

func TestWeatherParseAndCodes(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	info, err := ParseWeatherResponse(
		[]byte(`{"current":{"temperature_2m":-3.5,"weather_code":71}}`), "北京", now)
	if err != nil || !info.OK || info.TempC != -3.5 || info.Code != 71 ||
		info.City != "北京" || !info.FetchedAt.Equal(now) {
		t.Fatalf("parse: %+v err=%v", info, err)
	}
	if _, err := ParseWeatherResponse([]byte(`{"current":{}}`), "北京", now); err == nil {
		t.Fatal("missing fields must error, not invent data")
	}
	if _, err := ParseWeatherResponse([]byte(`not json`), "北京", now); err == nil {
		t.Fatal("garbage must error")
	}
	for code, want := range map[int]string{
		0: "晴", 3: "阴", 61: "小雨", 71: "小雪", 95: "雷阵雨", 999: "未知天气",
	} {
		if got := WeatherCodeText(code); got != want {
			t.Errorf("code %d=%q want %q", code, got, want)
		}
	}
	u := WeatherURL(defaultWeatherLat, defaultWeatherLon)
	for _, part := range []string{"api.open-meteo.com", "latitude=39.9042",
		"longitude=116.4074", "temperature_2m"} {
		if !strings.Contains(u, part) {
			t.Errorf("url %q missing %q", u, part)
		}
	}
}

func TestSysmonMath(t *testing.T) {
	// 100 ticks total (kernel 60 incl. idle 30, user 40): busy 70%.
	pct, ok := CPUPercent(100, 200, 100, 130, 260, 140)
	if !ok || pct != 70 {
		t.Fatalf("cpu=%v ok=%v want 70", pct, ok)
	}
	if _, ok := CPUPercent(0, 0, 0, 0, 0, 0); ok {
		t.Fatal("zero interval must be not-ok")
	}
	if pct, _ := CPUPercent(0, 0, 0, 50, 50, 0); pct != 0 {
		t.Fatalf("fully idle cpu=%v", pct)
	}
	if got := MemoryPercent(8<<30, 16<<30); got != 50 {
		t.Fatalf("mem=%v", got)
	}
	if got := MemoryPercent(1, 0); got != 0 {
		t.Fatalf("mem zero total=%v", got)
	}
	if got := FormatBytes(16 << 30); got != "16.0 GB" {
		t.Fatalf("bytes=%q", got)
	}
	if got := FormatBytes(512 << 20); got != "512 MB" {
		t.Fatalf("bytes=%q", got)
	}
}

func TestWidgetConfigDefaultsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "widgets.json")

	cfg := LoadWidgetConfig(path) // missing -> defaults
	if !cfg.EnabledFor(WidgetClock) || cfg.EnabledFor(WidgetTodo) ||
		cfg.EnabledFor(WidgetWeather) || !cfg.IslandEnabled() {
		t.Fatalf("defaults: %+v", cfg)
	}
	if cfg.City != "北京" || cfg.Latitude != defaultWeatherLat {
		t.Fatalf("weather default: %+v", cfg)
	}

	cfg.Enabled[WidgetTodo] = true
	cfg.Enabled[WidgetClock] = false
	cfg.Enabled["music"] = true // another feature's key: must survive
	cfg.Positions[WidgetTodo] = WidgetPos{X: 120, Y: 240}
	off := false
	cfg.IslandOn = &off
	cfg.Countdown = "元旦"
	cfg.TargetDate = "2027-01-01"
	cfg.City = "上海"
	cfg.Latitude, cfg.Longitude = 31.2304, 121.4737
	if err := SaveWidgetConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadWidgetConfig(path)
	if !got.EnabledFor(WidgetTodo) || got.EnabledFor(WidgetClock) ||
		!got.Enabled["music"] || got.IslandEnabled() ||
		got.Positions[WidgetTodo] != (WidgetPos{X: 120, Y: 240}) ||
		got.TargetDate != "2027-01-01" || got.City != "上海" {
		t.Fatalf("roundtrip: %+v", got)
	}

	_ = os.WriteFile(path, []byte("{broken"), 0o644)
	if got := LoadWidgetConfig(path); !got.EnabledFor(WidgetClock) {
		t.Fatalf("corrupt -> defaults: %+v", got)
	}
}

// resetWidgetState isolates the package-level widget state for a
// test and points ConfigDir at a temp dir via the documented
// DESKBRAIN_CONFIG_DIR override.
func resetWidgetState(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DESKBRAIN_CONFIG_DIR", dir)
	widgetMu.Lock()
	widgetCfg, widgetCfgLoaded = WidgetConfig{}, false
	widgetTodos, widgetTodosLoaded = nil, false
	widgetNotes, widgetNotesLoaded = "", false
	widgetPomo = NewPomodoro()
	widgetPomoLast = time.Time{}
	widgetPomoFlashUntil = time.Time{}
	widgetWeather = WeatherInfo{}
	widgetWeatherFailed = false
	widgetWeatherFetching = false
	widgetWeatherLastAttempt = time.Time{}
	widgetMu.Unlock()
	t.Cleanup(func() {
		widgetMu.Lock()
		widgetCfgLoaded, widgetTodosLoaded, widgetNotesLoaded = false, false, false
		widgetPomo = NewPomodoro()
		widgetMu.Unlock()
	})
	return dir
}

func TestWidgetPublicAPIState(t *testing.T) {
	dir := resetWidgetState(t)
	InitWidgets() // no platform hooks on Linux: state only

	if !WidgetEnabled(WidgetClock) || WidgetEnabled(WidgetTodo) {
		t.Fatal("default switches wrong")
	}
	ToggleWidget(WidgetTodo)
	if !WidgetEnabled(WidgetTodo) {
		t.Fatal("toggle on failed")
	}
	ToggleWidget("music") // not a desktop widget: ignored, no crash
	if WidgetEnabled("music") {
		t.Fatal("unknown widget must stay off")
	}
	SetWidgetPosition(WidgetTodo, 300, 400)
	if x, y, ok := WidgetPosition(WidgetTodo); !ok || x != 300 || y != 400 {
		t.Fatalf("position=%d,%d,%v", x, y, ok)
	}

	if !AddTodo("第一件事") || AddTodo("  ") {
		t.Fatal("AddTodo")
	}
	if PendingTodoCount() != 1 {
		t.Fatal("pending count")
	}
	id := Todos()[0].ID
	if !ToggleTodo(id) || PendingTodoCount() != 0 {
		t.Fatal("ToggleTodo")
	}
	if !DeleteTodo(id) || len(Todos()) != 0 {
		t.Fatal("DeleteTodo")
	}

	SetNotes("便签内容")
	if Notes() != "便签内容" {
		t.Fatal("notes")
	}
	if SetCountdown("坏日期", "2027/01/01") {
		t.Fatal("invalid countdown target must be rejected")
	}
	if !SetCountdown("元旦", "2027-01-01") {
		t.Fatal("SetCountdown")
	}
	if title, target := Countdown(); title != "元旦" || target != "2027-01-01" {
		t.Fatalf("countdown=%q %q", title, target)
	}

	if !IslandEnabled() {
		t.Fatal("island default on")
	}
	ToggleIsland()
	if IslandEnabled() {
		t.Fatal("island toggle off")
	}

	ShutdownWidgets()
	for _, name := range []string{"widgets.json", "todos.json", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s not persisted: %v", name, err)
		}
	}
	// A fresh load from disk sees the persisted switches.
	cfg := LoadWidgetConfig(filepath.Join(dir, "widgets.json"))
	if !cfg.EnabledFor(WidgetTodo) || cfg.IslandEnabled() ||
		cfg.Positions[WidgetTodo] != (WidgetPos{X: 300, Y: 400}) {
		t.Fatalf("persisted config: %+v", cfg)
	}
}
