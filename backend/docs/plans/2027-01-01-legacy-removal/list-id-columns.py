#!/usr/bin/env python3
import csv
import pathlib
import re
import sys

BACKEND = pathlib.Path(__file__).resolve().parents[3]
OUT = pathlib.Path(__file__).with_name("id-columns.csv")
NOT_ID = re.compile(
    r"(^|_)(seq|version|amount|amounts|price|cents|minor|total|subtotal|fee|fees|net|gross|quota|count|quantity|stock|"
    r"bytes|size|size_bytes|code|threshold|weight|recorded|expected|debited|buyers|orders|units|views|unit|before|after|"
    r"discount|balance|cost|refund|spend|cap|ms|price_min|price_max)$")
OWN = {
    "prospect.prospects.merged_into": "prospect",
    "identity.accounts.id": "account", "identity.admins.id": "admin",
    "adminaudit.records.id": "record", "payment.dispute_orders.assigned_by": "admin",
    "seller.evidence_snapshots.content_id": "store", "buyer.evidence_snapshots.content_id": "buyer",
    "procurement.agent_runs.job_id": "river", "media.staged_uploads.uploader_id": "account",
}
SUFFIX = {
    "account_id": "account", "admin_id": "admin", "store_id": "store", "buyer_id": "buyer",
    "address_id": "address", "prospect_id": "prospect", "acceptance_id": "acceptance",
    "profile_id": "shipping", "zone_id": "shipping", "option_id": "shipping",
    "actor_id": "store|buyer", "party_id": "store|buyer", "author_id": "store|buyer",
}
STEP = {"address": "6", "prospect": "6", "acceptance": "6", "record": "6", "shipping": "7",
        "account": "9", "admin": "9", "store": "10", "buyer": "10", "store|buyer": "10", "river": "不換"}


def rows():
    for schema in sorted(BACKEND.glob("internal/*/*/db/schema.sql")):
        table = ""
        for line in schema.read_text().splitlines():
            if m := re.match(r"CREATE TABLE (\S+)", line):
                table = m[1]
            m = re.match(r"\s+(\w+)\s+(BIGINT(?:\[\])?)", line, re.I)
            if not m:
                continue
            name = f"{table}.{m[1]}"
            identity = bool(re.search(r"GENERATED .* AS IDENTITY", line, re.I))
            key = OWN.get(name) or next((v for s, v in SUFFIX.items() if m[1] == s or m[1].endswith("_" + s) or m[1].endswith(s + "s")), "")
            if key or identity or not NOT_ID.search(m[1]):
                yield [schema.parts[-3], table, m[1], m[2].lower(), "yes" if identity else "", key or ("排序欄" if identity else "未分類"), STEP.get(key, "不換")]


if __name__ == "__main__":
    data = list(rows())
    with OUT.open("w", newline="") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(["module", "table", "column", "type", "identity", "refers_to", "step"])
        w.writerows(data)
    unknown = [r for r in data if r[5] == "未分類"]
    for r in unknown:
        print("沒有分類：", r, file=sys.stderr)
    print(len(data))
