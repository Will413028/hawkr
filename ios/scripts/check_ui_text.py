#!/usr/bin/env python3
import importlib.util
import json
import re
import sys
from pathlib import Path

IOS = Path(__file__).resolve().parents[1]
ROOTS = ("Hawkr", "HawkrKit/Sources")
LANGUAGE = "zh-Hant"
CJK = re.compile(
    "[\u2e80-\u303f\u3040-\u312f\u31a0-\u31ff\u3400-\u4dbf\u4e00-\u9fff"
    "\uac00-\ud7af\uf900-\ufaff\ufe30-\ufe4f\uff00-\uffef\U00020000-\U0003ffff]"
)
UNICODE_ESCAPE = re.compile(r"\\#*u\{([0-9a-fA-F]{1,8})\}")

spec = importlib.util.spec_from_file_location("check_no_comments", IOS.parent / "scripts" / "check-no-comments.py")
swift = importlib.util.module_from_spec(spec)
spec.loader.exec_module(swift)


def decoded(text):
    return UNICODE_ESCAPE.sub(lambda m: chr(min(int(m[1], 16), 0x10FFFF)), text)


def hardcoded_text(name, src, keys):
    found = []
    for kind, start, text in swift.scan_swift(src):
        if kind != "string":
            continue
        for offset, line in enumerate(text.split("\n")):
            number = src.count("\n", 0, start) + 1 + offset
            if CJK.search(decoded(line)):
                found.append(f"{name}:{number}: 字串寫死中日韓文字，改放 xcstrings")
            elif line in keys:
                found.append(f"{name}:{number}: {line}: 改用 Xcode 由 xcstrings 產生的符號")
    return found


def string_units(node):
    if isinstance(node, dict):
        for key, value in node.items():
            if key == "stringUnit":
                yield value
            else:
                yield from string_units(value)


def missing_translations(name, strings):
    if not strings:
        return [f"{name}: 沒有任何 key"]
    found = []
    for key, entry in strings.items():
        if entry.get("extractionState") != "manual":
            found.append(f"{name}: {key}: extractionState 要是 manual，Xcode 才會產生符號")
        units = list(string_units(entry.get("localizations", {}).get(LANGUAGE, {})))
        if not units:
            found.append(f"{name}: {key}: 缺少 {LANGUAGE} 翻譯")
        elif any(unit.get("state") != "translated" for unit in units):
            found.append(f"{name}: {key}: {LANGUAGE} 的 state 不是 translated")
        elif any(not unit.get("value", "").strip() for unit in units):
            found.append(f"{name}: {key}: {LANGUAGE} 的值是空的")
    return found


def source_files(ios, root, suffix):
    return sorted(p for p in (ios / root).rglob(f"*{suffix}") if p.is_file() and "gen" not in p.relative_to(ios).parts)


def check(ios):
    paths = [p for root in ROOTS for p in source_files(ios, root, ".xcstrings")]
    catalogs = {p.relative_to(ios).as_posix(): json.loads(p.read_text(encoding="utf-8"))["strings"] for p in paths}
    keys = {key for strings in catalogs.values() for key in strings}
    found = [] if catalogs else ["沒有掃到任何 xcstrings 檔"]
    for root in ROOTS:
        sources = source_files(ios, root, ".swift")
        if not sources:
            found.append(f"{root}: 沒有掃到任何 Swift 檔")
        for path in sources:
            found += hardcoded_text(path.relative_to(ios).as_posix(), path.read_text(encoding="utf-8"), keys)
    for name, strings in catalogs.items():
        found += missing_translations(name, strings)
    return found


def main(ios=IOS):
    found = check(Path(ios))
    if found:
        print("\n".join(found), file=sys.stderr)
        return 1
    print("介面文字檢查通過。")
    return 0


if __name__ == "__main__":
    sys.exit(main(*sys.argv[1:]))
