#!/usr/bin/env python3
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
SELLER = ROOT / "internal/modules/seller"
PACKAGES = ["suspension", "closing", "retain", "purge", "stint", "kyc", "onboarding", "profile"]
REPORT_ONLY = ["devseed"]
TABLES = {
    "cases", "reports", "report_supplements", "report_evidence", "report_case_moves", "case_inquiries",
    "case_inquiry_reply_evidence", "authority_orders", "authority_order_targets",
    "authority_order_prepurged_stores", "authority_target_notice_history", "authority_order_hold_extensions",
    "authority_order_missing_evidence", "authority_order_prepurged_accounts", "finding_reports",
    "finding_moderation_reports", "finding_authority_orders", "evidence_accesses", "governance_notes",
    "violations", "measures", "measure_findings", "measure_contents", "measure_revisions", "measure_requests",
    "measure_request_evidence", "match_reviews", "measure_linked_reviews",
}

objects = (SELLER / "db/objects.sql").read_text()
definitions = {}
for chunk in re.split(r"(?m)^(?=CREATE )", objects):
    found = re.match(r"CREATE (?:OR REPLACE )?(?:VIEW|FUNCTION) seller\.(\w+)", chunk)
    if found:
        definitions[found.group(1)] = chunk


def references(sql, seen):
    names = set(re.findall(r"\bseller\.(\w+)", sql))
    out = names & TABLES
    for name in names & definitions.keys():
        if name not in seen:
            seen.add(name)
            out |= references(definitions[name], seen)
    return out


queries = {}
for path in sorted((SELLER / "db/queries").glob("*.sql")):
    for chunk in re.split(r"(?m)^(?=-- name: )", path.read_text()):
        found = re.match(r"-- name: (\w+) ", chunk)
        if found:
            queries[found.group(1)] = references(chunk, set())


def used(package):
    out = set()
    for path in sorted((SELLER / "internal" / package).glob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        out |= set(re.findall(r"\.(\w+)\(", path.read_text())) & queries.keys()
    return sorted(out)


assert len(TABLES) == 28
bad = 0
for package in PACKAGES + REPORT_ONLY:
    names = used(package)
    hits = [(n, sorted(queries[n])) for n in names if queries[n]]
    print(f"{package}: {len(names)} queries, {len(hits)} touch the 28 tables")
    for name, tables in hits:
        print(f"  {name}: {', '.join(tables)}")
    if package in PACKAGES:
        bad += len(hits)
print(f"violations: {bad}")
sys.exit(1 if bad else 0)
