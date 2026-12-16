#!/usr/bin/env python3
"""Validate DeskBrain widget plugin packages (docs/PLUGIN_SDK.md).

Checks every manifest under widgets/ and examples/plugins/: reverse-domain
id, semver, entry file exists and stays inside the package, size tiers and
permissions are on the whitelist, ids are unique, and widgets/catalog.json
matches what is on disk. Exit code 1 with one line per problem.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PERMISSIONS = {"network", "storage", "system-info", "media-control"}
SIZES = {"small", "medium", "large", "wide"}
ID_RE = re.compile(r"^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?){2,}$")
SEMVER_RE = re.compile(r"^\d+\.\d+\.\d+$")

def check_package(folder: Path, errors: list) -> dict | None:
    manifest_path = folder / "manifest.json"
    if not manifest_path.exists():
        errors.append(f"{folder}: missing manifest.json")
        return None
    try:
        m = json.loads(manifest_path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as e:
        errors.append(f"{manifest_path}: invalid JSON: {e}")
        return None
    for field in ("id", "name", "version", "author", "entry", "sizes"):
        if not m.get(field):
            errors.append(f"{manifest_path}: missing field {field}")
    if m.get("id") and not ID_RE.match(m["id"]):
        errors.append(f"{manifest_path}: id is not reverse-domain: {m['id']}")
    if m.get("version") and not SEMVER_RE.match(m["version"]):
        errors.append(f"{manifest_path}: version is not semver: {m['version']}")
    if m.get("minDeskBrain") and not SEMVER_RE.match(m["minDeskBrain"]):
        errors.append(f"{manifest_path}: minDeskBrain is not semver")
    entry = m.get("entry", "")
    if entry and (".." in entry or entry.startswith("/") or ":" in entry):
        errors.append(f"{manifest_path}: entry escapes package: {entry}")
    elif entry and not (folder / entry).exists():
        errors.append(f"{manifest_path}: entry not found: {entry}")
    for size in m.get("sizes", []):
        if size not in SIZES:
            errors.append(f"{manifest_path}: unknown size tier {size}")
    for permission in m.get("permissions", []):
        if permission not in PERMISSIONS:
            errors.append(f"{manifest_path}: unknown permission {permission}")
    return m

def main() -> int:
    errors: list = []
    seen: dict = {}
    packages = []
    for base in (ROOT / "widgets", ROOT / "examples" / "plugins"):
        if not base.exists():
            continue
        for folder in sorted(p for p in base.iterdir() if p.is_dir()):
            m = check_package(folder, errors)
            if m:
                packages.append((folder, m))
                if m["id"] in seen:
                    errors.append(f"duplicate plugin id {m['id']}: {folder} and {seen[m['id']]}")
                seen[m["id"]] = folder
    catalog_path = ROOT / "widgets" / "catalog.json"
    if catalog_path.exists():
        catalog = json.loads(catalog_path.read_text(encoding="utf-8"))
        listed = {w["id"] for w in catalog.get("widgets", [])}
        if listed != set(seen):
            errors.append(f"widgets/catalog.json ids {sorted(listed)} != packages {sorted(seen)}")
    else:
        errors.append("widgets/catalog.json missing")
    for error in errors:
        print("ERROR", error)
    print(f"{len(packages)} plugin packages, {len(errors)} errors")
    return 1 if errors else 0

if __name__ == "__main__":
    sys.exit(main())
