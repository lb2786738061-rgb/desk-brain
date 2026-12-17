package main

// Built-in usage profiles （日常 / 工作 / 游戏 / 极简）.
//
// Pure data + validation, stdlib only. A Profile is a bundle of
// switch positions; applying one is the coordinator's job, wiring
// each field to the existing toggles at integration time:
//
//	OrganizerEnabled    -> Settings.OrganizerEnabled   (toggleOrganizer)
//	DesktopIconsHidden  -> Settings.DesktopIconsHidden (toggleDesktopIcons)
//	DockAutoHide        -> Settings.DockAutoHide       (toggleDockAutoHide)
//	DockOnly            -> Settings.DockOnly           (toggleDockOnly)
//	DynamicIslandEnabled-> SetIslandEnabled / IslandEnabled
//	Widgets             -> SetWidgetEnabled / WidgetEnabled (widgets.json)
//	ThemeID             -> SetTheme / CurrentTheme (theme.go Themes)
//	WallpaperStyleID    -> Settings.WallpaperStyle     (WallpaperStyles)
//
// Every ID names a real entry of the live catalogues: ThemeID is one
// of theme.go's Themes, Widgets covers exactly DesktopWidgetIDs(),
// and WallpaperStyleID is one of WallpaperStyles. applyProfile in
// integrate_windows.go wires a profile to the shell toggles.

import (
	"fmt"
	"sort"
	"strings"
)

// Profile IDs.
const (
	ProfileDaily   = "daily"
	ProfileWork    = "work"
	ProfileGaming  = "gaming"
	ProfileMinimal = "minimal"
)

// Theme IDs a profile may select: the real built-in ids from
// theme.go's Themes catalogue.
const (
	ThemeDeepSea = "deep-sea"
	ThemeAurora  = "aurora"
	ThemeSakura  = "sakura"
	ThemeCyber   = "cyber"
	ThemeSunset  = "sunset"
	ThemeForest  = "forest"
	ThemeSnow    = "snow"
)

// Widget IDs a profile may switch on or off. WidgetPomodoro /
// WidgetSysmon / WidgetCountdown are declared in widgets.go; the
// full set is DesktopWidgetIDs() there.
const (
	WidgetClock    = "clock"
	WidgetTodo     = "todo"
	WidgetNotes    = "notes"
	WidgetWeather  = "weather"
	WidgetCalendar = "calendar"
)

// ThemeIDs returns every built-in theme id (theme.go's Themes), in
// catalogue order.
func ThemeIDs() []string {
	ids := make([]string, len(Themes))
	for i, t := range Themes {
		ids[i] = t.ID
	}
	return ids
}

// WidgetIDs returns every desktop widget id a profile must take a
// position on (each profile's Widgets map covers exactly this set):
// clock / calendar / todo / notes / pomodoro / sysmon / countdown /
// weather.
func WidgetIDs() []string {
	return DesktopWidgetIDs()
}

