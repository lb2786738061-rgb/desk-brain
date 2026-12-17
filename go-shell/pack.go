package main

// .dbpack resource packs: a zip carrying the current theme plus
// wallpaper settings, so a look can be shared as one file.
//
// Layout inside the zip (flat, no directories):
//
//	pack.json       manifest: name, type, version, file list + sha256
//	theme.json      a Theme record (see theme.go)
//	wallpaper.json  a WallpaperSettings record
//
// Import is deliberately paranoid and never extracts to disk: entries
// are read into memory only after every name has passed the path
// safety checks (no ../, no absolute paths, no drive letters, no
// backslash escapes), counts/sizes are within limits, the manifest
// lists exactly the files present, and every sha256 matches. Only
// then is the theme applied.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	hexenc "encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	packManifestName  = "pack.json"
	packThemeName     = "theme.json"
	packWallpaperName = "wallpaper.json"
	packType          = "theme-wallpaper"
	packVersion       = 1

	// Import limits. A legitimate pack is two small JSON files; these
	// caps leave generous headroom while bounding memory use from a
	// hostile or corrupt archive.
	packMaxFiles      = 64
	packMaxFileBytes  = 8 << 20  // per entry, uncompressed
	packMaxTotalBytes = 16 << 20 // all entries, uncompressed
	packMaxZipBytes   = 32 << 20 // the .dbpack file itself
	packMaxManifest   = 256 << 10
)

// PackFile is one manifest entry: a content file and its sha256.
type PackFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// PackManifest is the pack.json record.
type PackManifest struct {
	Name      string     `json:"name"`
	Type      string     `json:"type"`
	Version   int        `json:"version"`
	CreatedAt string     `json:"createdAt,omitempty"`
	Files     []PackFile `json:"files"`
}

// WallpaperSettings is the wallpaper half of a pack: either a static
// style ID (WallpaperStyles) or a dynamic scene ID (DynSceneList).
// When both are set the dynamic scene wins on import.
type WallpaperSettings struct {
	Style    string `json:"style,omitempty"`
	DynScene string `json:"dynScene,omitempty"`
}

func (ws WallpaperSettings) validate() error {
	if ws.Style != "" && WallpaperIndex(ws.Style) < 0 {
		return fmt.Errorf("未知静态壁纸样式: %q", ws.Style)
	}
	if ws.DynScene != "" {
		if _, ok := DynSceneByID(ws.DynScene); !ok {
			return fmt.Errorf("未知动态壁纸场景: %q", ws.DynScene)
		}
	}
	return nil
}

func wallpaperSettingsPath() string {
	return filepath.Join(deskBrainConfigDir(), "wallpaper-settings.json")
}

// CurrentWallpaperSettings reports the wallpaper choice a pack export
// would carry: the last imported/saved record if present, otherwise
// derived live from the running dynamic scene and settings.json's
// static style.
func CurrentWallpaperSettings() WallpaperSettings {
	if data, err := os.ReadFile(wallpaperSettingsPath()); err == nil {
		var ws WallpaperSettings
		if json.Unmarshal(data, &ws) == nil && ws.validate() == nil &&
			(ws.Style != "" || ws.DynScene != "") {
			if running := DynWallRunning(); running != "" {
				ws.DynScene = running
			}
			return ws
		}
	}
	ws := WallpaperSettings{DynScene: DynWallRunning()}
	// settings.json sits next to theme.json; read just the one field
	// instead of depending on the full Settings record.
	if data, err := os.ReadFile(filepath.Join(deskBrainConfigDir(), "settings.json")); err == nil {
		var rec struct {
			WallpaperStyle string `json:"wallpaperStyle"`
		}
		if json.Unmarshal(data, &rec) == nil && WallpaperIndex(rec.WallpaperStyle) >= 0 {
			ws.Style = rec.WallpaperStyle
		}
	}
	return ws
}

// SaveWallpaperSettings persists a wallpaper choice record (pack
// import does this; the UI may too).
func SaveWallpaperSettings(ws WallpaperSettings) error {
	if err := ws.validate(); err != nil {
		return err
	}
	return writeJSONAtomic(wallpaperSettingsPath(), ws)
}

// packApplyWallpaperHook applies imported wallpaper settings on
// Windows (start the scene / set the static style). Installed by
// dynwall_windows.go's init(); nil elsewhere, where import only
// persists the record.
var packApplyWallpaperHook func(ws WallpaperSettings) error

// ---- Export ----

