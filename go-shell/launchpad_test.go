package main

import (
	"encoding/binary"
	"testing"
	utf16pkg "unicode/utf16"
)

func names(items []LaunchItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name
	}
	return out
}

func TestPinyinInitials(t *testing.T) {
	cases := map[string]string{
		"微信":                 "wx",
		"企业微信":               "qywx",
		"钉钉":                 "dd",
		"飞书":                 "fs",
		"腾讯会议":               "txhy",
		"网易云音乐":              "wyyyy", // 乐=yue in 音乐
		"QQ音乐":               "qqyy",
		"哔哩哔哩":               "blbl",
		"文件资源管理器":            "wjzyglq",
		"开始菜单":               "kscd",
		"回收站":                "hsz",
		"关机":                 "gj",
		"重启":                 "zq", // 重=zhong; "cq" still finds it via keywords
		"睡眠":                 "sm",
		"任务管理器":              "rwglq",
		"控制面板":               "kzmb",
		"命令提示符":              "mltsf",
		"远程桌面":               "yczm",
		"百度网盘":               "bdwp",
		"支付宝":                "zfb",
		"美团外卖":               "mtwm",
		"Visual Studio Code": "visualstudiocode",
		"":                   "",
	}
	for in, want := range cases {
		if got := PinyinInitials(in); got != want {
			t.Errorf("PinyinInitials(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchRankingPrefixInitialsSubstringSubsequence(t *testing.T) {
	items := []LaunchItem{
		{Name: "腾讯会议", Source: SourceStartMenu},
		{Name: "微信", Source: SourceStartMenu},
		{Name: "微云", Source: SourceStartMenu},
		{Name: "企业微信", Source: SourceStartMenu},
		{Name: "WPS Office", Source: SourceStartMenu},
	}
	// "wx": 微信 initials exact (tier initials) before 企业微信
	// (initials substring -> substring tier).
	got := names(SearchLaunchItems(items, "wx"))
	if len(got) < 2 || got[0] != "微信" || got[1] != "企业微信" {
		t.Fatalf("search wx = %v, want 微信 before 企业微信", got)
	}
	// Chinese prefix beats substring: 微云/微信 （前缀） before 企业微信.
	got = names(SearchLaunchItems(items, "微"))
	if len(got) != 3 || got[2] != "企业微信" {
		t.Fatalf("search 微 = %v, want 企业微信 last", got)
	}
	// Prefix beats pinyin initials: query "w" -> WPS (name prefix)
	// before 微信 (initials prefix).
	got = names(SearchLaunchItems(items, "w"))
	if len(got) == 0 || got[0] != "WPS Office" {
		t.Fatalf("search w = %v, want WPS Office first", got)
	}
	// Subsequence: "wpsof" is a subsequence of "wpsoffice" but not a
	// substring... it is a prefix; use "wpo" instead.
	got = names(SearchLaunchItems(items, "wpo"))
	if len(got) != 1 || got[0] != "WPS Office" {
		t.Fatalf("search wpo = %v, want [WPS Office]", got)
	}
	// No match.
	if got := SearchLaunchItems(items, "zzzz"); len(got) != 0 {
		t.Fatalf("search zzzz = %v, want none", got)
	}
	// Empty query keeps merged order.
	got = names(SearchLaunchItems(items, "  "))
	if len(got) != len(items) || got[0] != "腾讯会议" {
		t.Fatalf("empty search = %v, want original order", got)
	}
}

func TestSearchSystemEntries(t *testing.T) {
	items := MergeLaunchItems(
		[]LaunchItem{{Name: "微信", Path: `C:\Apps\WeChat.lnk`, Source: SourceStartMenu}},
		SystemLaunchItems(),
	)
	for query, want := range map[string]string{
		"关机":       "关机",
		"gj":       "关机",
		"shutdown": "关机",
		"重启":       "重启",
		"cq":       "重启",
		"睡眠":       "睡眠",
		"设置":       "设置",
		"sz":       "设置",
		"回收站":      "回收站",
		"hsz":      "回收站",
		"explorer": "文件资源管理器",
		"开始":       "开始菜单",
	} {
		got := SearchLaunchItems(items, query)
		if len(got) == 0 || got[0].Name != want {
			t.Errorf("search %q = %v, want %q first", query, names(got), want)
		}
	}
}

func TestMergeLaunchItemsDedupe(t *testing.T) {
	pinned := []LaunchItem{
		{Name: "WeChat", Path: `C:\Program Files\Tencent\WeChat\WeChat.exe`, Source: SourcePinned},
	}
	running := []LaunchItem{
		{Name: "微信", Path: `c:\program files\tencent\wechat\wechat.exe`, Source: SourceRunning, Window: 42},
		{Name: "记事本", Path: `C:\Windows\notepad.exe`, Source: SourceRunning, Window: 7},
	}
	startMenu := []LaunchItem{
		// Same app via shortcut whose target is the pinned exe.
		{Name: "微信", Path: `C:\ProgramData\...\Programs\微信.lnk`,
			TargetPath: `C:\Program Files\Tencent\WeChat\WeChat.exe`, Source: SourceStartMenu},
		// User + public Start Menu duplicates (same name).
		{Name: "画图", Path: `C:\Users\a\...\Programs\画图.lnk`, Source: SourceStartMenu},
		{Name: "画图", Path: `C:\ProgramData\...\Programs\画图.lnk`, Source: SourceStartMenu},
		{Name: "计算器", Path: `C:\ProgramData\...\Programs\计算器.lnk`, Source: SourceStartMenu},
	}
	items := MergeLaunchItems(pinned, running, startMenu, SystemLaunchItems())
	// 微信（merged x3) + 记事本 + 画图 + 计算器 + 7 system = 11.
	if len(items) != 11 {
		t.Fatalf("merged %d items %v, want 11", len(items), names(items))
	}
	wx := items[0]
	if !wx.Pinned || !wx.Running || wx.Window != 42 {
		t.Fatalf("merged 微信 = %+v, want pinned+running with window", wx)
	}
	if wx.Name != "微信" {
		t.Fatalf("merged 微信 name = %q, want friendly Start Menu name", wx.Name)
	}
	// System 设置 absorbs a same-named Start Menu shortcut: one entry,
	// carrying the system action.
	items = MergeLaunchItems(
		[]LaunchItem{{Name: "设置", Path: `C:\...\设置.lnk`, Source: SourceStartMenu}},
		SystemLaunchItems(),
	)
	count := 0
	for _, it := range items {
		if it.Name == "设置" {
			count++
			if it.Action != ActionSettings || it.Source != SourceSystem {
				t.Fatalf("merged 设置 = %+v, want system settings entry", it)
			}
		}
	}
	if count != 1 {
		t.Fatalf("设置 count = %d in %v, want one deduped entry", count, names(items))
	}
}

func TestRunningDisplayName(t *testing.T) {
	cases := []struct{ title, exe, want string }{
		{"文档1 - Microsoft Word", `C:\Office\WINWORD.EXE`, "Microsoft Word"},
		{"微信", `C:\WeChat.exe`, "微信"},
		{"GitHub - Google Chrome", `C:\chrome.exe`, "Google Chrome"},
		{"", `C:\Windows\System32\notepad.exe`, "notepad"},
	}
	for _, c := range cases {
		if got := RunningDisplayName(c.title, c.exe); got != c.want {
			t.Errorf("RunningDisplayName(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

func TestIsUninstallShortcut(t *testing.T) {
	for _, n := range []string{"卸载微信", "Uninstall Foo", "unins000"} {
		if !IsUninstallShortcut(n) {
			t.Errorf("%q should be filtered", n)
		}
	}
	for _, n := range []string{"微信", "Visual Studio Code"} {
		if IsUninstallShortcut(n) {
			t.Errorf("%q should not be filtered", n)
		}
	}
}

func TestMoveSelection(t *testing.T) {
	// 10 items, 4 columns: rows [0 1 2 3] [4 5 6 7] [8 9]
	cases := []struct{ sel, dx, dy, want int }{
		{0, 1, 0, 1},
		{0, -1, 0, 0},
		{0, 0, 1, 4},
		{5, 0, -1, 1},
		{9, 1, 0, 9},
		{9, 0, 1, 9},
		{8, 0, -1, 4},
		{-1, 0, 0, 0},
	}
	for _, c := range cases {
		if got := MoveSelection(c.sel, 4, 10, c.dx, c.dy); got != c.want {
			t.Errorf("MoveSelection(%d,4,10,%d,%d) = %d, want %d",
				c.sel, c.dx, c.dy, got, c.want)
		}
	}
	if got := MoveSelection(0, 4, 0, 1, 0); got != -1 {
		t.Errorf("empty grid selection = %d, want -1", got)
	}
}

// buildLnk synthesizes a minimal .lnk with a LinkInfo LocalBasePath.
func buildLnk(target string, unicodePath bool) []byte {
	header := make([]byte, 76)
	binary.LittleEndian.PutUint32(header[0:4], 0x4C)
	binary.LittleEndian.PutUint32(header[20:24], 0x2) // HasLinkInfo
	infoHeader := 0x1C
	if unicodePath {
		infoHeader = 0x24
	}
	ansi := append([]byte(target), 0)
	var uni []byte
	for _, u := range utf16pkg.Encode([]rune(target)) {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], u)
		uni = append(uni, b[:]...)
	}
	uni = append(uni, 0, 0)
	infoSize := infoHeader + len(ansi) + len(uni)
	info := make([]byte, infoSize)
	binary.LittleEndian.PutUint32(info[0:4], uint32(infoSize))
	binary.LittleEndian.PutUint32(info[4:8], uint32(infoHeader))
	binary.LittleEndian.PutUint32(info[8:12], 0x1) // VolumeIDAndLocalBasePath
	binary.LittleEndian.PutUint32(info[16:20], uint32(infoHeader))
	copy(info[infoHeader:], ansi)
	if unicodePath {
		uniOff := infoHeader + len(ansi)
		binary.LittleEndian.PutUint32(info[28:32], uint32(uniOff))
		copy(info[uniOff:], uni)
	}
	return append(header, info...)
}

func TestParseLnkTarget(t *testing.T) {
	target := `C:\Program Files\Tencent\WeChat\WeChat.exe`
	if got := ParseLnkTarget(buildLnk(target, false)); got != target {
		t.Errorf("ANSI lnk target = %q, want %q", got, target)
	}
	uniTarget := `C:\应用\微信\WeChat.exe`
	if got := ParseLnkTarget(buildLnk(uniTarget, true)); got != uniTarget {
		t.Errorf("Unicode lnk target = %q, want %q", got, uniTarget)
	}
	if got := ParseLnkTarget([]byte("not a shortcut")); got != "" {
		t.Errorf("garbage lnk target = %q, want empty", got)
	}
	if got := ParseLnkTarget(nil); got != "" {
		t.Errorf("nil lnk target = %q, want empty", got)
	}
}
