#!/usr/bin/env python3

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

REPO = Path(__file__).resolve().parent.parent
RULES_DIR = REPO / "monitoring/prometheus/rules"
SQL_EXPORTERS = [
    REPO / "monitoring/sql-exporter/sql_exporter.yml",
]
GO_ROOTS = [REPO / "services", REPO / "pkg", REPO / "gateway"]

CONSUMED_RE = re.compile(r"\b(invoice_[a-z0-9_]+|invoice:[a-z0-9_:]+)")
STRING_RE = re.compile(r"\"[^\"]*\"|'[^']*'")
DERIVED_SUFFIXES = ("_count", "_sum", "_bucket")

GO_NAME_RE = re.compile(r"""Name:\s*"(invoice_[a-z0-9_]+)"|Name:\s+"(invoice_[a-z0-9_]+)\"""")


def collect_consumed() -> dict[str, set[str]]:
    out: dict[str, set[str]] = {}
    files = sorted(RULES_DIR.glob("*.yml")) + sorted(RULES_DIR.glob("*.yaml"))
    if not files:
        die(f"{RULES_DIR} 底下沒有任何規則檔 —— 檔案被搬走了？")
    for path in files:
        doc = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
        for group in doc.get("groups") or []:
            gname = group.get("name", "?")
            for rule in group.get("rules") or []:
                expr = rule.get("expr")
                if not isinstance(expr, str):
                    continue
                who = rule.get("alert") or rule.get("record") or "?"
                for name in CONSUMED_RE.findall(STRING_RE.sub(" ", expr)):
                    out.setdefault(name, set()).add(f"{path.name}:{gname}:{who}")
    return out


OBSERVE_RE = re.compile(r"\.(Inc\(\)|Observe\(|Set\(|Add\(\s*(?!0\s*\))|Dec\(\))")
BIND_RE = re.compile(
    r"^[ \t]*(?:var[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)[ \t]*[:=][ \t]*promauto\.New[A-Za-z]*\(",
    re.MULTILINE,
)


def go_metric_bindings() -> dict[str, tuple[str, Path]]:
    out: dict[str, tuple[str, Path]] = {}
    for root in GO_ROOTS:
        if not root.is_dir():
            continue
        for go in sorted(root.rglob("*.go")):
            if go.name.endswith("_test.go"):
                continue
            text = go.read_text(encoding="utf-8", errors="replace")
            if "invoice_" not in text:
                continue
            for m in GO_NAME_RE.finditer(text):
                series = m.group(1) or m.group(2)
                head = text[: m.start()]
                bind = None
                for b in BIND_RE.finditer(head):
                    bind = b.group(1)
                out[series] = (bind or "", go)
    return out


FUNC_RE = re.compile(r"^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*[\(\[]", re.MULTILINE)
HELPER_RE = re.compile(r"^[Oo]bserve")


def _funcs(text: str) -> list[tuple[int, int, str]]:
    marks = [(m.start(), m.group(1)) for m in FUNC_RE.finditer(text)]
    out = []
    for i, (start, name) in enumerate(marks):
        end = marks[i + 1][0] if i + 1 < len(marks) else len(text)
        out.append((start, end, name))
    return out


def _enclosing(funcs: list[tuple[int, int, str]], off: int) -> str:
    for start, end, name in funcs:
        if start <= off < end:
            return name
    return ""


def unobserved_go_metrics() -> dict[str, str]:
    bindings = go_metric_bindings()
    if not bindings:
        die("一個 Go 側 invoice metric 綁定都沒解析到 —— 解析壞了，不是「真的沒有」")

    sources: list[tuple[Path, str]] = []
    for root in GO_ROOTS:
        if not root.is_dir():
            continue
        for go in sorted(root.rglob("*.go")):
            if go.name.endswith("_test.go"):
                continue
            sources.append((go, go.read_text(encoding="utf-8", errors="replace")))

    def helper_has_caller(helper: str, decl_text: str) -> bool:
        call_re = re.compile(r"\b" + re.escape(helper) + r"\s*\(")
        for _, text in sources:
            funcs = _funcs(text)
            for c in call_re.finditer(text):
                if _enclosing(funcs, c.start()) != helper:
                    return True
        _ = decl_text
        return False

    bad: dict[str, str] = {}
    for series, (ident, decl) in sorted(bindings.items()):
        if not ident:
            bad[series] = f"{decl.relative_to(REPO)}：認不出綁定它的識別字（本檢查只認 promauto.New* 的兩種寫法）"
            continue
        use_re = re.compile(r"\b" + re.escape(ident) + r"\b")
        observed = False
        helpers_seen: set[str] = set()
        for _, text in sources:
            funcs = _funcs(text)
            for u in use_re.finditer(text):
                chain = text[u.end() : u.end() + 240].split(";")[0]
                if not OBSERVE_RE.search(chain):
                    continue
                enclosing = _enclosing(funcs, u.start())
                if enclosing and HELPER_RE.match(enclosing):
                    helpers_seen.add(enclosing)
                    if not helper_has_caller(enclosing, text):
                        continue
                observed = True
                break
            if observed:
                break
        if not observed:
            why = f"識別字 {ident} 全服務沒有任何一處 .Inc()／.Observe()／.Set()／.Add(非 0)"
            if helpers_seen:
                why = (
                    f"觀測只寫在 {'／'.join(sorted(helpers_seen))} 裡，而那個 helper "
                    "**沒有任何呼叫端** ⇒ 那一句永遠不會執行"
                )
            bad[series] = f"{decl.relative_to(REPO)}：{why}"
    return bad


