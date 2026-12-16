#!/usr/bin/env python3
"""Build store/catalog.json, the OFFLINE local store catalog.

Curated from the built-in 237 resources + 12 widgets + the example packs
under store/packs/. There is no server and no real download: ratings and
download counts are deterministic sample data, labelled as such in the
output ("sampleData": true). Re-running produces identical bytes.
"""
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
KIND_TO_TYPE = {"theme": "theme", "wallpaper": "wallpaper", "icon": "icons",
                "widget-skin": "widget-skin", "cursor": "cursor",
                "sound": "sound", "dynamic-wallpaper": "dynamic"}
KIND_LABEL = {"theme": "主题", "wallpaper": "壁纸", "icon": "图标",
              "widget-skin": "组件皮肤", "cursor": "光标", "sound": "音效",
              "dynamic-wallpaper": "动态壁纸"}
# Curated picks per kind (ids from resources/catalog.json).
PICKS = {
    "theme": 6, "wallpaper": 6, "icon": 6, "widget-skin": 4,
    "cursor": 4, "sound": 4, "dynamic-wallpaper": 6,
}


def sample_stats(seed: str):
    digest = int(hashlib.sha256(seed.encode()).hexdigest()[:8], 16)
    rating = round(4.0 + (digest % 10) / 10.0, 1)      # 4.0..4.9 示例
    downloads = 100 + digest % 9900                     # 示例下载量
    return rating, downloads


def entry(**kwargs):
    rating, downloads = sample_stats(kwargs["id"])
    kwargs.setdefault("rating", rating)
    kwargs.setdefault("downloads", downloads)
    kwargs.setdefault("featured", False)
    return kwargs


def main() -> int:
    entries = []
    # Example packs first, featured: these are real .dbpack sources.
    for pack_dir in sorted((ROOT / "store/packs").iterdir()):
        manifest = json.loads(
            (pack_dir / "pack.json").read_text(encoding="utf-8"))
        size = sum(p.stat().st_size for p in pack_dir.rglob("*") if p.is_file())
        entries.append(entry(
            id=manifest["id"], name=manifest["name"],
            author=manifest["author"], type=manifest["type"],
            version=manifest["version"],
            description=manifest.get("description", ""),
            category="精选包", tags=[manifest["type"], "示例包"],
            sizeBytes=size, featured=True,
            packPath=f"store/packs/{pack_dir.name}"))
    # Curated built-in resources.
    catalog = json.loads(
        (ROOT / "resources/catalog.json").read_text(encoding="utf-8"))
    by_kind = {}
    for item in catalog["entries"]:
        by_kind.setdefault(item["kind"], []).append(item)
    for kind, count in PICKS.items():
        for item in sorted(by_kind.get(kind, []),
                           key=lambda e: e["id"])[:count]:
            entries.append(entry(
                id=f"builtin.{item['id']}", name=item["id"],
                author="DeskBrain", type=KIND_TO_TYPE[kind],
                version="1.0.0",
                description=f"内置{KIND_LABEL[kind]}（{item.get('style', '')}），"
                            "离线可用。",
                category=KIND_LABEL[kind],
                tags=[kind, item.get("style", "")],
                sizeBytes=item.get("bytes", 0),
                packPath=f"resources/{item['path']}"))
    # The 12 built-in widgets (component plugins, zero-permission default).
    widgets = json.loads(
        (ROOT / "widgets/catalog.json").read_text(encoding="utf-8"))
    for widget in widgets["widgets"]:
        entries.append(entry(
            id=widget["id"], name=widget["name"], author="DeskBrain",
            type="bundle", version="1.0.0",
            description="内置组件插件，权限：" +
                        ("、".join(widget["permissions"]) or "零权限") + "。",
            category="组件", tags=["widget", "组件"],
            sizeBytes=(ROOT / widget["path"]).stat().st_size,
            packPath=widget["path"]))
    output = {
        "version": 1,
        "sampleData": True,
        "note": "本地离线目录：评分与下载量为示例数据，无服务器、无真实下载。",
        "entries": entries,
    }
    target = ROOT / "store/catalog.json"
    target.write_text(json.dumps(output, ensure_ascii=False, indent=2) + "\n",
                      encoding="utf-8")
    print(f"store/catalog.json: {len(entries)} entries "
          f"(6 示例包 + {len(entries) - 6 - 12} 精选资源 + 12 组件)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
