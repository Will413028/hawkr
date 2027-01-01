#!/usr/bin/env python3

from __future__ import annotations

import json
import sys
from pathlib import Path

ALLOWLIST = Path(__file__).resolve().parent / "expected-skips.json"


def load_allowlist() -> dict[str, str]:
    if not ALLOWLIST.is_file():
        return {}
    raw = json.loads(ALLOWLIST.read_text(encoding="utf-8"))
    return {k: v for k, v in raw.items() if not k.startswith("//")}


def main() -> int:
    allow = load_allowlist()
    seen: set[str] = set()
    packages: set[str] = set()
    for line in sys.stdin:
        line = line.strip()
        if not line or not line.startswith("{"):
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        if ev.get("Action") in ("output", "build-output"):
            sys.stdout.write(ev.get("Output", ""))
        if pkg := ev.get("Package"):
            packages.add(pkg)
        if ev.get("Action") == "skip" and "Test" in ev:
            seen.add(f"{ev.get('Package', '?')}::{ev['Test']}")

    failed = False
    undeclared = sorted(seen - set(allow))
    if undeclared:
        failed = True
        print("\n未登記的 skip（測試被跳過，但沒有人宣告過這個決定）：\n", file=sys.stderr)
        for key in undeclared:
            print(f"  ✘ {key}", file=sys.stderr)
        print(
            "\n先問：它為什麼跳過？如果是環境不符（連不到某個服務、缺某個變數），"
            "\n那多半代表這支測試從來沒有真的跑過。正解是讓它能跑，不是登記進清單。"
            "\n真的只能跳過時，在 scripts/expected-skips.json 加一行並寫清楚理由。",
            file=sys.stderr,
        )

    stale = sorted(k for k in set(allow) - seen if k.rsplit("::", 1)[0] in packages)
    if stale:
        failed = True
        print(
            "\n清單中有已經不再發生的 skip（測試修好了或被刪了，清單沒跟上）：\n",
            file=sys.stderr,
        )
        for key in stale:
            print(f"  ✘ {key}   理由：{allow[key]}", file=sys.stderr)
        print(
            "\n從 scripts/expected-skips.json 移除這些條目。"
            "\n留著會讓清單慢慢變成墳場，下一個人就分不清哪些還成立。",
            file=sys.stderr,
        )

    if not packages:
        failed = True
        print("\n沒有讀到任何 go test -json 事件。", file=sys.stderr)
    if not failed:
        print(
            f"skip 檢查通過：{len(seen)} 支跳過的測試全部已登記，"
            f"且本輪跑過的 {len(packages)} 個 package 內沒有過時條目。"
        )
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