// Profile is one named bundle of switch positions.
type Profile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`

	OrganizerEnabled     bool            `json:"organizerEnabled"`     // 桌面整理（分区）
	DesktopIconsHidden   bool            `json:"desktopIconsHidden"`   // 隐藏桌面图标
	DockAutoHide         bool            `json:"dockAutoHide"`         // Dock 自动隐藏
	DockOnly             bool            `json:"dockOnly"`             // 只留 Dock（隐藏任务栏）
	DynamicIslandEnabled bool            `json:"dynamicIslandEnabled"` // 灵动岛
	Widgets              map[string]bool `json:"widgets"`              // 组件开关集合
	ThemeID              string          `json:"themeId"`
	WallpaperStyleID     string          `json:"wallpaperStyleId"`
}

func widgetSet(on ...string) map[string]bool {
	set := map[string]bool{}
	for _, id := range WidgetIDs() {
		set[id] = false
	}
	for _, id := range on {
		set[id] = true
	}
	return set
}

// builtinProfiles is the catalog. Profiles() hands out deep copies,
// so callers can tweak a copy without corrupting the catalog.
var builtinProfiles = []Profile{
	{
		ID: ProfileDaily, Name: "日常",
		Description:          "整理桌面、只留 Dock，常用组件都开着，适合每天随手用。",
		OrganizerEnabled:     true,
		DesktopIconsHidden:   true,
		DockAutoHide:         true,
		DockOnly:             true,
		DynamicIslandEnabled: true,
		Widgets:              widgetSet(WidgetClock, WidgetCalendar, WidgetTodo, WidgetNotes, WidgetCountdown, WidgetWeather),
		ThemeID:              ThemeDeepSea,
		WallpaperStyleID:     "aurora",
	},
	{
		ID: ProfileWork, Name: "工作",
		Description:          "桌面分区整理，任务栏和 Dock 都常驻，待办/日历/便签在手边。",
		OrganizerEnabled:     true,
		DesktopIconsHidden:   true,
		DockAutoHide:         false,
		DockOnly:             false,
		DynamicIslandEnabled: true,
		Widgets:              widgetSet(WidgetClock, WidgetCalendar, WidgetTodo, WidgetNotes, WidgetPomodoro, WidgetCountdown),
		ThemeID:              ThemeForest,
		WallpaperStyleID:     "contour",
	},
	{
		ID: ProfileGaming, Name: "游戏",
		Description:          "桌面清空、只留自动隐藏的 Dock，灵动岛（媒体控制）和系统监控保留，其余关掉不打扰。",
		OrganizerEnabled:     false,
		DesktopIconsHidden:   true,
		DockAutoHide:         true,
		DockOnly:             true,
		DynamicIslandEnabled: true,
		Widgets:              widgetSet(WidgetClock, WidgetSysmon),
		ThemeID:              ThemeCyber,
		WallpaperStyleID:     "cybergrid",
	},
	{
		ID: ProfileMinimal, Name: "极简",
		Description:          "桌面什么都不留，只有一排自动隐藏的 Dock，组件和灵动岛全关。",
		OrganizerEnabled:     false,
		DesktopIconsHidden:   true,
		DockAutoHide:         true,
		DockOnly:             true,
		DynamicIslandEnabled: false,
		Widgets:              widgetSet(),
		ThemeID:              ThemeSnow,
		WallpaperStyleID:     "snowpeak",
	},
}

func (p Profile) clone() Profile {
	out := p
	if p.Widgets != nil {
		out.Widgets = make(map[string]bool, len(p.Widgets))
		for k, v := range p.Widgets {
			out.Widgets[k] = v
		}
	}
	return out
}

// Profiles returns the four built-in profiles in display order
// （日常 / 工作 / 游戏 / 极简）, as deep copies.
func Profiles() []Profile {
	out := make([]Profile, len(builtinProfiles))
	for i, p := range builtinProfiles {
		out[i] = p.clone()
	}
	return out
}

// ProfileByID looks up a built-in profile by id ("daily", "work",
// "gaming", "minimal"). The second result is false for unknown ids.
func ProfileByID(id string) (Profile, bool) {
	id = strings.TrimSpace(id)
	for _, p := range builtinProfiles {
		if p.ID == id {
			return p.clone(), true
		}
	}
	return Profile{}, false
}

// Validate checks a profile for internal consistency: ids and names
// present, theme and wallpaper known, the widget set covering exactly
// WidgetIDs(), and no contradictory switches. The organizer replaces
// the desktop icons with fences, so OrganizerEnabled without
// DesktopIconsHidden is contradictory (the settings window already
// treats organizer-on as icons-hidden).
func (p Profile) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return fmt.Errorf("方案缺少 id")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("方案 %q 缺少名称", p.ID)
	}
	themeKnown := false
	for _, id := range ThemeIDs() {
		if p.ThemeID == id {
			themeKnown = true
			break
		}
	}
	if !themeKnown {
		return fmt.Errorf("方案 %q 的主题 %q 不存在", p.ID, p.ThemeID)
	}
	if WallpaperIndex(p.WallpaperStyleID) < 0 {
		return fmt.Errorf("方案 %q 的壁纸风格 %q 不存在", p.ID, p.WallpaperStyleID)
	}
	known := map[string]bool{}
	for _, id := range WidgetIDs() {
		known[id] = true
		if _, ok := p.Widgets[id]; !ok {
			return fmt.Errorf("方案 %q 没有说明组件 %q 开还是关", p.ID, id)
		}
	}
	extra := []string{}
	for id := range p.Widgets {
		if !known[id] {
			extra = append(extra, id)
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		return fmt.Errorf("方案 %q 含有不认识的组件 %q", p.ID, extra[0])
	}
	if p.OrganizerEnabled && !p.DesktopIconsHidden {
		return fmt.Errorf("方案 %q 开了桌面整理却没隐藏桌面图标，两者矛盾", p.ID)
	}
	return nil
}
