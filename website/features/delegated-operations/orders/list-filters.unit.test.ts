import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { OrderStatus } from "@/lib/codemeta/enums";
import type { DelegatedOrderSearchFilters } from "./filters";
import {
	createDelegatedOrderRepo,
	fetchDelegatedOrderStatusTotals,
} from "./repo";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));

interface Call {
	path: string;
	query: Record<string, string>;
}

function recordingFetcher(calls: Call[], total = "7") {
	return async (path: string, opts?: { query?: Record<string, string> }) => {
		calls.push({ path, query: { ...(opts?.query ?? {}) } });
		return { data: { records: [], total, page: "1", pageSize: "1" } };
	};
}

function queryOf(call: Call): URLSearchParams {
	return new URLSearchParams(call.query);
}

const FILTERS: DelegatedOrderSearchFilters = {
	keyword: "番茄",
	dateFrom: "2026-08-18",
	dateTo: "2026-08-19",
};

describe("列表：篩選條件送到伺服器", () => {
	it("keyword 與日期範圍都在 query 上", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await repo.list({ page: 1, pageSize: 10, status: "20", ...FILTERS });

		expect(calls).toHaveLength(1);
		const qs = queryOf(calls[0]);
		expect(qs.get("keyword")).toBe("番茄");
		expect(qs.get("status")).toBe("20");
		expect(qs.get("date_from")).toBe("2026-08-17T16:00:00Z");
		expect(qs.get("date_to")).toBe("2026-08-19T15:59:59Z");
	});

	it("日期以台北曆日進、UTC instant 出（差的正是 8 小時）", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await repo.list({ dateFrom: "2026-08-19", dateTo: "2026-08-19" });

		const qs = queryOf(calls[0]);
		expect(qs.get("date_from")).toBe("2026-08-18T16:00:00Z");
		expect(qs.get("date_to")).toBe("2026-08-19T15:59:59Z");
	});

	it("空條件不上 query（送空字串等於篩選了一個空值）", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await repo.list({ keyword: "", dateFrom: "", dateTo: "", status: "" });

		const qs = queryOf(calls[0]);
		expect([...qs.keys()].sort()).toEqual(["page", "page_size"]);
	});

	it("只有空白的關鍵字不送", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await repo.list({ keyword: "   " });

		expect(queryOf(calls[0]).has("keyword")).toBe(false);
	});

	it("keyword 前後的空白在送出前被剪掉", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await repo.list({ keyword: "  O005001417  " });

		expect(queryOf(calls[0]).get("keyword")).toBe("O005001417");
	});
});

describe("KPI 卡與清單吃同一組條件", () => {
	const STATUSES = [
		"",
		OrderStatus.PENDING_SHIPMENT,
		OrderStatus.IN_TRANSIT,
		OrderStatus.COMPLETED,
		OrderStatus.SHIPPING_ABNORMAL,
	];

	it("五支查詢每一支都帶著清單當下的 keyword 與日期範圍", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		await fetchDelegatedOrderStatusTotals(repo, STATUSES, FILTERS);

		expect(calls).toHaveLength(STATUSES.length);
		for (const call of calls) {
			const qs = queryOf(call);
			expect(qs.get("keyword")).toBe("番茄");
			expect(qs.get("date_from")).toBe("2026-08-17T16:00:00Z");
			expect(qs.get("date_to")).toBe("2026-08-19T15:59:59Z");
			expect(qs.get("page_size")).toBe("1");
		}
	});

	it("每張卡各自帶自己的 status（「全部」那張不帶）", async () => {
		const calls: Call[] = [];
		const repo = createDelegatedOrderRepo(
			"2685914682",
			recordingFetcher(calls) as never,
		);
		const totals = await fetchDelegatedOrderStatusTotals(
			repo,
			STATUSES,
			FILTERS,
		);

		expect(calls.map((c) => queryOf(c).get("status"))).toEqual([
			null,
			OrderStatus.PENDING_SHIPMENT,
			OrderStatus.IN_TRANSIT,
			OrderStatus.COMPLETED,
			OrderStatus.SHIPPING_ABNORMAL,
		]);
		expect(totals[OrderStatus.COMPLETED]).toBe(7);
	});
});

describe("頁面只組一份條件，兩支查詢共用", () => {
	const source = readFileSync(
		join(ROOT, "features/delegated-operations/orders/DelegatedOrdersPage.tsx"),
		"utf8",
	);

	it("清單與 KPI 都吃 filters", () => {
		expect(source).toContain("...filters,");
		expect(source).toContain(
			"useDelegatedOrderStatusTotals(STAT_STATUSES, filters)",
		);
	});

	it("搜尋走伺服端，頁面上沒有對 records 的前端過濾", () => {
		expect(source).not.toMatch(/records\s*\.\s*filter\(/);
	});
});