// ExportPack writes the current theme + wallpaper settings to path
// as a .dbpack zip. The write is atomic (temp file + rename in the
// same directory).
func ExportPack(path string) error {
	theme := CurrentTheme()
	themeJSON, err := json.MarshalIndent(theme, "", "  ")
	if err != nil {
		return err
	}
	wallJSON, err := json.MarshalIndent(CurrentWallpaperSettings(), "", "  ")
	if err != nil {
		return err
	}
	files := []packEntry{
		{packThemeName, append(themeJSON, '\n')},
		{packWallpaperName, append(wallJSON, '\n')},
	}
	manifest := PackManifest{
		Name:      theme.Name + " 资源包",
		Type:      packType,
		Version:   packVersion,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	var buf bytes.Buffer
	if err := writePackZip(&buf, manifest, files); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type packEntry struct {
	name string
	data []byte
}

// writePackZip writes manifest + content files, filling in the
// manifest's file list with sha256 and sizes. Split out so tests can
// craft packs (including deliberately broken ones) the same way.
func writePackZip(w io.Writer, manifest PackManifest, files []packEntry) error {
	manifest.Files = make([]PackFile, len(files))
	for i, f := range files {
		sum := sha256.Sum256(f.data)
		manifest.Files[i] = PackFile{
			Path:   f.name,
			SHA256: hexenc.EncodeToString(sum[:]),
			Size:   int64(len(f.data)),
		}
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	write := func(name string, data []byte) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = fw.Write(data)
		return err
	}
	if err := write(packManifestName, append(manifestJSON, '\n')); err != nil {
		return err
	}
	for _, f := range files {
		if err := write(f.name, f.data); err != nil {
			return err
		}
	}
	return zw.Close()
}

// ---- Import ----

// validatePackPath rejects any zip entry name that could escape an
// extraction directory or confuse Windows path handling: empty,
// absolute (/x), drive-letter (C:x, C:/x), backslashes anywhere
// (..\x, dir\x), NUL, and "." / ".." / empty components. Safe
// relative subpaths like "assets/a.png" pass.
func validatePackPath(name string) error {
	if name == "" {
		return fmt.Errorf("资源包内有空文件名")
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("资源包文件名含 NUL: %q", name)
	}
	if strings.Contains(name, "\\") {
		return fmt.Errorf("资源包文件名含反斜杠，拒绝: %q", name)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("资源包文件名是绝对路径，拒绝: %q", name)
	}
	if len(name) >= 2 && name[1] == ':' &&
		(name[0] >= 'a' && name[0] <= 'z' || name[0] >= 'A' && name[0] <= 'Z') {
		return fmt.Errorf("资源包文件名含盘符，拒绝: %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("资源包文件名路径不安全，拒绝: %q", name)
		}
	}
	return nil
}

// readPackEntry reads one zip entry with a hard size cap. The header's
// declared size is checked first, but the reader is limited anyway:
// headers can lie.
func readPackEntry(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("资源包文件 %q 太大（%d 字节，上限 %d）",
			f.Name, f.UncompressedSize64, limit)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("资源包文件 %q 太大（上限 %d 字节）", f.Name, limit)
	}
	return data, nil
}

// ImportPack validates a .dbpack and applies it: the theme becomes
// current (persisted), the wallpaper settings are persisted and, on
// Windows, applied. Nothing is extracted to disk, and any validation
// failure leaves the current theme untouched.
func ImportPack(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > packMaxZipBytes {
		return fmt.Errorf("资源包文件太大（%d 字节，上限 %d）", info.Size(), packMaxZipBytes)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("不是有效的资源包（zip 打开失败）: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > packMaxFiles {
		return fmt.Errorf("资源包文件数太多（%d，上限 %d）", len(zr.File), packMaxFiles)
	}

	// Pass 1: every entry name must be safe, regular and unique.
	entries := map[string]*zip.File{}
	var manifestEntry *zip.File
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			// Directory entry: validate the path, then ignore it.
			if err := validatePackPath(strings.TrimSuffix(f.Name, "/")); err != nil {
				return err
			}
			continue
		}
		if err := validatePackPath(f.Name); err != nil {
			return err
		}
		if !f.Mode().IsRegular() {
			return fmt.Errorf("资源包内 %q 不是普通文件，拒绝", f.Name)
		}
		if _, dup := entries[f.Name]; dup {
			return fmt.Errorf("资源包内有重名文件: %q", f.Name)
		}
		entries[f.Name] = f
		if f.Name == packManifestName {
			manifestEntry = f
		}
	}
	if manifestEntry == nil {
		return fmt.Errorf("资源包缺少 %s 清单", packManifestName)
	}

	// Pass 2: manifest must describe exactly the content files.
	manifestData, err := readPackEntry(manifestEntry, packMaxManifest)
	if err != nil {
		return err
	}
	var manifest PackManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return fmt.Errorf("资源包清单解析失败: %w", err)
	}
	if manifest.Type != packType {
		return fmt.Errorf("资源包类型不符: %q", manifest.Type)
	}
	if manifest.Version < 1 || manifest.Version > packVersion {
		return fmt.Errorf("资源包版本不支持: %d", manifest.Version)
	}
	if len(manifest.Files) == 0 || len(manifest.Files) > packMaxFiles {
		return fmt.Errorf("资源包清单文件数异常: %d", len(manifest.Files))
	}
	listed := map[string]PackFile{}
	for _, pf := range manifest.Files {
		if err := validatePackPath(pf.Path); err != nil {
			return err
		}
		if pf.Path == packManifestName {
			return fmt.Errorf("资源包清单不能列出自身")
		}
		if _, dup := listed[pf.Path]; dup {
			return fmt.Errorf("资源包清单有重名文件: %q", pf.Path)
		}
		if pf.Size < 0 || pf.Size > packMaxFileBytes {
			return fmt.Errorf("资源包清单中 %q 大小异常: %d", pf.Path, pf.Size)
		}
		if len(pf.SHA256) != 64 {
			return fmt.Errorf("资源包清单中 %q 的 sha256 无效", pf.Path)
		}
		if _, err := hexenc.DecodeString(pf.SHA256); err != nil {
			return fmt.Errorf("资源包清单中 %q 的 sha256 无效", pf.Path)
		}
		listed[pf.Path] = pf
	}
	for name := range entries {
		if name == packManifestName {
			continue
		}
		if _, ok := listed[name]; !ok {
			return fmt.Errorf("资源包内 %q 未在清单中列出，拒绝", name)
		}
	}

	// Pass 3: read content, enforcing per-file and total caps, and
	// verify size + sha256 against the manifest.
	contents := map[string][]byte{}
	var total int64
	for name, pf := range listed {
		f, ok := entries[name]
		if !ok {
			return fmt.Errorf("资源包缺少清单文件: %q", name)
		}
		data, err := readPackEntry(f, packMaxFileBytes)
		if err != nil {
			return err
		}
		total += int64(len(data))
		if total > packMaxTotalBytes {
			return fmt.Errorf("资源包解压后总大小超限（上限 %d 字节）", packMaxTotalBytes)
		}
		if int64(len(data)) != pf.Size {
			return fmt.Errorf("资源包文件 %q 大小与清单不符", name)
		}
		sum := sha256.Sum256(data)
		if !strings.EqualFold(hexenc.EncodeToString(sum[:]), pf.SHA256) {
			return fmt.Errorf("资源包文件 %q 的 sha256 校验失败，拒绝导入", name)
		}
		contents[name] = data
	}

	// Pass 4: parse and validate payloads before changing anything.
	themeData, ok := contents[packThemeName]
	if !ok {
		return fmt.Errorf("资源包缺少 %s", packThemeName)
	}
	var theme Theme
	if err := json.Unmarshal(themeData, &theme); err != nil {
		return fmt.Errorf("资源包主题解析失败: %w", err)
	}
	if err := theme.Validate(); err != nil {
		return fmt.Errorf("资源包主题无效: %w", err)
	}
	var ws *WallpaperSettings
	if wallData, ok := contents[packWallpaperName]; ok {
		var parsed WallpaperSettings
		if err := json.Unmarshal(wallData, &parsed); err != nil {
			return fmt.Errorf("资源包壁纸设置解析失败: %w", err)
		}
		if err := parsed.validate(); err != nil {
			return fmt.Errorf("资源包壁纸设置无效: %w", err)
		}
		ws = &parsed
	}

	// All checks passed: apply. Theme first (the headline feature),
	// then wallpaper settings.
	if err := ApplyTheme(theme); err != nil {
		return err
	}
	if ws != nil {
		if err := SaveWallpaperSettings(*ws); err != nil {
			return fmt.Errorf("主题已应用，但保存壁纸设置失败: %w", err)
		}
		if packApplyWallpaperHook != nil {
			if err := packApplyWallpaperHook(*ws); err != nil {
				return fmt.Errorf("主题已应用，但应用壁纸设置失败: %w", err)
			}
		}
	}
	return nil
}
