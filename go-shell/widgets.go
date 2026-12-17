package main

// Desktop widgets + Dynamic Island: platform-independent core.
//
// This file holds everything that does not need Win32: the widget
// catalog, persistence (widgets.json / todos.json / notes.txt under
// ConfigDir(), i.e. %APPDATA%/DeskBrain on Windows), the todo list,
// the pomodoro state machine, countdown / calendar / lunar math,
// the Open-Meteo weather client and the public API the coordinator
// wires into the tray menu / settings.
//
// The actual windows live in widgets_windows.go / island_windows.go
// and media-key injection in media_windows.go. Those files register
// platform hooks from init(); on non-Windows builds the hooks stay
// nil and the API below only maintains state + persistence, which is
// what the Linux unit tests exercise.
//
// Threading: call InitWidgets / ShutdownWidgets / ToggleWidget /
// ToggleIsland from the UI thread (they create/destroy windows via
// the hooks). Data accessors are mutex-guarded and safe anywhere.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Widget IDs. clock/calendar/todo/notes/weather are already defined
// in profiles.go (WidgetClock etc.) and reused here; these three are
// the ones profiles do not know about yet.
const (
	WidgetPomodoro  = "pomodoro"
	WidgetSysmon    = "sysmon"
	WidgetCountdown = "countdown"
)

// DesktopWidgetIDs is every desktop widget ToggleWidget accepts, in
// menu order.
func DesktopWidgetIDs() []string {
	return []string{
		WidgetClock, WidgetCalendar, WidgetTodo, WidgetNotes,
		WidgetPomodoro, WidgetSysmon, WidgetCountdown, WidgetWeather,
	}
}

// WidgetTitle is the Chinese display name of a widget id.
func WidgetTitle(id string) string {
	switch id {
	case WidgetClock:
		return "时钟"
	case WidgetCalendar:
		return "日历"
	case WidgetTodo:
		return "待办"
	case WidgetNotes:
		return "便签"
	case WidgetPomodoro:
		return "番茄钟"
	case WidgetSysmon:
		return "系统监控"
	case WidgetCountdown:
		return "倒计时"
	case WidgetWeather:
		return "天气"
	}
	return id
}

func isDesktopWidget(id string) bool {
	for _, w := range DesktopWidgetIDs() {
		if w == id {
			return true
		}
	}
	return false
}

// widgetDefaultEnabled: first run shows only the clock (and the
// island) so the feature is discoverable without covering the
// desktop; everything else is opt-in from the menu. An explicit
// entry in widgets.json always wins over these defaults.
func widgetDefaultEnabled(id string) bool {
	return id == WidgetClock
}

const widgetDefaultIsland = true

// ---- widgets.json ----

type WidgetPos struct {
	X int32 `json:"x"`
	Y int32 `json:"y"`
}

// WidgetConfig is persisted to widgets.json. Enabled/Positions keep
// unknown keys (e.g. a profile's "music") so other features can
// share the file without us dropping their state.
type WidgetConfig struct {
	Enabled    map[string]bool      `json:"enabled"`
	Positions  map[string]WidgetPos `json:"positions"`
	IslandOn   *bool                `json:"islandEnabled,omitempty"`
	Countdown  string               `json:"countdownTitle,omitempty"`
	TargetDate string               `json:"countdownTarget,omitempty"` // YYYY-MM-DD
	City       string               `json:"weatherCity,omitempty"`
	Latitude   float64              `json:"weatherLat,omitempty"`
	Longitude  float64              `json:"weatherLon,omitempty"`
}

// Default weather location: Beijing. Editable in widgets.json
// (weatherCity / weatherLat / weatherLon) or via SetWeatherLocation.
const (
	defaultWeatherCity = "北京"
	defaultWeatherLat  = 39.9042
	defaultWeatherLon  = 116.4074
)

func DefaultWidgetConfig() WidgetConfig {
	return WidgetConfig{
		Enabled:   map[string]bool{},
		Positions: map[string]WidgetPos{},
		Countdown: "目标日",
		City:      defaultWeatherCity,
		Latitude:  defaultWeatherLat,
		Longitude: defaultWeatherLon,
	}
}

func (c WidgetConfig) Normalized() WidgetConfig {
	if c.Enabled == nil {
		c.Enabled = map[string]bool{}
	}
	if c.Positions == nil {
		c.Positions = map[string]WidgetPos{}
	}
	if strings.TrimSpace(c.Countdown) == "" {
		c.Countdown = "目标日"
	}
	if c.Latitude == 0 && c.Longitude == 0 {
		c.Latitude = defaultWeatherLat
		c.Longitude = defaultWeatherLon
		if strings.TrimSpace(c.City) == "" {
			c.City = defaultWeatherCity
		}
	}
	if strings.TrimSpace(c.City) == "" {
		c.City = fmt.Sprintf("%.2f, %.2f", c.Latitude, c.Longitude)
	}
	return c
}

