#!/usr/bin/env python3
import csv
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
BACKEND = HERE.parents[2]
MODULES = BACKEND / "internal" / "modules"
INFRA = {
    "DB", "Events", "Jobs", "Now", "Logger", "Log", "NewID", "Inbox", "Audit",
    "NicknameNumber", "ExpiryBatchSize", "MaxConcurrent", "ListenConnConfig", "Live",
    "LLM", "Images", "Providers", "Store", "Process", "Keyring", "Push", "Mail", "ImageURL",
    "SuppressionKeys", "ResendWebhookSecret", "Provider", "Charge", "Executors", "Limits",
    "KYCMAC", "Registry", "StoreCode",
}
LOCKS = re.compile(
    r"((?:\w+\.)?(?:LockAccount|ShareLockAccount|LockActive|LockNotClosed|ShareLockByAccount|"
    r"LockForDeletion|LockNotRetired|LockOpen|LockForSubscription|LockProduct|LockStore|LockStoreClosures))\("
)


def tables():
    out = {"buyer.restock_subscriptions"}
    roots = [MODULES / "seller", MODULES / "moderation"]
    for root in roots:
        for m in re.finditer(r"^CREATE TABLE (\w+\.\w+)", (root / "db/schema.sql").read_text(), re.M):
            out.add(m[1])
    for name in ("contentmatch", "preservation"):
        root = BACKEND / "internal/platform" / name
        if not root.exists():
            root = MODULES / name
        for m in re.finditer(r'^CREATE TABLE "?(\w+)"?\."?(\w+)"?', (root / "db/schema.sql").read_text(), re.M):
            out.add(f"{m[1]}.{m[2]}")
    return out


def packages():
    return {
        f"{m}/internal/{p.name}"
        for m in ("seller", "moderation")
        for p in (MODULES / m / "internal").iterdir()
        if p.is_dir()
    }


def ports():
    out = set()
    for f in MODULES.glob("*/*.go"):
        if f.name.endswith("_test.go"):
            continue
        for body in re.findall(r"^type Deps struct \{\n(.*?)^\}", f.read_text(), re.S | re.M):
            for line in body.splitlines():
                m = re.match(r"\s*([A-Z]\w*(?:, *[A-Z]\w*)*)\s+\S", line)
                if m:
                    out |= {f"{f.parent.name}.{n.strip()}" for n in m[1].split(",") if n.strip() not in INFRA}
    return out


def lock_sites():
    out = set()
    for f in MODULES.rglob("*.go"):
        rel = f.relative_to(MODULES).as_posix()
        if f.name.endswith("_test.go") or "/internal/store/" in rel:
            continue
        fn = ""
        for line in f.read_text().splitlines():
            m = re.match(r"func (?:\(\w+ \*?(\w+)\) )?(\w+)", line)
            if m:
                fn = (m[1] + "." if m[1] else "") + m[2]
                continue
            for c in re.finditer(r"([\w.]+(?:\(ctx\))?)\.(\w+)\(", line):
                call = c[2] if c[1] == "s.d" else c[1].split(".")[-1] + "." + c[2]
                if not LOCKS.fullmatch(call + "("):
                    if call != "Coupon.Lock":
                        continue
                if c[1] in {"m.accounts", "m.counter", "m.closing", "m.profile", "m.account", "module.profile", "q", "s.q(ctx)", "a.guard"}:
                    continue
                out.add(f"{rel}:{fn}#{call}")
    for f in MODULES.glob("*/db/queries/*.sql"):
        for name in set(re.findall(r"pub_lock_\w+", f.read_text())):
            out.add(f"{f.relative_to(MODULES).as_posix()}#{name}")
    return out


def main():
    with (HERE / "module-map.csv").open(newline="") as fh:
        rows = list(csv.DictReader(fh))
    problems = []
    listed = {}
    for i, r in enumerate(rows, 2):
        if None in r or not (r["destination"] or "").strip():
            problems.append(f"第 {i} 行 {r['object']}：去向是空的或欄數不對")
        if r["object"] in listed.setdefault(r["kind"], set()):
            problems.append(f"第 {i} 行 {r['object']}：重複")
        listed[r["kind"]].add(r["object"])
    seller = {t for t in tables() if t.startswith("seller.")}
    if len(seller) != 53:
        problems.append(f"seller 有 {len(seller)} 張表，盤點時是 51，步驟 6a 加 store_closing_reasons 與 store_closure_reasons 後是 53")
    for kind, want in (("table", tables()), ("package", packages()), ("port", ports()), ("lock", lock_sites())):
        have = listed.get(kind, set())
        if not want:
            problems.append(f"{kind}：程式裡一筆都沒找到，檢查腳本失效")
        problems += [f"{kind} 沒有列：{x}" for x in sorted(want - have)]
        planned = {"seller.restrictions"} if kind == "table" else set()
        problems += [f"{kind} 在程式裡找不到：{x}" for x in sorted(have - want - planned)]
        print(f"{kind}：程式 {len(want)}，地圖 {len(have)}")
    for p in problems:
        print(p)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
