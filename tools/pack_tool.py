#!/usr/bin/env python3
"""DeskBrain .dbpack tool: pack / verify / list / extract.

Reference implementation of docs/PACK_FORMAT.md. The same rules live in
core pack_manager (unit-tested); this tool must agree with it:
safe relative paths only, no symlinks, size limits, SHA-256 for every
content file, permissions only on bundle packs. Offline only.
"""
import hashlib
import json
import re
import sys
import zipfile
from pathlib import Path

TYPES = {"theme", "wallpaper", "icons", "widget-skin", "cursor",
         "sound", "dynamic", "bundle"}
PERMISSIONS = {"network", "storage", "system-info", "media-control"}
MAX_FILES = 2000
MAX_FILE_BYTES = 64 * 1024 * 1024
MAX_TOTAL_BYTES = 256 * 1024 * 1024
ID_RE = re.compile(r"^[a-z0-9]+(\.[a-z0-9-]+)+$")
VERSION_RE = re.compile(r"^\d+\.\d+\.\d+$")
SHA_RE = re.compile(r"^[0-9a-f]{64}$")


def is_safe_path(path: str) -> bool:
    if not path or len(path) > 512:
        return False
    if path[0] in "/\\":
        return False
    if len(path) >= 2 and path[1] == ":" and path[0].isalpha():
        return False
    for part in path.split("/"):
        if part in ("", ".", ".."):
            return False
        if "\\" in part or ":" in part or "\x00" in part:
            return False
    return True


def validate_manifest(manifest: dict) -> list:
    problems = []
    if not ID_RE.match(str(manifest.get("id", ""))):
        problems.append(f"id 不是合法的反域名标识: {manifest.get('id')}")
    if not manifest.get("name"):
        problems.append("name 不能为空")
    if not manifest.get("author"):
        problems.append("author 不能为空")
    if not VERSION_RE.match(str(manifest.get("version", ""))):
        problems.append(f"version 不是 semver: {manifest.get('version')}")
    if not VERSION_RE.match(str(manifest.get("minDeskBrain", ""))):
        problems.append(f"minDeskBrain 不是 semver: {manifest.get('minDeskBrain')}")
    if manifest.get("type") not in TYPES:
        problems.append(f"type 不合法: {manifest.get('type')}")
    permissions = manifest.get("permissions", [])
    if not isinstance(permissions, list) or any(
            p not in PERMISSIONS for p in permissions):
        problems.append(f"permissions 不合法: {permissions}")
    elif permissions and manifest.get("type") != "bundle":
        problems.append("只有 bundle 包可以声明组件权限")
    contents = manifest.get("contents", [])
    if not contents:
        problems.append("contents 不能为空")
    if len(contents) > MAX_FILES:
        problems.append("文件数超过上限")
    total = 0
    seen = set()
    for entry in contents:
        path = entry.get("path", "")
        if not is_safe_path(path):
            problems.append(f"不安全的内容路径: {path}")
        if path == "pack.json":
            problems.append("contents 不能包含 pack.json 本身")
        if path in seen:
            problems.append(f"内容路径重复: {path}")
        seen.add(path)
        if not SHA_RE.match(str(entry.get("sha256", ""))):
            problems.append(f"sha256 不合法: {path}")
        size = entry.get("bytes", -1)
        if not isinstance(size, int) or size < 0 or size > MAX_FILE_BYTES:
            problems.append(f"单文件大小超限: {path}")
        else:
            total += size
    if total > MAX_TOTAL_BYTES:
        problems.append("总大小超过上限")
    preview = manifest.get("preview", "")
    if preview and preview not in seen:
        problems.append(f"preview 不在 contents 中: {preview}")
    return problems


def cmd_pack(source: Path, out: Path) -> int:
    manifest_path = source / "pack.json"
    if not manifest_path.is_file():
        print(f"缺少 {manifest_path}", file=sys.stderr)
        return 1
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    files = sorted(p for p in source.rglob("*")
                   if p.is_file() and p != manifest_path
                   and "__pycache__" not in p.parts)
    contents = []
    for file in files:
        rel = file.relative_to(source).as_posix()
        data = file.read_bytes()
        contents.append({"path": rel,
                         "sha256": hashlib.sha256(data).hexdigest(),
                         "bytes": len(data)})
    manifest["contents"] = contents
    manifest.setdefault("permissions", [])
    manifest.setdefault("signature", "")
    problems = validate_manifest(manifest)
    if problems:
        for problem in problems:
            print(f"拒绝打包: {problem}", file=sys.stderr)
        return 1
    # Stored entries + fixed timestamp: deterministic bytes, and the
    # Windows importer can parse them with zero third-party dependencies.
    with zipfile.ZipFile(out, "w", zipfile.ZIP_STORED) as archive:
        def write(name: str, data: bytes) -> None:
            info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
            info.external_attr = 0o644 << 16
            archive.writestr(info, data)
        write("pack.json", json.dumps(
            manifest, ensure_ascii=False, indent=2).encode("utf-8"))
        for file, entry in zip(files, contents):
            write(entry["path"], file.read_bytes())
    print(f"已打包 {manifest['id']} v{manifest['version']} "
          f"({len(contents)} 文件) -> {out}")
    return 0


