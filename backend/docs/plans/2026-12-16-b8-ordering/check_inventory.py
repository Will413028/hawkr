import csv
import re
import sys
from pathlib import Path

ROOT = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parent
DESIGN = (
    Path(sys.argv[2])
    if len(sys.argv) > 2
    else ROOT.parents[1] / "modules" / "ordering"
)
DEST_HEADERS = ("建議去向", "新模組去向")


def read_rows(path):
    with open(path, encoding="utf-8", newline="") as fh:
        lines = [ln for ln in fh if not ln.startswith("#")]
    reader = csv.reader(lines)
    rows = [r for r in reader if r]
    return rows[0], rows[1:]


def dest_index(header):
    for i, name in enumerate(header):
        if name in DEST_HEADERS:
            return i
    return None


def row_key(name, header, row):
    if name.endswith("rpc.csv"):
        return row[header.index("method")]
    if name.endswith("rest.csv"):
        return "%s %s" % (row[header.index("method")], row[header.index("path")])
    return None


def collect():
    errors = []
    keys = set()
    files = sorted(ROOT.glob("inventory/*.csv")) + sorted(ROOT.glob("inventory/aftersales/*.csv"))
    total = 0
    for path in files:
        rel = str(path.relative_to(ROOT / "inventory"))
        header, rows = read_rows(path)
        idx = dest_index(header)
        if idx is None:
            errors.append("%s: no destination column" % rel)
            continue
        for n, row in enumerate(rows, start=1):
            total += 1
            if len(row) != len(header):
                errors.append("%s row %d: %d cells, header has %d" % (rel, n, len(row), len(header)))
                continue
            if not row[idx].strip():
                errors.append("%s row %d (%s): empty %s" % (rel, n, row[0][:40], header[idx]))
            key = row_key(rel, header, row)
            if key:
                keys.add("%s:%s" % (rel, key))
    return errors, keys, total, len(files)


def design_rows():
    if DESIGN.is_dir():
        text = "\n".join(f.read_text(encoding="utf-8") for f in sorted(DESIGN.glob("*.md")))
    else:
        text = DESIGN.read_text(encoding="utf-8")
    out = []
    header = None
    for ln in text.splitlines():
        if not ln.startswith("|"):
            header = None
            continue
        cells = [c.strip() for c in ln.strip().strip("|").split("|")]
        if "對應 inventory" in cells and "新增理由" in cells:
            header = cells
            continue
        if header is None or set("".join(cells)) <= set("-: "):
            continue
        if len(cells) != len(header):
            out.append((ln, None, None, None))
            continue
        rec = dict(zip(header, cells))
        out.append((ln, rec["方法"], rec["對應 inventory"], rec["新增理由"]))
    return out


def main():
    errors, keys, total, nfiles = collect()
    rows = design_rows()
    if not rows:
        errors.append("design doc: no method table with 對應 inventory／新增理由 columns")
    refs_used = 0
    for ln, method, refs, reason in rows:
        if method is None:
            errors.append("design doc: malformed table row: %s" % ln[:80])
            continue
        found = re.findall(r"`([^`]+)`", refs)
        if not found and not reason.strip("— "):
            errors.append("design doc: %s maps to no inventory row and gives no reason" % method)
        for ref in found:
            refs_used += 1
            if ref not in keys:
                errors.append("design doc: %s references missing inventory row %s" % (method, ref))
    print("inventory rows: %d in %d files; design methods: %d; refs: %d" % (total, nfiles, len(rows), refs_used))
    if errors:
        for e in errors:
            print("FAIL", e)
        return 1
    print("OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
