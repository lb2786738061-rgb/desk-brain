package main

// Backup export / import for the DeskBrain config directory.
//
// Pure logic, stdlib only: the coordinator wires these to tray menu /
// settings-window buttons. A backup is a zip holding an allowlist of
// config files plus a backup.json manifest (version, creation time,
// per-file SHA-256). Sensitive files (password / token / secret /
// *.pem / *.key) are never packaged; when such a file sits in the
// config directory it is named in the manifest's excluded list so the
// user can see it was deliberately left out.
//
// Import is paranoid because a backup file may come from anywhere:
// every entry name is checked (no ../, no absolute paths, no drive
// letters, no backslash separators), only allowlisted names are
// accepted, the manifest must match the payload exactly, and every
// hash is verified before anything on disk is touched. The current
// config is copied to a .bak-<timestamp> directory first, and a
// failed write rolls back from that copy.

import (
	"archive/zip"
	"crypto/sha256"
	hexenc "encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupVersion is the manifest format version written by ExportBackup.
const BackupVersion = 1

// BackupManifestName is the manifest entry inside the backup zip.
const BackupManifestName = "backup.json"

// Backup size guards: config files are small; anything bigger is not
// a DeskBrain backup (or is a zip bomb) and import refuses it.
const (
	maxBackupEntries   = 64
	maxBackupFileBytes = 16 << 20 // per file, uncompressed
	maxBackupTotalByte = 64 << 20 // whole payload, uncompressed
)

// backupFileNames is the export allowlist, in packaging order. Only
// these names are ever written into or read out of a backup.
var backupFileNames = []string{
	"settings.json",
	"todos.json",
	"notes.txt",
	"widgets.json",
	"theme.json",
}

// BackupFileNames returns the allowlist of files a backup may contain.
func BackupFileNames() []string {
	return append([]string(nil), backupFileNames...)
}

func isBackupFileName(name string) bool {
	for _, n := range backupFileNames {
		if n == name {
			return true
		}
	}
	return false
}

// IsSensitiveBackupName reports whether a file name looks like it
// holds a credential: it contains "password", "token" or "secret"
// (any case), or ".pem" / ".key" anywhere in the name. Such files are
// never packaged and never accepted on import.
func IsSensitiveBackupName(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	for _, marker := range []string{"password", "token", "secret", ".pem", ".key"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// ConfigDir is DeskBrain's config directory: %APPDATA%/DeskBrain on
// Windows. DESKBRAIN_CONFIG_DIR overrides it (used by tests on Linux,
// and handy for portable installs). Without APPDATA it falls back to
// the OS user config dir, then to a DeskBrain folder under the
// current directory so the result is never empty.
func ConfigDir() string {
	if dir := strings.TrimSpace(os.Getenv("DESKBRAIN_CONFIG_DIR")); dir != "" {
		return dir
	}
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		return filepath.Join(appData, "DeskBrain")
	}
	if userConfig, err := os.UserConfigDir(); err == nil && userConfig != "" {
		return filepath.Join(userConfig, "DeskBrain")
	}
	return "DeskBrain"
}

// BackupFileEntry is one packaged file in the manifest.
type BackupFileEntry struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// BackupExcludedEntry records a file that was deliberately not
// packaged (sensitive name, symlink, ...), with the reason.
type BackupExcludedEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// BackupManifest is the backup.json inside every backup zip.
type BackupManifest struct {
	Version   int                   `json:"version"`
	App       string                `json:"app"`
	CreatedAt string                `json:"createdAt"` // RFC 3339, UTC
	Files     []BackupFileEntry     `json:"files"`
	Excluded  []BackupExcludedEntry `json:"excluded,omitempty"`
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hexenc.EncodeToString(sum[:])
}

// ExportBackup packs the allowlisted config files that exist in
// ConfigDir into a zip at path, with a backup.json manifest. The zip
// is written to a temp file next to path and renamed into place, so
// a failed export never leaves a half-written backup behind.
func ExportBackup(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("导出备份失败：没有指定备份文件路径")
	}
	dir := ConfigDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("导出备份失败：读不到配置目录 %s（%w）", dir, err)
	}

	// Refuse to overwrite a live config file with the backup zip.
	if absPath, err := filepath.Abs(path); err == nil {
		for _, name := range backupFileNames {
			if absSrc, err := filepath.Abs(filepath.Join(dir, name)); err == nil && absSrc == absPath {
				return fmt.Errorf("导出备份失败：备份路径不能是配置文件本身（%s）", name)
			}
		}
	}

	manifest := BackupManifest{
		Version:   BackupVersion,
		App:       "DeskBrain",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Files:     []BackupFileEntry{},
	}
	payload := map[string][]byte{}

	// Note sensitive files sitting in the config dir: never packaged,
	// but listed in the manifest so the omission is visible.
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if IsSensitiveBackupName(e.Name()) {
			manifest.Excluded = append(manifest.Excluded, BackupExcludedEntry{
				Name:   e.Name(),
				Reason: "疑似密码/密钥文件，出于安全不打包",
			})
		}
	}
	sort.Slice(manifest.Excluded, func(i, j int) bool {
		return manifest.Excluded[i].Name < manifest.Excluded[j].Name
	})

	for _, name := range backupFileNames {
		if IsSensitiveBackupName(name) { // allowlist sanity, never true today
			manifest.Excluded = append(manifest.Excluded, BackupExcludedEntry{
				Name: name, Reason: "疑似密码/密钥文件，出于安全不打包",
			})
			continue
		}
		full := filepath.Join(dir, name)
		info, err := os.Lstat(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue // only existing files are packaged
			}
			return fmt.Errorf("导出备份失败：检查 %s 时出错（%w）", name, err)
		}
		if !info.Mode().IsRegular() {
			// Symlinks could point outside the config dir; skip them.
			manifest.Excluded = append(manifest.Excluded, BackupExcludedEntry{
				Name: name, Reason: "不是普通文件（如符号链接），不打包",
			})
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("导出备份失败：读取 %s 时出错（%w）", name, err)
		}
		payload[name] = data
		manifest.Files = append(manifest.Files, BackupFileEntry{
			Name: name, SHA256: sha256Hex(data), Size: int64(len(data)),
		})
	}
	if len(manifest.Files) == 0 {
		return fmt.Errorf("导出备份失败：配置目录 %s 里没有可备份的配置文件", dir)
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("导出备份失败：生成备份清单时出错（%w）", err)
	}

	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("导出备份失败：创建目录 %s 时出错（%w）", parent, err)
	}
	tmp, err := os.CreateTemp(parent, ".deskbrain-backup-*.tmp")
	if err != nil {
		return fmt.Errorf("导出备份失败：创建临时文件时出错（%w）", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	zw := zip.NewWriter(tmp)
	writeEntry := func(name string, data []byte) error {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.Modified = time.Now()
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := writeEntry(BackupManifestName, append(manifestJSON, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("导出备份失败：写入备份清单时出错（%w）", err)
	}
	for _, f := range manifest.Files {
		if err := writeEntry(f.Name, payload[f.Name]); err != nil {
			tmp.Close()
			return fmt.Errorf("导出备份失败：写入 %s 时出错（%w）", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return fmt.Errorf("导出备份失败：完成备份文件时出错（%w）", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("导出备份失败：完成备份文件时出错（%w）", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("导出备份失败：把备份放到 %s 时出错（%w）", path, err)
	}
	return nil
}

// validateBackupEntryName rejects anything that could escape the
// config directory or smuggle in a non-config file: absolute paths,
// drive letters, backslash separators, "." / ".." components, empty
// components, and names outside the allowlist (which also covers
// sensitive names). backup.json is the one extra allowed name.
func validateBackupEntryName(name string) error {
	if name == "" {
		return fmt.Errorf("备份文件里有一个空文件名的条目，已拒绝导入")
	}
	if strings.Contains(name, "\\") {
		return fmt.Errorf("备份文件里的条目 %q 含有反斜杠路径，已拒绝导入", name)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("备份文件里的条目 %q 是绝对路径，已拒绝导入", name)
	}
	if len(name) >= 2 && name[1] == ':' &&
		((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z')) {
		return fmt.Errorf("备份文件里的条目 %q 含有盘符，已拒绝导入", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("备份文件里的条目 %q 路径不安全，已拒绝导入", name)
		}
	}
	if IsSensitiveBackupName(name) {
		return fmt.Errorf("备份文件里含有疑似密码/密钥文件 %q，已拒绝导入", name)
	}
	if name != BackupManifestName && !isBackupFileName(name) {
		return fmt.Errorf("备份文件里含有不认识的文件 %q，已拒绝导入", name)
	}
	return nil
}

// readVerifiedBackup opens the zip at path and fully verifies it:
// entry-name safety, manifest sanity, manifest/payload agreement,
// sizes and SHA-256 hashes. It returns the manifest and the payload
// bytes. Nothing on disk is modified.
func readVerifiedBackup(path string) (BackupManifest, map[string][]byte, error) {
	var manifest BackupManifest
	rc, err := zip.OpenReader(path)
	if err != nil {
		return manifest, nil, fmt.Errorf("导入备份失败：%s 不是可读的备份文件（%w）", path, err)
	}
	defer rc.Close()

	if len(rc.File) == 0 {
		return manifest, nil, fmt.Errorf("导入备份失败：备份文件是空的")
	}
	if len(rc.File) > maxBackupEntries {
		return manifest, nil, fmt.Errorf("导入备份失败：备份文件里的条目太多（%d 个），不像 DeskBrain 备份", len(rc.File))
	}

	raw := map[string][]byte{}
	var total int64
	for _, f := range rc.File {
		if err := validateBackupEntryName(f.Name); err != nil {
			return manifest, nil, fmt.Errorf("导入备份失败：%w", err)
		}
		if f.FileInfo().IsDir() {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件里含有目录条目 %q，已拒绝导入", f.Name)
		}
		if _, dup := raw[f.Name]; dup {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件里 %q 出现了两次，已拒绝导入", f.Name)
		}
		if f.UncompressedSize64 > maxBackupFileBytes {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件里的 %q 太大了，已拒绝导入", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return manifest, nil, fmt.Errorf("导入备份失败：读取备份里的 %q 时出错（%w）", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(r, maxBackupFileBytes+1))
		r.Close()
		if err != nil {
			return manifest, nil, fmt.Errorf("导入备份失败：读取备份里的 %q 时出错（%w）", f.Name, err)
		}
		if int64(len(data)) > maxBackupFileBytes {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件里的 %q 太大了，已拒绝导入", f.Name)
		}
		total += int64(len(data))
		if total > maxBackupTotalByte {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件解压后太大了，已拒绝导入")
		}
		raw[f.Name] = data
	}

	manifestData, ok := raw[BackupManifestName]
	if !ok {
		return manifest, nil, fmt.Errorf("导入备份失败：备份文件里缺少清单 %s，可能不是 DeskBrain 备份", BackupManifestName)
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return manifest, nil, fmt.Errorf("导入备份失败：备份清单损坏（%w）", err)
	}
	if manifest.App != "" && manifest.App != "DeskBrain" {
		return manifest, nil, fmt.Errorf("导入备份失败：这份备份来自 %q，不是 DeskBrain", manifest.App)
	}
	if manifest.Version != BackupVersion {
		return manifest, nil, fmt.Errorf("导入备份失败：备份版本 %d 不受支持（本机支持版本 %d），请升级 DeskBrain 后再试", manifest.Version, BackupVersion)
	}
	if len(manifest.Files) == 0 {
		return manifest, nil, fmt.Errorf("导入备份失败：备份清单里没有任何文件")
	}

	// Manifest and payload must agree exactly, hashes included.
	listed := map[string]bool{}
	for _, entry := range manifest.Files {
		if err := validateBackupEntryName(entry.Name); err != nil || entry.Name == BackupManifestName {
			return manifest, nil, fmt.Errorf("导入备份失败：备份清单里有不安全的文件名 %q，已拒绝导入", entry.Name)
		}
		if listed[entry.Name] {
			return manifest, nil, fmt.Errorf("导入备份失败：备份清单里 %q 出现了两次，已拒绝导入", entry.Name)
		}
		listed[entry.Name] = true
		data, ok := raw[entry.Name]
		if !ok {
			return manifest, nil, fmt.Errorf("导入备份失败：备份清单里的 %q 在备份文件中找不到，文件可能已损坏", entry.Name)
		}
		if entry.Size != int64(len(data)) {
			return manifest, nil, fmt.Errorf("导入备份失败：%q 大小与清单不一致，文件可能已损坏", entry.Name)
		}
		if !strings.EqualFold(entry.SHA256, sha256Hex(data)) {
			return manifest, nil, fmt.Errorf("导入备份失败：%q 校验失败（SHA-256 不一致），文件可能已损坏或被改动", entry.Name)
		}
	}
	for name := range raw {
		if name != BackupManifestName && !listed[name] {
			return manifest, nil, fmt.Errorf("导入备份失败：备份文件里有清单之外的文件 %q，已拒绝导入", name)
		}
	}

	payload := map[string][]byte{}
	for _, entry := range manifest.Files {
		payload[entry.Name] = raw[entry.Name]
	}
	return manifest, payload, nil
}

// ReadBackupManifest verifies a backup file (names, manifest,
// hashes) and returns its manifest without importing anything, so
// the UI can show what a backup contains before the user confirms.
func ReadBackupManifest(path string) (BackupManifest, error) {
	manifest, _, err := readVerifiedBackup(path)
	return manifest, err
}

// ImportBackup verifies the backup at path, copies the current
// allowlisted config files into ConfigDir/.bak-<timestamp>/, then
// writes the backed-up files into ConfigDir. Verification happens
// before anything is touched; if a write fails midway, the previous
// files are restored from the .bak copy on a best-effort basis.
func ImportBackup(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("导入备份失败：没有指定备份文件路径")
	}
	manifest, payload, err := readVerifiedBackup(path)
	if err != nil {
		return err
	}

	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("导入备份失败：创建配置目录 %s 时出错（%w）", dir, err)
	}

	// Snapshot the current allowlisted files before overwriting.
	bakDir, backedUp, err := snapshotConfigFiles(dir)
	if err != nil {
		return err
	}

	written := []string{}
	rollback := func(cause error) error {
		for _, name := range written {
			target := filepath.Join(dir, name)
			if backedUp[name] {
				if data, rerr := os.ReadFile(filepath.Join(bakDir, name)); rerr == nil {
					_ = writeFileAtomic(target, data)
					continue
				}
			}
			_ = os.Remove(target)
		}
		return cause
	}

	for _, entry := range manifest.Files {
		target := filepath.Join(dir, entry.Name)
		if err := writeFileAtomic(target, payload[entry.Name]); err != nil {
			return rollback(fmt.Errorf("导入备份失败：写入 %s 时出错，已尽量恢复原配置（%w）", entry.Name, err))
		}
		written = append(written, entry.Name)
	}
	return nil
}

// snapshotConfigFiles copies existing allowlisted files from dir
// into dir/.bak-<timestamp>/ and reports which names were copied.
// When nothing exists yet it creates no directory.
func snapshotConfigFiles(dir string) (bakDir string, backedUp map[string]bool, err error) {
	backedUp = map[string]bool{}
	existing := []string{}
	for _, name := range backupFileNames {
		info, statErr := os.Lstat(filepath.Join(dir, name))
		if statErr == nil && info.Mode().IsRegular() {
			existing = append(existing, name)
		}
	}
	if len(existing) == 0 {
		return "", backedUp, nil
	}

	stamp := time.Now().Format("20060102-150405")
	bakDir = filepath.Join(dir, ".bak-"+stamp)
	for i := 1; ; i++ {
		if _, statErr := os.Lstat(bakDir); os.IsNotExist(statErr) {
			break
		}
		bakDir = filepath.Join(dir, fmt.Sprintf(".bak-%s-%d", stamp, i))
	}
	if err := os.MkdirAll(bakDir, 0o755); err != nil {
		return "", backedUp, fmt.Errorf("导入备份失败：创建原配置备份目录时出错（%w）", err)
	}
	for _, name := range existing {
		data, readErr := os.ReadFile(filepath.Join(dir, name))
		if readErr != nil {
			return "", backedUp, fmt.Errorf("导入备份失败：备份原配置 %s 时出错，未做任何改动（%w）", name, readErr)
		}
		if writeErr := os.WriteFile(filepath.Join(bakDir, name), data, 0o644); writeErr != nil {
			return "", backedUp, fmt.Errorf("导入备份失败：备份原配置 %s 时出错，未做任何改动（%w）", name, writeErr)
		}
		backedUp[name] = true
	}
	return bakDir, backedUp, nil
}

// writeFileAtomic writes data via a temp file + rename in the same
// directory, matching SaveSettings' persistence style.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".deskbrain-write-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// Keep the bytes identical to a plain write (no trailing newline
	// added): backup payloads must round-trip byte for byte.
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
