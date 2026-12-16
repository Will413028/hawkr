import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { formatOrderDateTime } from "./display";
import { createDelegatedOrderRepo } from "./repo";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const PANEL =
	"features/delegated-operations/orders/DelegatedOrderDetailPanel.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

function stubDetail(timeline: unknown) {
	return async () => ({ data: { orderNo: "O005001417", timeline } });
}

describe("代行訂單時間軸：結案節點的時間戳", () => {
	it("後端送的 occurredAt 原樣走到 DTO，不被解析吃掉", async () => {
		const repo = createDelegatedOrderRepo(
			"2685914682",
			stubDetail([
				{
					status: "0",
					statusLabel: "待付款",
					occurredAt: "2026-08-05T07:59:56Z",
				},
				{
					status: "80",
					statusLabel: "已取消（終態）",
					occurredAt: "2026-08-05T09:30:00Z",
				},
			]) as never,
		);
		const detail = await repo.detail("O005001417");
		expect(detail.timeline.map((e) => e.occurredAt)).toEqual([
			"2026-08-05T07:59:56Z",
			"2026-08-05T09:30:00Z",
		]);
	});

	it("有時間戳 → 判準為真 → 那一行畫得出來", () => {
		expect(formatOrderDateTime("2026-08-05T09:30:00Z")).not.toBe("");
	});

	it("無時間戳 → 判準為假 → 那一行不畫（不是空白也不是 Invalid Date）", async () => {
		const repo = createDelegatedOrderRepo(
			"2685914682",
			stubDetail([
				{
					status: "0",
					statusLabel: "待付款",
					occurredAt: "2026-08-05T07:59:56Z",
				},
				{ status: "20", statusLabel: "待出貨", occurredAt: "" },
			]) as never,
		);
		const detail = await repo.detail("O005001417");
		const last = detail.timeline[detail.timeline.length - 1];
		expect(last.occurredAt).toBe("");
		expect(formatOrderDateTime(last.occurredAt)).toBe("");
	});

	it("那個判準確實還接在渲染上", () => {
		const src = read(PANEL);
		expect(src).toMatch(
			/const time = formatOrderDateTime\(entry\.occurredAt\);/,
		);
		expect(src).toMatch(
			/time \? \(\s*<span className="adm-order-timeline__time">\{time\}<\/span>\s*\) : null/,
		);
	});

	it("載入中整個面板被取代，時間軸不會掛載", () => {
		const src = read(PANEL);
		const loadingAt = src.indexOf(
			'if (loading) return <p className="seller-empty">',
		);
		expect(loadingAt).toBeGreaterThan(-1);
		expect(src.indexOf("<Timeline order={order}")).toBeGreaterThan(loadingAt);
	});
});
