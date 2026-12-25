import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
	EMPTY_ANOMALY_HANDOFF,
	parseAnomalyHandoff,
} from "../src/features/delegated-operations/anomaly-handoff";

const PAGE = "src/app/admin/anomalies/page.tsx";

function source(path: string): string {
	return readFileSync(new URL(`../${path}`, import.meta.url), "utf8");
}

function q(search: string): URLSearchParams {
	return new URLSearchParams(search);
}

test("三個鍵逐字讀進來", () => {
	assert.deepEqual(
		parseAnomalyHandoff(
			q("tab=refunds&store_id=2685914682&order_no=HK260728001"),
		),
		{
			tab: "refunds",
			storeId: "2685914682",
			orderNo: "HK260728001",
			disputeId: null,
		},
	);
});

test("沒有參數就是一張乾淨的異常監控頁", () => {
	assert.deepEqual(parseAnomalyHandoff(q("")), EMPTY_ANOMALY_HANDOFF);
	assert.deepEqual(parseAnomalyHandoff(null), EMPTY_ANOMALY_HANDOFF);
	assert.deepEqual(parseAnomalyHandoff(undefined), EMPTY_ANOMALY_HANDOFF);
});

test("tab 只收合法值，其餘退回 null 讓頁面用自己的預設", () => {
	for (const key of ["payments", "refunds", "grants", "disputes"]) {
		assert.equal(parseAnomalyHandoff(q(`tab=${key}`)).tab, key);
	}
	for (const bad of ["shipping", "orders", "PAYMENTS", "", "../"]) {
		assert.equal(
			parseAnomalyHandoff(q(`tab=${encodeURIComponent(bad)}`)).tab,
			null,
		);
	}
});

test("爭議編號的鍵讀成清單的篩選條件", () => {
	assert.equal(parseAnomalyHandoff(q("dispute_id=d-1")).disputeId, "d-1");
	assert.match(source(PAGE), /disputeId=\{handoff\.disputeId \?\? ""\}/u);
});

test("空白字串與純空白一律當成沒帶", () => {
	const parsed = parseAnomalyHandoff(q("store_id=%20&order_no="));
	assert.equal(parsed.storeId, null);
	assert.equal(parsed.orderNo, null);
});

test("異常監控頁把交接參數接進 tab、查詢與畫面", () => {
	const text = source(PAGE);
	assert.match(
		text,
		/parseAnomalyHandoff\(searchParams\)/u,
		"頁面沒有解析交接參數 ⇒ 連結帶什麼過來都一樣",
	);
	assert.match(
		text,
		/useState<TabKey>\(handoff\.tab \?\? "payments"\)/u,
		"tab 沒有被套用 ⇒ 帶 tab 的連結會落在預設 tab",
	);
});

test("交接橫幅只在真的帶了訂單時出現", () => {
	assert.match(
		source(PAGE),
		/\{handoff\.orderNo \? \(/u,
		"沒帶訂單時也掛一條「已帶入訂單」＝對著空氣宣告一個沒發生的事",
	);
});

test("帶入的訂單號直接成為清單的查詢條件", () => {
	const text = source(PAGE);
	assert.match(text, /<RefundAnomaliesTab orderNo=\{orderNo\} \/>/u);
	assert.match(text, /\.\.\.DEFAULT_REFUND_FILTERS,\s+orderNo,/u);
});
