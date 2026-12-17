package main

import "testing"

func TestProfilesCatalogComplete(t *testing.T) {
	profiles := Profiles()
	if len(profiles) != 4 {
		t.Fatalf("want 4 profiles, got %d", len(profiles))
	}
	wantIDs := []string{ProfileDaily, ProfileWork, ProfileGaming, ProfileMinimal}
	wantNames := []string{"日常", "工作", "游戏", "极简"}
	seen := map[string]bool{}
	for i, p := range profiles {
		if p.ID != wantIDs[i] || p.Name != wantNames[i] {
			t.Fatalf("profile %d = %q/%q, want %q/%q", i, p.ID, p.Name, wantIDs[i], wantNames[i])
		}
		if seen[p.ID] {
			t.Fatalf("duplicate profile id %q", p.ID)
		}
		seen[p.ID] = true
		if p.Description == "" {
			t.Fatalf("profile %q has no description", p.ID)
		}
		if err := p.Validate(); err != nil {
			t.Fatalf("profile %q invalid: %v", p.ID, err)
		}
		// Wallpaper must be a real built-in style, theme a known id.
		if WallpaperIndex(p.WallpaperStyleID) < 0 {
			t.Fatalf("profile %q wallpaper %q not in WallpaperStyles", p.ID, p.WallpaperStyleID)
		}
		// Widget set must cover exactly the known widgets.
		if len(p.Widgets) != len(WidgetIDs()) {
			t.Fatalf("profile %q widgets=%v, want exactly %v", p.ID, p.Widgets, WidgetIDs())
		}
		for _, id := range WidgetIDs() {
			if _, ok := p.Widgets[id]; !ok {
				t.Fatalf("profile %q missing widget %q", p.ID, id)
			}
		}
	}
}

func TestProfileSwitchIntent(t *testing.T) {
	byID := map[string]Profile{}
	for _, p := range Profiles() {
		byID[p.ID] = p
	}

	daily := byID[ProfileDaily]
	if !daily.OrganizerEnabled || !daily.DesktopIconsHidden || !daily.DockAutoHide ||
		!daily.DockOnly || !daily.DynamicIslandEnabled {
		t.Fatalf("daily switches off intent: %+v", daily)
	}

	work := byID[ProfileWork]
	if !work.OrganizerEnabled || work.DockAutoHide || work.DockOnly {
		t.Fatalf("work should keep organizer on, Dock+taskbar resident: %+v", work)
	}
	if !work.Widgets[WidgetTodo] || !work.Widgets[WidgetCalendar] {
		t.Fatalf("work widgets should include todo+calendar: %v", work.Widgets)
	}

	gaming := byID[ProfileGaming]
	if gaming.OrganizerEnabled || !gaming.DesktopIconsHidden || !gaming.DockOnly {
		t.Fatalf("gaming switches off intent: %+v", gaming)
	}
	if gaming.Widgets[WidgetTodo] || gaming.Widgets[WidgetWeather] ||
		!gaming.Widgets[WidgetClock] || !gaming.Widgets[WidgetSysmon] {
		t.Fatalf("gaming widgets should be clock+sysmon only: %v", gaming.Widgets)
	}
	// Theme ids must be real built-in themes (theme.go), wallpaper
	// ids real styles, widget ids the real desktop set.
	for _, p := range Profiles() {
		if _, ok := ThemeByID(p.ThemeID); !ok {
			t.Fatalf("profile %q theme %q not in Themes", p.ID, p.ThemeID)
		}
	}
	if len(WidgetIDs()) != 8 {
		t.Fatalf("want 8 desktop widgets, got %v", WidgetIDs())
	}
	if _, ok := byID[ProfileDaily].Widgets["music"]; ok {
		t.Fatal("music widget no longer exists and must not appear")
	}

	minimal := byID[ProfileMinimal]
	if minimal.OrganizerEnabled || !minimal.DesktopIconsHidden || !minimal.DockAutoHide ||
		!minimal.DockOnly || minimal.DynamicIslandEnabled {
		t.Fatalf("minimal switches off intent: %+v", minimal)
	}
	for id, on := range minimal.Widgets {
		if on {
			t.Fatalf("minimal widget %q should be off", id)
		}
	}
}

func TestProfileByID(t *testing.T) {
	for _, want := range Profiles() {
		got, ok := ProfileByID(want.ID)
		if !ok || got.ID != want.ID || got.Name != want.Name {
			t.Fatalf("ProfileByID(%q)=%+v,%v", want.ID, got, ok)
		}
	}
	if _, ok := ProfileByID("nope"); ok {
		t.Fatal("unknown id must not resolve")
	}
	if _, ok := ProfileByID(""); ok {
		t.Fatal("empty id must not resolve")
	}
}

func TestProfilesAreDeepCopies(t *testing.T) {
	first := Profiles()
	first[0].Widgets[WidgetClock] = !first[0].Widgets[WidgetClock]
	first[0].Name = "改掉"

	again, ok := ProfileByID(ProfileDaily)
	if !ok {
		t.Fatal("daily missing")
	}
	if again.Name != "日常" {
		t.Fatalf("catalog mutated via returned copy: name=%q", again.Name)
	}
	orig := Profiles()[0]
	if again.Widgets[WidgetClock] != orig.Widgets[WidgetClock] {
		t.Fatal("catalog widget map mutated via returned copy")
	}
}

func TestProfileValidateRejectsBad(t *testing.T) {
	good, _ := ProfileByID(ProfileDaily)

	bad := good.clone()
	bad.ID = ""
	if err := bad.Validate(); err == nil {
		t.Fatal("empty id must fail validation")
	}

	bad = good.clone()
	bad.ThemeID = "no-such-theme"
	if err := bad.Validate(); err == nil {
		t.Fatal("unknown theme must fail validation")
	}

	bad = good.clone()
	bad.WallpaperStyleID = "no-such-wallpaper"
	if err := bad.Validate(); err == nil {
		t.Fatal("unknown wallpaper must fail validation")
	}

	bad = good.clone()
	delete(bad.Widgets, WidgetClock)
	if err := bad.Validate(); err == nil {
		t.Fatal("missing widget position must fail validation")
	}

	bad = good.clone()
	bad.Widgets["hologram"] = true
	if err := bad.Validate(); err == nil {
		t.Fatal("unknown widget must fail validation")
	}

	bad = good.clone()
	bad.OrganizerEnabled = true
	bad.DesktopIconsHidden = false
	if err := bad.Validate(); err == nil {
		t.Fatal("organizer without hidden icons must fail validation")
	}
}