// EnabledFor reports the switch state of one widget, applying the
// first-run defaults when the file has no explicit entry.
func (c WidgetConfig) EnabledFor(id string) bool {
	if on, ok := c.Enabled[id]; ok {
		return on
	}
	return widgetDefaultEnabled(id)
}

func (c WidgetConfig) IslandEnabled() bool {
	if c.IslandOn == nil {
		return widgetDefaultIsland
	}
	return *c.IslandOn
}

// LoadWidgetConfig: a missing/corrupt file yields defaults, never an
// error that blocks startup (same policy as LoadSettings).
func LoadWidgetConfig(path string) WidgetConfig {
	data, err := os.ReadFile(path)
	if err != nil {
		return DefaultWidgetConfig()
	}
	var c WidgetConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return DefaultWidgetConfig()
	}
	return c.Normalized()
}

// SaveWidgetConfig writes atomically (temp file + rename).
func SaveWidgetConfig(path string, c WidgetConfig) error {
	return writeWidgetJSONAtomic(path, c.Normalized())
}

func writeWidgetJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeWidgetTextAtomic(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---- Todos (todos.json) ----

type TodoItem struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

func LoadTodos(path string) []TodoItem {
	data, err := os.ReadFile(path)
	if err != nil {
		return []TodoItem{}
	}
	var items []TodoItem
	if err := json.Unmarshal(data, &items); err != nil || items == nil {
		return []TodoItem{}
	}
	return items
}

func SaveTodos(path string, items []TodoItem) error {
	if items == nil {
		items = []TodoItem{}
	}
	return writeWidgetJSONAtomic(path, items)
}

// AddTodoItem appends a trimmed, non-empty item. The id is the
// creation time in nanoseconds, bumped past any existing id so it
// stays unique even for same-instant adds.
func AddTodoItem(items []TodoItem, text string, now time.Time) ([]TodoItem, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return items, false
	}
	id := now.UnixNano()
	for _, it := range items {
		if it.ID >= id {
			id = it.ID + 1
		}
	}
	return append(items, TodoItem{ID: id, Text: text}), true
}

func ToggleTodoItem(items []TodoItem, id int64) ([]TodoItem, bool) {
	for i := range items {
		if items[i].ID == id {
			items[i].Done = !items[i].Done
			return items, true
		}
	}
	return items, false
}

func DeleteTodoItem(items []TodoItem, id int64) ([]TodoItem, bool) {
	for i := range items {
		if items[i].ID == id {
			return append(items[:i:i], items[i+1:]...), true
		}
	}
	return items, false
}

func PendingTodos(items []TodoItem) int {
	n := 0
	for _, it := range items {
		if !it.Done {
			n++
		}
	}
	return n
}

// ---- Notes (notes.txt) ----

