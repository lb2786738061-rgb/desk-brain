package main

import "testing"

func TestClassifyDesktopItem(t *testing.T) {
	cases := []struct {
		name  string
		isDir bool
		want  Category
	}{
		{"报告.docx", false, CatDocuments},
		{"表格.wps", false, CatDocuments},
		{"数据.et", false, CatDocuments},
		{"演示.dps", false, CatDocuments},
		{"照片.JPG", false, CatImages},
		{"录像.mp4", false, CatVideos},
		{"音乐.flac", false, CatAudio},
		{"备份.zip", false, CatArchives},
		{"setup.exe", false, CatPrograms},
		{"微信.lnk", false, CatShortcuts},
		{"网站.url", false, CatShortcuts},
		{"项目文件夹", true, CatFolders},
		{"奇怪.xyz", false, CatOther},
		{"无扩展名", false, CatOther},
	}
	for _, c := range cases {
		if got := ClassifyDesktopItem(c.name, c.isDir); got != c.want {
			t.Errorf("ClassifyDesktopItem(%q, %v) = %q, want %q", c.name, c.isDir, got, c.want)
		}
	}
}

func TestFenceGrouping(t *testing.T) {
	if g := FenceGroupFor(CatShortcuts); g.ID != "apps" {
		t.Errorf("shortcuts group = %q, want apps", g.ID)
	}
	if g := FenceGroupFor(CatFolders); g.ID != "other" {
		t.Errorf("folders group = %q, want other", g.ID)
	}
	entries := []DesktopEntry{
		{Name: "b.lnk", Display: "b", GroupID: "apps"},
		{Name: "a.exe", Display: "a", GroupID: "apps"},
		{Name: "x.docx", Display: "x", GroupID: "documents"},
	}
	groups := GroupDesktopEntries(entries)
	if len(groups) != 2 || groups[0].Group.ID != "apps" || groups[1].Group.ID != "documents" {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[0].Items[0].Display != "a" {
		t.Errorf("apps not sorted: %+v", groups[0].Items)
	}
}

func TestDisplayName(t *testing.T) {
	if got := DisplayName("微信.lnk"); got != "微信" {
		t.Errorf("DisplayName lnk = %q", got)
	}
	if got := DisplayName("报告.docx"); got != "报告.docx" {
		t.Errorf("DisplayName docx = %q", got)
	}
}
