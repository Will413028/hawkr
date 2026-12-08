#!/usr/bin/env python3

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ALLOWLIST = ROOT / "scripts" / "expected-skips.json"
STATE = Path("/tmp/.check-test-skips-seen.json")


def load_allowlist() -> dict[str, str]:
    if not ALLOWLIST.is_file():
        return {}
    raw = json.loads(ALLOWLIST.read_text(encoding="utf-8"))
    return {k: v for k, v in raw.items() if not k.startswith("//")}


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--module", default="", help="模組相對路徑，只用於訊息")
    ap.add_argument(
        "--final",
        action="store_true",
        help="所有模組跑完後執行，檢查清單中有沒有已經不再發生的條目",
    )
    ap.add_argument("--reset", action="store_true", help="清掉跨模組累積狀態")
    args = ap.parse_args()

    if args.reset and STATE.exists():
        STATE.unlink()

    allow = load_allowlist()
    seen: set[str] = set()
    packages: set[str] = set()
    if STATE.exists():
        state = json.loads(STATE.read_text(encoding="utf-8"))
        if isinstance(state, dict):
            seen = set(state.get("seen", []))
            packages = set(state.get("packages", []))
        else:
            seen = set(state)

    undeclared: list[tuple[str, str]] = []
    if not sys.stdin.isatty():
        for line in sys.stdin:
            line = line.strip()
            if not line or not line.startswith("{"):
                continue
            try:
                ev = json.loads(line)
            except json.JSONDecodeError:
                continue
            if ev.get("Action") == "output":
                sys.stdout.write(ev.get("Output", ""))
            if pkg := ev.get("Package"):
                packages.add(pkg)
            if ev.get("Action") != "skip" or "Test" not in ev:
                continue
            key = f"{ev.get('Package', '?')}::{ev['Test']}"
            seen.add(key)
            if key not in allow:
                undeclared.append((key, args.module))

    STATE.write_text(
        json.dumps({"seen": sorted(seen), "packages": sorted(packages)}),
        encoding="utf-8",
    )

    failed = False
    if undeclared:
        failed = True
        print("\n未登記的 skip（測試被跳過，但沒有人宣告過這個決定）：\n", file=sys.stderr)
        for key, mod in undeclared:
            print(f"  ✘ {key}" + (f"   [{mod}]" if mod else ""), file=sys.stderr)
        print(
            "\n先問：它為什麼跳過？如果是環境不符（連不到某個服務、缺某個變數），"
            "\n那多半代表這支測試從來沒有真的跑過——本 repo 已經有五批這種測試，"
            "\n其中兩批一跑就 FAIL。正解是讓它能跑（miniredis / testcontainers），"
            "\n不是登記進清單。"
            "\n真的只能跳過時，在 scripts/expected-skips.json 加一行並寫清楚理由。",
            file=sys.stderr,
        )

    if args.final:
        stale = sorted(
            k for k in set(allow) - seen if k.rsplit("::", 1)[0] in packages
        )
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
        if not failed:
            print(
                f"skip 檢查通過：{len(seen)} 支跳過的測試全部已登記，"
                f"且本輪跑過的 {len(packages)} 個 package 內沒有過時條目。"
            )
        STATE.unlink(missing_ok=True)

    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