def read_pack(path: Path):
    """Returns (manifest, problems). Never extracts anything."""
    problems = []
    try:
        archive = zipfile.ZipFile(path)
    except (zipfile.BadZipFile, OSError) as error:
        return None, [f"不是合法的 zip 容器: {error}"]
    with archive:
        infos = archive.infolist()
        names = [info.filename for info in infos]
        for info in infos:
            mode = (info.external_attr >> 16) & 0o170000
            if mode == 0o120000:
                problems.append(f"拒绝符号链接条目: {info.filename}")
            if info.filename != "pack.json" and not is_safe_path(info.filename):
                problems.append(f"不安全的内容路径: {info.filename}")
            if info.file_size > MAX_FILE_BYTES:
                problems.append(f"单文件大小超限: {info.filename}")
        if len(infos) - 1 > MAX_FILES:
            problems.append("文件数超过上限")
        if sum(i.file_size for i in infos) > MAX_TOTAL_BYTES:
            problems.append("总大小超过上限")
        if "pack.json" not in names:
            return None, problems + ["缺少 pack.json"]
        try:
            manifest = json.loads(archive.read("pack.json").decode("utf-8"))
        except (ValueError, UnicodeDecodeError) as error:
            return None, problems + [f"pack.json 解析失败: {error}"]
        problems += validate_manifest(manifest)
        listed = {entry["path"]: entry
                  for entry in manifest.get("contents", [])}
        for name in names:
            if name != "pack.json" and name not in listed:
                problems.append(f"清单外文件: {name}")
        for name, entry in listed.items():
            if name not in names:
                problems.append(f"缺失文件: {name}")
                continue
            data = archive.read(name)
            if len(data) != entry.get("bytes"):
                problems.append(f"字节数不匹配: {name}")
            if hashlib.sha256(data).hexdigest() != entry.get("sha256"):
                problems.append(f"哈希不匹配: {name}")
    return manifest, problems


def cmd_verify(path: Path) -> int:
    manifest, problems = read_pack(path)
    if manifest:
        print(f"{manifest.get('name')} ({manifest.get('id')}) "
              f"v{manifest.get('version')} type={manifest.get('type')} "
              f"作者={manifest.get('author')}")
        permissions = manifest.get("permissions", [])
        print("权限: " + (", ".join(permissions) if permissions else "零权限"))
    if problems:
        for problem in problems:
            print(f"拒绝: {problem}")
        return 1
    print(f"校验通过: {len(manifest['contents'])} 个内容文件，哈希全部匹配")
    return 0


def cmd_list(path: Path) -> int:
    manifest, problems = read_pack(path)
    if manifest is None:
        for problem in problems:
            print(f"拒绝: {problem}")
        return 1
    print(f"{manifest['name']} ({manifest['id']}) v{manifest['version']} "
          f"[{manifest['type']}] 作者 {manifest['author']}")
    if manifest.get("description"):
        print(manifest["description"])
    for entry in manifest.get("contents", []):
        mark = " (预览)" if entry["path"] == manifest.get("preview") else ""
        print(f"  {entry['path']}  {entry['bytes']} bytes  "
              f"sha256:{entry['sha256'][:12]}…{mark}")
    return 1 if problems else 0


def cmd_extract(path: Path, dest: Path) -> int:
    manifest, problems = read_pack(path)
    if problems:
        for problem in problems:
            print(f"拒绝解包: {problem}", file=sys.stderr)
        return 1
    dest.mkdir(parents=True, exist_ok=True)
    root = dest.resolve()
    with zipfile.ZipFile(path) as archive:
        for name in archive.namelist():
            target = (root / name).resolve()
            if root not in target.parents and target != root:
                print(f"拒绝解包: 路径逃逸 {name}", file=sys.stderr)
                return 1
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(archive.read(name))
    print(f"已解包 {manifest['id']} -> {dest}")
    return 0


def main(argv) -> int:
    if len(argv) < 3:
        print(__doc__)
        return 2
    command, args = argv[1], [Path(a) for a in argv[2:]]
    if command == "pack" and len(args) == 2:
        return cmd_pack(args[0], args[1])
    if command == "verify" and len(args) == 1:
        return cmd_verify(args[0])
    if command == "list" and len(args) == 1:
        return cmd_list(args[0])
    if command == "extract" and len(args) == 2:
        return cmd_extract(args[0], args[1])
    print(__doc__)
    return 2


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