func LoadNotes(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func SaveNotes(path, text string) error {
	return writeWidgetTextAtomic(path, text)
}

// ---- Pomodoro state machine (25 min focus / 5 min break) ----

type PomodoroPhase int

const (
	PomodoroIdle PomodoroPhase = iota
	PomodoroFocus
	PomodoroBreak
)

func (p PomodoroPhase) String() string {
	switch p {
	case PomodoroFocus:
		return "专注"
	case PomodoroBreak:
		return "休息"
	}
	return "未开始"
}

type PomodoroEvent int

const (
	PomodoroNoEvent   PomodoroEvent = iota
	PomodoroFocusDone               // focus finished, break auto-started
	PomodoroBreakDone               // break finished, back to idle focus
)

type Pomodoro struct {
	Phase     PomodoroPhase
	Running   bool
	Remaining time.Duration
	Focus     time.Duration
	Break     time.Duration
	Completed int // finished focus sessions
}

func NewPomodoro() Pomodoro {
	return Pomodoro{
		Phase: PomodoroIdle, Remaining: 25 * time.Minute,
		Focus: 25 * time.Minute, Break: 5 * time.Minute,
	}
}

// Start begins (or resumes) the current phase. From idle it starts
// a fresh focus session.
func (p *Pomodoro) Start() {
	if p.Phase == PomodoroIdle {
		p.Phase = PomodoroFocus
		p.Remaining = p.Focus
	}
	p.Running = true
}

func (p *Pomodoro) Pause() { p.Running = false }

func (p *Pomodoro) Toggle() {
	if p.Running {
		p.Pause()
	} else {
		p.Start()
	}
}

// Reset returns to a fresh, paused focus session. Completed is kept:
// it is the day's tally, not part of the current countdown.
func (p *Pomodoro) Reset() {
	p.Phase = PomodoroIdle
	p.Running = false
	p.Remaining = p.Focus
}

// Tick advances a running timer by dt (real elapsed time, measured
// by the caller). Focus completion auto-starts the break; break
// completion parks at a paused focus session so the next round is a
// deliberate click.
func (p *Pomodoro) Tick(dt time.Duration) PomodoroEvent {
	if !p.Running || dt <= 0 {
		return PomodoroNoEvent
	}
	p.Remaining -= dt
	if p.Remaining > 0 {
		return PomodoroNoEvent
	}
	switch p.Phase {
	case PomodoroFocus:
		p.Completed++
		p.Phase = PomodoroBreak
		p.Remaining = p.Break
		p.Running = true
		return PomodoroFocusDone
	case PomodoroBreak:
		p.Phase = PomodoroIdle
		p.Remaining = p.Focus
		p.Running = false
		return PomodoroBreakDone
	}
	p.Remaining = p.Focus
	p.Running = false
	return PomodoroNoEvent
}

// RemainingText formats the countdown as MM:SS, rounding up so a
// fresh 25:00 does not instantly read 24:59.
func (p Pomodoro) RemainingText() string {
	sec := int((p.Remaining + time.Second - 1) / time.Second)
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

// Progress is the elapsed fraction of the current phase, 0..1.
func (p Pomodoro) Progress() float64 {
	total := p.Focus
	if p.Phase == PomodoroBreak {
		total = p.Break
	}
	if total <= 0 {
		return 0
	}
	f := 1 - float64(p.Remaining)/float64(total)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f
}

// Active reports whether the island should show pomodoro state:
// running, or paused mid-session.
func (p Pomodoro) Active() bool {
	return p.Phase != PomodoroIdle
}

// ---- Countdown ----

// ParseCountdownDate parses a YYYY-MM-DD target in local time.
func ParseCountdownDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
}

// CountdownDays is the whole calendar days from now's date to the
// target date: 0 = today, negative = already passed. Time of day
// and DST never skew it because both sides are reduced to dates.
func CountdownDays(target, now time.Time) int {
	t := time.Date(target.Year(), target.Month(), target.Day(), 0, 0, 0, 0, time.UTC)
	n := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int(t.Sub(n).Hours() / 24)
}

func CountdownText(title, target string, now time.Time) string {
	t, err := ParseCountdownDate(target)
	if err != nil {
		return "还没设置目标日期"
	}
	switch d := CountdownDays(t, now); {
	case d > 0:
		return fmt.Sprintf("距%s还有 %d 天", title, d)
	case d == 0:
		return fmt.Sprintf("%s就是今天", title)
	default:
		return fmt.Sprintf("%s已过 %d 天", title, -d)
	}
}

// ---- Calendar ----

func WeekdayCN(t time.Time) string {
	return []string{"星期日", "星期一", "星期二", "星期三",
		"星期四", "星期五", "星期六"}[t.Weekday()]
}

func DaysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// MonthCalendarGrid returns Monday-first weeks for a month; 0 marks
// cells belonging to the neighbouring months.
func MonthCalendarGrid(year int, month time.Month) [][7]int {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	lead := (int(first.Weekday()) + 6) % 7 // Monday = column 0
	days := DaysInMonth(year, month)
	weeks := (lead + days + 6) / 7
	grid := make([][7]int, weeks)
	for d := 1; d <= days; d++ {
		cell := lead + d - 1
		grid[cell/7][cell%7] = d
	}
	return grid
}

// ---- Lunar calendar （农历） ----
//
// Classic table-driven conversion: one packed word per lunar year
// 1900..2100 (public-domain algorithm data used by countless
// calendar implementations). Bits: low nibble = leap month (0 =
// none), bit 16 = leap month has 30 days, bits 15..4 = the twelve
// regular months have 30 days (set) or 29 (clear). The epoch is
// 1900-01-31, which was lunar 1900 正月初一.

var lunarYearInfo = [...]uint32{
	0x04bd8, 0x04ae0, 0x0a570, 0x054d5, 0x0d260, 0x0d950, 0x16554, 0x056a0, 0x09ad0, 0x055d2, // 1900
	0x04ae0, 0x0a5b6, 0x0a4d0, 0x0d250, 0x1d255, 0x0b540, 0x0d6a0, 0x0ada2, 0x095b0, 0x14977, // 1910
	0x04970, 0x0a4b0, 0x0b4b5, 0x06a50, 0x06d40, 0x1ab54, 0x02b60, 0x09570, 0x052f2, 0x04970, // 1920
	0x06566, 0x0d4a0, 0x0ea50, 0x06e95, 0x05ad0, 0x02b60, 0x186e3, 0x092e0, 0x1c8d7, 0x0c950, // 1930
	0x0d4a0, 0x1d8a6, 0x0b550, 0x056a0, 0x1a5b4, 0x025d0, 0x092d0, 0x0d2b2, 0x0a950, 0x0b557, // 1940
	0x06ca0, 0x0b550, 0x15355, 0x04da0, 0x0a5b0, 0x14573, 0x052b0, 0x0a9a8, 0x0e950, 0x06aa0, // 1950
	0x0aea6, 0x0ab50, 0x04b60, 0x0aae4, 0x0a570, 0x05260, 0x0f263, 0x0d950, 0x05b57, 0x056a0, // 1960
	0x096d0, 0x04dd5, 0x04ad0, 0x0a4d0, 0x0d4d4, 0x0d250, 0x0d558, 0x0b540, 0x0b6a0, 0x195a6, // 1970
	0x095b0, 0x049b0, 0x0a974, 0x0a4b0, 0x0b27a, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570, // 1980
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x055c0, 0x0ab60, 0x096d5, 0x092e0, // 1990
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5, // 2000
	0x0a950, 0x0b4a0, 0x0baa4, 0x0ad50, 0x055d9, 0x04ba0, 0x0a5b0, 0x15176, 0x052b0, 0x0a930, // 2010
	0x07954, 0x06aa0, 0x0ad50, 0x05b52, 0x04b60, 0x0a6e6, 0x0a4e0, 0x0d260, 0x0ea65, 0x0d530, // 2020
	0x05aa0, 0x076a3, 0x096d0, 0x04afb, 0x04ad0, 0x0a4d0, 0x1d0b6, 0x0d250, 0x0d520, 0x0dd45, // 2030
	0x0b5a0, 0x056d0, 0x055b2, 0x049b0, 0x0a577, 0x0a4b0, 0x0aa50, 0x1b255, 0x06d20, 0x0ada0, // 2040
	0x14b63, 0x09370, 0x049f8, 0x04970, 0x064b0, 0x168a6, 0x0ea50, 0x06b20, 0x1a6c4, 0x0aae0, // 2050
	0x0a2e0, 0x0d2e3, 0x0c960, 0x0d557, 0x0d4a0, 0x0da50, 0x05d55, 0x056a0, 0x0a6d0, 0x055d4, // 2060
	0x052d0, 0x0a9b8, 0x0a950, 0x0b4a0, 0x0b6a6, 0x0ad50, 0x055a0, 0x0aba4, 0x0a5b0, 0x052b0, // 2070
	0x0b273, 0x06930, 0x07337, 0x06aa0, 0x0ad50, 0x14b55, 0x04b60, 0x0a570, 0x054e4, 0x0d160, // 2080
	0x0e968, 0x0d520, 0x0daa0, 0x16aa6, 0x056d0, 0x04ae0, 0x0a9d4, 0x0a2d0, 0x0d150, 0x0f252, // 2090
	0x0d520, // 2100
}

func lunarLeapMonth(year int) int { // 0 = no leap month
	return int(lunarYearInfo[year-1900] & 0xF)
}

func lunarLeapDays(year int) int {
	if lunarLeapMonth(year) == 0 {
		return 0
	}
	if lunarYearInfo[year-1900]&0x10000 != 0 {
		return 30
	}
	return 29
}

func lunarMonthDays(year, month int) int {
	if lunarYearInfo[year-1900]&(0x10000>>uint(month)) != 0 {
		return 30
	}
	return 29
}

func lunarYearDays(year int) int {
	sum := 348 // 12 * 29
	for bit := uint32(0x8000); bit > 0x8; bit >>= 1 {
		if lunarYearInfo[year-1900]&bit != 0 {
			sum++
		}
	}
	return sum + lunarLeapDays(year)
}

// SolarToLunar converts a Gregorian date to lunar year/month/day.
// ok is false outside the table range (1900-01-31 .. 2100-12-31).
func SolarToLunar(year int, month time.Month, day int) (lYear, lMonth, lDay int, leap, ok bool) {
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	epoch := time.Date(1900, 1, 31, 0, 0, 0, 0, time.UTC)
	offset := int(date.Sub(epoch).Hours() / 24)
	if offset < 0 || year > 2100 {
		return 0, 0, 0, false, false
	}
	lYear = 1900
	for lYear <= 2100 {
		yd := lunarYearDays(lYear)
		if offset < yd {
			break
		}
		offset -= yd
		lYear++
	}
	if lYear > 2100 {
		return 0, 0, 0, false, false
	}
	leapMonth := lunarLeapMonth(lYear)
	leapDone := false
	for lMonth = 1; lMonth <= 12; lMonth++ {
		if lMonth == leapMonth+1 && leapMonth != 0 && !leapDone {
			// The leap month sits right after its regular month.
			// leapDone (not just leap) guards re-entry: after the
			// leap month is consumed the loop revisits
			// leapMonth+1 for the regular month.
			leap = true
			leapDone = true
			lMonth--
			md := lunarLeapDays(lYear)
			if offset < md {
				break
			}
			offset -= md
			leap = false
			continue
		}
		md := lunarMonthDays(lYear, lMonth)
		if offset < md {
			break
		}
		offset -= md
	}
	return lYear, lMonth, offset + 1, leap, true
}

var lunarMonthNames = []string{"", "正月", "二月", "三月", "四月", "五月",
	"六月", "七月", "八月", "九月", "十月", "冬月", "腊月"}

var lunarDayNames = []string{"", "初一", "初二", "初三", "初四", "初五",
	"初六", "初七", "初八", "初九", "初十", "十一", "十二", "十三", "十四",
	"十五", "十六", "十七", "十八", "十九", "二十", "廿一", "廿二", "廿三",
	"廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十"}

// LunarDateText formats a Gregorian date as e.g. "冬月廿五" or
// "闰二月初一"; "" outside the supported range.
func LunarDateText(t time.Time) string {
	_, m, d, leap, ok := SolarToLunar(t.Year(), t.Month(), t.Day())
	if !ok {
		return ""
	}
	name := lunarMonthNames[m]
	if leap {
		name = "闰" + name
	}
	return name + lunarDayNames[d]
}

// LunarCellText is the small label under a calendar day number: the
// month name on 初一 (so month changes are visible), else the day.
func LunarCellText(t time.Time) string {
	_, m, d, leap, ok := SolarToLunar(t.Year(), t.Month(), t.Day())
	if !ok {
		return ""
	}
	if d == 1 {
		if leap {
			return "闰" + lunarMonthNames[m]
		}
		return lunarMonthNames[m]
	}
	return lunarDayNames[d]
}

// ---- Weather (Open-Meteo, free, no API key) ----

const (
	// WeatherCacheTTL: a successful fetch is reused for 30 minutes.
	WeatherCacheTTL = 30 * time.Minute
	// After a failed fetch, wait this long before retrying so a
	// dead network is not hammered every timer tick.
	weatherRetryInterval = 5 * time.Minute
)

type WeatherInfo struct {
	City      string
	TempC     float64
	Code      int // WMO weather code
	FetchedAt time.Time
	OK        bool // a real fetch succeeded at FetchedAt
}

func WeatherURL(lat, lon float64) string {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("current", "temperature_2m,weather_code")
	return "https://api.open-meteo.com/v1/forecast?" + q.Encode()
}

func ParseWeatherResponse(data []byte, city string, now time.Time) (WeatherInfo, error) {
	var resp struct {
		Current *struct {
			Temperature *float64 `json:"temperature_2m"`
			WeatherCode *int     `json:"weather_code"`
		} `json:"current"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return WeatherInfo{}, err
	}
	if resp.Current == nil || resp.Current.Temperature == nil ||
		resp.Current.WeatherCode == nil {
		return WeatherInfo{}, fmt.Errorf("weather response missing current conditions")
	}
	return WeatherInfo{
		City: city, TempC: *resp.Current.Temperature,
		Code: *resp.Current.WeatherCode, FetchedAt: now, OK: true,
	}, nil
}

// FetchWeather performs one real Open-Meteo request. It blocks up to
// the client timeout: call it from a goroutine, never the UI thread.
func FetchWeather(lat, lon float64, city string) (WeatherInfo, error) {
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodGet, WeatherURL(lat, lon), nil)
	if err != nil {
		return WeatherInfo{}, err
	}
	req.Header.Set("User-Agent", "DeskBrain/1.0 (desktop widget)")
	resp, err := client.Do(req)
	if err != nil {
		return WeatherInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return WeatherInfo{}, fmt.Errorf("weather service: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return WeatherInfo{}, err
	}
	return ParseWeatherResponse(data, city, time.Now())
}

// WeatherCodeText maps WMO weather codes (Open-Meteo) to Chinese.
func WeatherCodeText(code int) string {
	switch code {
	case 0:
		return "晴"
	case 1:
		return "晴间多云"
	case 2:
		return "多云"
	case 3:
		return "阴"
	case 45, 48:
		return "雾"
	case 51, 53, 55:
		return "毛毛雨"
	case 56, 57:
		return "冻毛毛雨"
	case 61:
		return "小雨"
	case 63:
		return "中雨"
	case 65:
		return "大雨"
	case 66, 67:
		return "冻雨"
	case 71:
		return "小雪"
	case 73:
		return "中雪"
	case 75:
		return "大雪"
	case 77:
		return "雪粒"
	case 80:
		return "阵雨"
	case 81:
		return "较强阵雨"
	case 82:
		return "暴雨阵雨"
	case 85, 86:
		return "阵雪"
	case 95:
		return "雷阵雨"
	case 96, 99:
		return "雷阵雨伴冰雹"
	}
	return "未知天气"
}

// ---- System monitor math (fed by GetSystemTimes /
// GlobalMemoryStatusEx on Windows) ----

// CPUPercent computes busy percentage between two GetSystemTimes
// samples. Kernel time includes idle time, so total = kernel+user
// and busy = total-idle. ok is false for the first/degenerate sample.
func CPUPercent(prevIdle, prevKernel, prevUser, idle, kernel, user uint64) (float64, bool) {
	total := (kernel - prevKernel) + (user - prevUser)
	if total == 0 || kernel < prevKernel || user < prevUser || idle < prevIdle {
		return 0, false
	}
	busy := total - (idle - prevIdle)
	if busy > total {
		busy = total
	}
	return float64(busy) * 100 / float64(total), true
}

func MemoryPercent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	p := float64(used) * 100 / float64(total)
	if p > 100 {
		p = 100
	}
	return p
}

func FormatBytes(n uint64) string {
	const gb = 1 << 30
	const mb = 1 << 20
	if n >= gb {
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	}
	return fmt.Sprintf("%.0f MB", float64(n)/mb)
}

// ---- Shared state + public API ----
//
// Platform hooks, registered by the _windows.go files in init().
// Nil on other platforms: state and persistence still work, there
// are just no windows to show.
var (
	widgetPlatformInit     func()            // create windows per config
	widgetPlatformShutdown func()            // destroy windows/timers
	widgetPlatformApply    func()            // sync windows to config
	widgetPlatformRepaint  func(name string) // repaint one widget / "island" / "" = all; thread-safe
	mediaKeyHook           func(vk uint16)   // inject one media/volume key
)

var (
	widgetMu          sync.Mutex
	widgetCfg         WidgetConfig
	widgetCfgLoaded   bool
	widgetTodos       []TodoItem
	widgetTodosLoaded bool
	widgetNotes       string
	widgetNotesLoaded bool

	widgetPomo           = NewPomodoro()
	widgetPomoLast       time.Time
	widgetPomoFlashUntil time.Time

	widgetWeather            WeatherInfo
	widgetWeatherFailed      bool // last fetch attempt failed
	widgetWeatherFetching    bool
	widgetWeatherLastAttempt time.Time
)

func widgetsConfigPath() string { return filepath.Join(ConfigDir(), "widgets.json") }
func todosPath() string         { return filepath.Join(ConfigDir(), "todos.json") }
func notesPath() string         { return filepath.Join(ConfigDir(), "notes.txt") }

// The ensure*Locked helpers lazy-load on first use so ToggleWidget
// etc. work even if called before InitWidgets. Callers hold widgetMu.
func ensureWidgetConfigLocked() {
	if !widgetCfgLoaded {
		widgetCfg = LoadWidgetConfig(widgetsConfigPath())
		widgetCfgLoaded = true
	}
}

func ensureTodosLocked() {
	if !widgetTodosLoaded {
		widgetTodos = LoadTodos(todosPath())
		widgetTodosLoaded = true
	}
}

func ensureNotesLocked() {
	if !widgetNotesLoaded {
		widgetNotes = LoadNotes(notesPath())
		widgetNotesLoaded = true
	}
}

func saveWidgetConfigLocked() { _ = SaveWidgetConfig(widgetsConfigPath(), widgetCfg) }
func saveTodosLocked()        { _ = SaveTodos(todosPath(), widgetTodos) }
func saveNotesLocked()        { _ = SaveNotes(notesPath(), widgetNotes) }

func repaintWidget(name string) {
	if widgetPlatformRepaint != nil {
		widgetPlatformRepaint(name)
	}
}

// InitWidgets loads state and shows every enabled widget plus the
// island (per widgets.json). Call once from the UI thread after the
// main window exists; safe to call again (windows are synced, not
// duplicated).
func InitWidgets() {
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	ensureTodosLocked()
	ensureNotesLocked()
	widgetMu.Unlock()
	if widgetPlatformInit != nil {
		widgetPlatformInit()
	}
	maybeRequestWeather(false)
}

// ShutdownWidgets persists everything and destroys the widget and
// island windows. Call from the app's shutdown path.
func ShutdownWidgets() {
	widgetMu.Lock()
	if widgetCfgLoaded {
		saveWidgetConfigLocked()
	}
	if widgetTodosLoaded {
		saveTodosLocked()
	}
	if widgetNotesLoaded {
		saveNotesLocked()
	}
	widgetMu.Unlock()
	if widgetPlatformShutdown != nil {
		widgetPlatformShutdown()
	}
}

// ToggleWidget flips one desktop widget (clock/calendar/todo/notes/
// pomodoro/sysmon/countdown/weather) and persists the switch.
// Unknown ids are ignored.
func ToggleWidget(name string) {
	if !isDesktopWidget(name) {
		return
	}
	SetWidgetEnabled(name, !WidgetEnabled(name))
}

// SetWidgetEnabled sets one widget switch explicitly (profile
// application) and persists it.
func SetWidgetEnabled(name string, on bool) {
	if !isDesktopWidget(name) {
		return
	}
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	widgetCfg.Enabled[name] = on
	saveWidgetConfigLocked()
	widgetMu.Unlock()
	if widgetPlatformApply != nil {
		widgetPlatformApply()
	}
	if on && name == WidgetWeather {
		maybeRequestWeather(false)
	}
}

func WidgetEnabled(name string) bool {
	if !isDesktopWidget(name) {
		return false
	}
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureWidgetConfigLocked()
	return widgetCfg.EnabledFor(name)
}

// ToggleIsland flips the Dynamic Island and persists the switch.
func ToggleIsland() { SetIslandEnabled(!IslandEnabled()) }

func SetIslandEnabled(on bool) {
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	widgetCfg.IslandOn = &on
	saveWidgetConfigLocked()
	widgetMu.Unlock()
	if widgetPlatformApply != nil {
		widgetPlatformApply()
	}
}

func IslandEnabled() bool {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureWidgetConfigLocked()
	return widgetCfg.IslandEnabled()
}

// WidgetPosition returns the persisted position of a widget, if the
// user has dragged it before.
func WidgetPosition(name string) (int32, int32, bool) {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureWidgetConfigLocked()
	pos, ok := widgetCfg.Positions[name]
	return pos.X, pos.Y, ok
}

// SetWidgetPosition persists a dragged position (widgets.json).
func SetWidgetPosition(name string, x, y int32) {
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	widgetCfg.Positions[name] = WidgetPos{X: x, Y: y}
	saveWidgetConfigLocked()
	widgetMu.Unlock()
}

// ---- Todo / notes / countdown / weather accessors ----

// Todos returns a copy of the todo list.
func Todos() []TodoItem {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureTodosLocked()
	return append([]TodoItem(nil), widgetTodos...)
}

func AddTodo(text string) bool {
	widgetMu.Lock()
	ensureTodosLocked()
	var ok bool
	widgetTodos, ok = AddTodoItem(widgetTodos, text, time.Now())
	if ok {
		saveTodosLocked()
	}
	widgetMu.Unlock()
	if ok {
		repaintWidget(WidgetTodo)
		repaintWidget("island")
	}
	return ok
}

func ToggleTodo(id int64) bool {
	widgetMu.Lock()
	ensureTodosLocked()
	var ok bool
	widgetTodos, ok = ToggleTodoItem(widgetTodos, id)
	if ok {
		saveTodosLocked()
	}
	widgetMu.Unlock()
	if ok {
		repaintWidget(WidgetTodo)
		repaintWidget("island")
	}
	return ok
}

func DeleteTodo(id int64) bool {
	widgetMu.Lock()
	ensureTodosLocked()
	var ok bool
	widgetTodos, ok = DeleteTodoItem(widgetTodos, id)
	if ok {
		saveTodosLocked()
	}
	widgetMu.Unlock()
	if ok {
		repaintWidget(WidgetTodo)
		repaintWidget("island")
	}
	return ok
}

func PendingTodoCount() int {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureTodosLocked()
	return PendingTodos(widgetTodos)
}

func Notes() string {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureNotesLocked()
	return widgetNotes
}

func SetNotes(text string) {
	widgetMu.Lock()
	ensureNotesLocked()
	widgetNotes = text
	saveNotesLocked()
	widgetMu.Unlock()
	repaintWidget(WidgetNotes)
}

// Countdown returns the configured title and target date string.
func Countdown() (title, target string) {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureWidgetConfigLocked()
	return widgetCfg.Countdown, widgetCfg.TargetDate
}

// SetCountdown persists title + target (YYYY-MM-DD). An unparsable
// target is rejected and nothing changes.
func SetCountdown(title, target string) bool {
	if _, err := ParseCountdownDate(target); err != nil {
		return false
	}
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	if strings.TrimSpace(title) != "" {
		widgetCfg.Countdown = strings.TrimSpace(title)
	}
	widgetCfg.TargetDate = strings.TrimSpace(target)
	saveWidgetConfigLocked()
	widgetMu.Unlock()
	repaintWidget(WidgetCountdown)
	return true
}

// WeatherLocation returns the configured city/coords.
func WeatherLocation() (city string, lat, lon float64) {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	ensureWidgetConfigLocked()
	return widgetCfg.City, widgetCfg.Latitude, widgetCfg.Longitude
}

// SetWeatherLocation persists a new location, drops the cached
// reading (it belongs to the old place) and refetches if the
// weather widget is on.
func SetWeatherLocation(city string, lat, lon float64) {
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	widgetCfg.City = city
	widgetCfg.Latitude = lat
	widgetCfg.Longitude = lon
	widgetCfg = widgetCfg.Normalized()
	saveWidgetConfigLocked()
	widgetWeather = WeatherInfo{}
	widgetWeatherFailed = false
	widgetWeatherLastAttempt = time.Time{}
	widgetMu.Unlock()
	repaintWidget(WidgetWeather)
	maybeRequestWeather(true)
}

// Weather returns the last real reading and whether the most recent
// fetch attempt failed (offline). info.OK is false until the first
// successful fetch: the UI must show 天气不可用， never invented data.
func Weather() (info WeatherInfo, failed bool) {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	return widgetWeather, widgetWeatherFailed
}

// RefreshWeather forces a refetch (weather widget's refresh button),
// bypassing the cache but not an in-flight request.
func RefreshWeather() { maybeRequestWeather(true) }

// maybeRequestWeather starts an async fetch when the weather widget
// is enabled and the cache is stale (or force is set). The fetch
// runs on its own goroutine; completion repaints via the platform
// hook, which posts back to the UI thread.
func maybeRequestWeather(force bool) {
	widgetMu.Lock()
	ensureWidgetConfigLocked()
	if !widgetCfg.EnabledFor(WidgetWeather) || widgetWeatherFetching {
		widgetMu.Unlock()
		return
	}
	now := time.Now()
	if !force {
		if widgetWeather.OK && now.Sub(widgetWeather.FetchedAt) < WeatherCacheTTL {
			widgetMu.Unlock()
			return
		}
		if widgetWeatherFailed &&
			now.Sub(widgetWeatherLastAttempt) < weatherRetryInterval {
			widgetMu.Unlock()
			return
		}
	}
	widgetWeatherFetching = true
	widgetWeatherLastAttempt = now
	city, lat, lon := widgetCfg.City, widgetCfg.Latitude, widgetCfg.Longitude
	widgetMu.Unlock()

	go func() {
		info, err := FetchWeather(lat, lon, city)
		widgetMu.Lock()
		widgetWeatherFetching = false
		if err != nil {
			// Keep any previous real reading with its timestamp;
			// the widget shows 天气不可用 only when there is no
			// reading at all, and marks stale data as such.
			widgetWeatherFailed = true
		} else {
			widgetWeather = info
			widgetWeatherFailed = false
		}
		widgetMu.Unlock()
		repaintWidget(WidgetWeather)
		repaintWidget("island")
	}()
}

// ---- Pomodoro accessors ----

// PomodoroState returns a snapshot for painting (widget + island).
func PomodoroState() Pomodoro {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	return widgetPomo
}

func PomodoroToggle() {
	widgetMu.Lock()
	widgetPomo.Toggle()
	widgetPomoLast = time.Now()
	widgetMu.Unlock()
	repaintWidget(WidgetPomodoro)
	repaintWidget("island")
}

func PomodoroReset() {
	widgetMu.Lock()
	widgetPomo.Reset()
	widgetPomoLast = time.Now()
	widgetMu.Unlock()
	repaintWidget(WidgetPomodoro)
	repaintWidget("island")
}

// advancePomodoro is called by the widget/island 1s timers. It
// measures real elapsed time since the previous call, so having two
// timers tick (widget + island) never double-advances: the first
// call consumes the interval, the second sees ~0. A completion
// event is returned exactly once, to the caller that crossed zero,
// which beeps/flashes. Paused time never accumulates.
func advancePomodoro(now time.Time) PomodoroEvent {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	if !widgetPomo.Running {
		widgetPomoLast = now
		return PomodoroNoEvent
	}
	if widgetPomoLast.IsZero() {
		widgetPomoLast = now
		return PomodoroNoEvent
	}
	dt := now.Sub(widgetPomoLast)
	widgetPomoLast = now
	ev := widgetPomo.Tick(dt)
	if ev != PomodoroNoEvent {
		widgetPomoFlashUntil = now.Add(4 * time.Second)
	}
	return ev
}

// pomodoroFlashing reports the post-completion flash window; the
// painters alternate the border while it lasts.
func pomodoroFlashing(now time.Time) bool {
	widgetMu.Lock()
	defer widgetMu.Unlock()
	return now.Before(widgetPomoFlashUntil)
}

// ---- Media / volume keys ----
//
// Implemented in media_windows.go via SendInput (VK_MEDIA_* /
// VK_VOLUME_*), which every media player and the Windows volume
// mixer honour. No-ops on non-Windows builds.

const (
	vkVolumeMute     = 0xAD
	vkVolumeDown     = 0xAE
	vkVolumeUp       = 0xAF
	vkMediaNextTrack = 0xB0
	vkMediaPrevTrack = 0xB1
	vkMediaStop      = 0xB2
	vkMediaPlayPause = 0xB3
)

func sendMediaKey(vk uint16) {
	if mediaKeyHook != nil {
		mediaKeyHook(vk)
	}
}

func MediaPlayPause() { sendMediaKey(vkMediaPlayPause) }
func MediaNext()      { sendMediaKey(vkMediaNextTrack) }
func MediaPrev()      { sendMediaKey(vkMediaPrevTrack) }
func MediaStop()      { sendMediaKey(vkMediaStop) }
func VolumeUp()       { sendMediaKey(vkVolumeUp) }
func VolumeDown()     { sendMediaKey(vkVolumeDown) }
func VolumeMute()     { sendMediaKey(vkVolumeMute) }