def collect_produced() -> set[str]:
    produced: set[str] = set(go_metric_bindings())

    for path in SQL_EXPORTERS:
        if not path.is_file():
            continue
        for line in path.read_text(encoding="utf-8").splitlines():
            m = re.match(r"\s*-\s*metric_name:\s*(invoice_[a-z0-9_]+)\s*$", line)
            if m:
                produced.add(m.group(1))

    for path in sorted(RULES_DIR.glob("*.yml")):
        doc = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
        for group in doc.get("groups") or []:
            for rule in group.get("rules") or []:
                rec = rule.get("record")
                if isinstance(rec, str) and (rec.startswith("invoice_") or rec.startswith("invoice:")):
                    produced.add(rec)

    return produced


def die(msg: str) -> None:
    print(f"FAIL: {msg}", file=sys.stderr)
    sys.exit(1)


def main() -> int:
    consumed = collect_consumed()
    produced = collect_produced()

    if not consumed:
        die("規則檔裡一個 invoice_* series 都沒解析到 —— 解析壞了，不是「都很乾淨」")
    if not produced:
        die("一個 invoice_* 生產者都沒解析到 —— 解析壞了，不是「真的沒有」")

    orphans: dict[str, set[str]] = {}
    for name, where in sorted(consumed.items()):
        if name in produced:
            continue
        base = next(
            (name[: -len(s)] for s in DERIVED_SUFFIXES if name.endswith(s) and name[: -len(s)] in produced),
            None,
        )
        if base:
            continue
        orphans[name] = where

    unobserved = unobserved_go_metrics()

    print(
        f"invoice metric producers: 被引用 {len(consumed)} 個、找到生產者 {len(produced)} 個、"
        f"Go 側註冊 {len(go_metric_bindings())} 個"
    )
    if unobserved:
        print("", file=sys.stderr)
        print("以下 Go 指標**有註冊、零觀測** ⇒ 序列存在但恆為 0，", file=sys.stderr)
        print("在 `> 0` 與比率型告警上與「一切正常」完全一樣：", file=sys.stderr)
        for name, why in unobserved.items():
            print(f"  - {name}\n      {why}", file=sys.stderr)
        print("", file=sys.stderr)
        print("修法：把觀測接到它唯一的發生點上（指標放在該 package，不要跨依賴方向），", file=sys.stderr)
        print("或連同告警一起移除並在設計書說明。**預先展開不算觀測。**", file=sys.stderr)
    if orphans:
        print("", file=sys.stderr)
        print("以下 series 被規則引用但**沒有任何生產者** ⇒ 對應規則永遠不會 fire：", file=sys.stderr)
        for name, where in orphans.items():
            print(f"  - {name}", file=sys.stderr)
            for w in sorted(where):
                print(f"      引用者 {w}", file=sys.stderr)
        print("", file=sys.stderr)
        print("修法二選一（不得只刪告警了事，除非那個風險真的不需要被看見）：", file=sys.stderr)
        print("  a) 補生產者：Go 側 promauto 的 Name 欄位，或 sql-exporter 的 metric_name", file=sys.stderr)
        print("  b) 這個風險已由別的機制覆蓋 ⇒ 連同告警一起移除，並在 58 號設計書 §8.2.3／§8.2.4 說明", file=sys.stderr)
    if orphans or unobserved:
        return 1

    print("OK：每個被引用的 invoice series 都有生產者，且每個 Go 指標都真的被觀測")
    return 0


if __name__ == "__main__":
    sys.exit(main())
