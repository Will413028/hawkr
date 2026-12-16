#!/usr/bin/env python3

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
JAVA_ROOT = REPO_ROOT / "services" / "java"

IT_GLOB = "*IT.java"
INCLUDE_PATTERN = re.compile(r"<include>\s*\*\*/\*IT\.java\s*</include>")


def main() -> int:
    if not JAVA_ROOT.is_dir():
        print(f"🔴 找不到 {JAVA_ROOT} ⇒ 本檢查的掃描範圍不存在，不是「沒有問題」",
              file=sys.stderr)
        return 2

    modules = sorted(p for p in JAVA_ROOT.iterdir()
                     if p.is_dir() and (p / "pom.xml").is_file())
    if not modules:
        print(f"🔴 {JAVA_ROOT} 底下掃不到任何含 pom.xml 的模組 ⇒ 掃描器壞了",
              file=sys.stderr)
        return 2

    total_its = sum(len(list((m / "src" / "test").rglob(IT_GLOB)))
                    for m in modules if (m / "src" / "test").is_dir())
    if total_its == 0:
        print("🔴 全部模組都掃不到任何 *IT.java ⇒ 掃描器壞了，而不是「沒有 IT 測試」",
              file=sys.stderr)
        return 2

    problems = []
    checked = 0
    for module in modules:
        test_root = module / "src" / "test"
        if not test_root.is_dir():
            continue
        its = sorted(test_root.rglob(IT_GLOB))
        if not its:
            continue
        checked += 1
        pom = (module / "pom.xml").read_text(encoding="utf-8")
        if not INCLUDE_PATTERN.search(pom):
            problems.append((module.name, [p.name for p in its]))

    if problems:
        print("🔴 以下模組有 *IT.java，但 surefire 的 includes 沒有涵蓋它們 ⇒ "
              "那些測試在 CI 上被**靜默跳過**（零命中是綠燈）：", file=sys.stderr)
        for name, its in problems:
            print(f"   {name}: {', '.join(its)}", file=sys.stderr)
        print("", file=sys.stderr)
        print("   修法：在該模組 pom.xml 的 maven-surefire-plugin <configuration> 內加", file=sys.stderr)
        print("     <includes>", file=sys.stderr)
        print("       <include>**/Test*.java</include>", file=sys.stderr)
        print("       <include>**/*Test.java</include>", file=sys.stderr)
        print("       <include>**/*Tests.java</include>", file=sys.stderr)
        print("       <include>**/*TestCase.java</include>", file=sys.stderr)
        print("       <include>**/*IT.java</include>", file=sys.stderr)
        print("     </includes>", file=sys.stderr)
        print("   ⚠️ 四個預設 pattern 一定要一起寫："
              "宣告 includes 會**覆蓋**預設，只寫 *IT.java 會讓其他測試全部消失。",
              file=sys.stderr)
        return 1

    print(f"✅ surefire includes OK（{checked} 個模組有 *IT.java，"
          f"全部已涵蓋；共掃到 {total_its} 個 IT 檔）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
