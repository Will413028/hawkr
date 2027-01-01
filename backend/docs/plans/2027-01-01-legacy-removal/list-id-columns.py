#!/usr/bin/env python3
import csv
import pathlib
import re
import sys

BACKEND = pathlib.Path(__file__).resolve().parents[3]
OUT = pathlib.Path(__file__).with_name("id-columns.csv")
NOT_ID = {
    "accepted_deal_price", "additional_item_amount", "amount", "budget_per_unit", "buyer_last_read_seq",
    "comment_count", "compare_at_price", "content_version", "declared_size", "discount_amount",
    "distinct_buyers", "expected", "fee", "free_shipping_threshold", "goods_amount", "gross",
    "items_subtotal", "last_event_seq", "last_seq", "like_count", "line_total", "max_discount_amount",
    "max_price", "min_available_seq", "min_price", "net", "payable_amount", "price", "price_max", "price_min",
    "profile_version", "qualifying_orders", "range_lower_amount", "range_upper_amount", "rating_count",
    "recorded", "refund_amount", "reply_count", "resource_version_after", "resource_version_before",
    "seller_cancelled_orders", "seq", "settlement_amount", "settlement_debited", "settlement_fee",
    "settlement_net", "share_count", "shipping_amount", "shipping_fee", "size_bytes", "store_code",
    "store_last_read_seq", "submission_seq", "threshold_amount", "total_amount", "unit_price", "version",
    "view_count", "weight",
}
OWN = {
    "prospect.prospects.merged_into": "prospect",
    "identity.accounts.id": "account", "identity.admins.id": "admin",
    "adminaudit.records.id": "record", "payment.dispute_orders.assigned_by": "admin",
    "seller.evidence_snapshots.content_id": "store", "buyer.evidence_snapshots.content_id": "buyer",
    "assistant.events.seq": "order", "procurement.agent_runs.job_id": "river", "media.staged_uploads.uploader_id": "account",
}
SUFFIX = {
    "account_id": "account", "admin_id": "admin", "store_id": "store", "buyer_id": "buyer",
    "address_id": "address", "prospect_id": "prospect", "acceptance_id": "acceptance",
    "profile_id": "shipping", "zone_id": "shipping", "option_id": "shipping",
    "actor_id": "store|buyer", "party_id": "store|buyer", "author_id": "store|buyer",
}
STEP = {"address": "6", "prospect": "6", "acceptance": "6", "record": "6", "shipping": "7",
        "account": "9", "admin": "9", "store": "10", "buyer": "10", "store|buyer": "10", "river": "不換", "order": "不換"}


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
            if key or identity or m[2].endswith("]") or m[1] not in NOT_ID:
                yield [schema.parts[-3], table, m[1], m[2].lower(), "yes" if identity else "", key or "未分類", STEP.get(key, "不換")]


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
