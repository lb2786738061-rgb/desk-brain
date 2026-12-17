package main

import (
	"path/filepath"
	"sort"
	"strings"
)

// Desktop organizer classification, ported from core/desktop_organizer.cpp
// (same extension tables, including WPS office formats).

type Category string

const (
	CatPrograms  Category = "programs"
	CatShortcuts Category = "shortcuts"
	CatDocuments Category = "documents"
	CatImages    Category = "images"
	CatVideos    Category = "videos"
	CatAudio     Category = "audio"
	CatArchives  Category = "archives"
	CatFolders   Category = "folders"
	CatOther     Category = "other"
)

var categoryExtensions = []struct {
	cat  Category
	exts string
}{
	{CatDocuments, "doc docx xls xlsx ppt pptx pdf txt md rtf odt ods odp csv epub mobi wps et dps pages numbers key"},
	{CatImages, "jpg jpeg png gif bmp webp svg ico tif tiff heic avif psd ai raw cr2 nef"},
	{CatVideos, "mp4 mkv avi mov wmv flv webm m4v mpg mpeg ts rmvb"},
	{CatAudio, "mp3 wav flac aac ogg m4a wma ape opus"},
	{CatArchives, "zip rar 7z tar gz bz2 xz iso dmg cab zst"},
	{CatPrograms, "exe msi bat cmd ps1 com appimage deb rpm"},
	{CatShortcuts, "lnk url webloc desktop"},
}

var extensionCategory = func() map[string]Category {
	m := map[string]Category{}
	for _, row := range categoryExtensions {
		for _, ext := range strings.Fields(row.exts) {
			m[ext] = row.cat
		}
	}
	return m
}()

// ClassifyDesktopItem returns the category for a desktop entry by name.
func ClassifyDesktopItem(name string, isDir bool) Category {
	if isDir {
		return CatFolders
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if cat, ok := extensionCategory[ext]; ok {
		return cat
	}
	return CatOther
}

// FenceGroup is one on-screen fence: several fine categories can share a
// fence so the desktop shows a handful of boxes, not nine.
type FenceGroup struct {
	ID    string
	Title string
	Cats  []Category
}

var FenceGroups = []FenceGroup{
	{ID: "apps", Title: "常用程序", Cats: []Category{CatPrograms, CatShortcuts}},
	{ID: "documents", Title: "文档", Cats: []Category{CatDocuments}},
	{ID: "images", Title: "图片", Cats: []Category{CatImages}},
	{ID: "videos", Title: "视频", Cats: []Category{CatVideos}},
	{ID: "other", Title: "其他", Cats: []Category{CatAudio, CatArchives, CatFolders, CatOther}},
}

func FenceGroupFor(cat Category) FenceGroup {
	for _, g := range FenceGroups {
		for _, c := range g.Cats {
			if c == cat {
				return g
			}
		}
	}
	return FenceGroups[len(FenceGroups)-1]
}

// DesktopEntry is one scanned desktop item (portable part).
type DesktopEntry struct {
	Name    string // file name with extension
	Display string // label shown in the fence (shortcut suffix stripped)
	Path    string
	IsDir   bool
	GroupID string
}

// DisplayName strips the shortcut suffix the way Explorer does.
func DisplayName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".lnk" || ext == ".url" {
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}

// GroupDesktopEntries buckets entries into fence groups in display order,
// each group sorted by display name. Empty groups are omitted.
func GroupDesktopEntries(entries []DesktopEntry) []FenceGroupItems {
	byGroup := map[string][]DesktopEntry{}
	for _, e := range entries {
		byGroup[e.GroupID] = append(byGroup[e.GroupID], e)
	}
	var out []FenceGroupItems
	for _, g := range FenceGroups {
		items := byGroup[g.ID]
		if len(items) == 0 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool {
			return strings.ToLower(items[i].Display) < strings.ToLower(items[j].Display)
		})
		out = append(out, FenceGroupItems{Group: g, Items: items})
	}
	return out
}

type FenceGroupItems struct {
	Group FenceGroup
	Items []DesktopEntry
}
