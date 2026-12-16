import csv
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[4]
VALID = {"—", "2b1", "2b2", "2b3", "2b4", "2b5", "6a", "9", "2b2/2b3（依模組）", "2b2（Go）／2b4（TS）"}


def main():
    inv = Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "inventory.csv"
    with open(inv, encoding="utf-8", newline="") as fh:
        rows = list(csv.DictReader(fh))
    errors = []
    listed = set()
    for r in rows:
        r["path"] = r["path"].strip("`")
        listed.add(r["path"])
        for k in ("類別", "去向", "子步驟"):
            if not (r.get(k) or "").strip():
                errors.append("%s: %s 空白" % (r["path"], k))
        if r["子步驟"] not in VALID:
            errors.append("%s: 子步驟 %s 不在 %s" % (r["path"], r["子步驟"], sorted(VALID)))
    out = subprocess.run(
        ["rg", "-l", "-i", "twaddr|town_?code|address_?detail|PostalAddress|postal_address", "--glob", "!**/node_modules/**", "--glob", "!backend/docs/plans/2026-12-16-b8-ordering/address/**", "."],
        cwd=REPO, capture_output=True, text=True, check=False,
    ).stdout.split()
    for p in sorted({x.removeprefix("./") for x in out} - listed):
        errors.append("未盤點：%s" % p)
    for e in errors:
        print(e)
    print("rows=%d errors=%d" % (len(rows), len(errors)))
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
