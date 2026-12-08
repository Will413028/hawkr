import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasMoreThanOneItem } from "./display";
import { createDelegatedOrderRepo } from "./repo";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const PAGE = "features/delegated-operations/orders/DelegatedOrdersPage.tsx";

const source = readFileSync(join(ROOT, PAGE), "utf8");

function productCell(): string {
	const start = source.indexOf('<td className="seller-table__product">');
	if (start < 0) return "";
	const end = source.indexOf("</td>", start);
	return end < 0 ? "" : source.slice(start, end);
}

function primaryLine(): string {
	const m = productCell().match(/<strong>([\s\S]*?)<\/strong>/);
	return m ? m[1].trim() : "";
}

function extraCountLine(): string {
	const m = productCell().match(/<small>([\s\S]*?)<\/small>/);
	return m ? m[1].trim() : "";
}

describe("hasMoreThanOneItem：第二行該不該出現", () => {
	it("單一品項不顯示——「等 1 件」對畫面沒有新增資訊，只會淹掉真正多品項的那幾列", () => {
		expect(hasMoreThanOneItem("1")).toBe(false);
	});

	it("多品項才顯示", () => {
		expect(hasMoreThanOneItem("2")).toBe(true);
		expect(hasMoreThanOneItem("12")).toBe(true);
	});

	it("空值／零／非數字一律不顯示", () => {
		expect(hasMoreThanOneItem("")).toBe(false);
		expect(hasMoreThanOneItem("0")).toBe(false);
		expect(hasMoreThanOneItem("這不是數字")).toBe(false);
	});
});

describe("列表資料層：firstProductName", () => {
	function fetcherReturning(records: unknown[]) {
		return async () => ({
			data: {
				records,
				total: String(records.length),
				page: "1",
				pageSize: "10",
			},
		});
	}

	async function listWith(records: unknown[]) {
		const repo = createDelegatedOrderRepo(
			"2685914682",
			fetcherReturning(records) as never,
		);
		return (await repo.list()).records;
	}

	it("讀得到後端下發的第一件品項名", async () => {
		const [row] = await listWith([
			{ orderNo: "O001", firstProductName: "有機小松菜", itemCount: "3" },
		]);
		expect(row.firstProductName).toBe("有機小松菜");
	});

	it("後端沒帶這個鍵時回空字串，不是 undefined", async () => {
		const [row] = await listWith([{ orderNo: "O002", itemCount: "1" }]);
		expect(row.firstProductName).toBe("");
	});

	it("長品名原樣保留，不在資料層截斷", async () => {
		const long = `${"日光溫室小番茄禮盒".repeat(6)}特選 2 公斤裝`;
		const [row] = await listWith([
			{ orderNo: "O003", firstProductName: long, itemCount: "2" },
		]);
		expect(row.firstProductName).toBe(long);
		expect(row.firstProductName.length).toBeGreaterThan(50);
	});
});

describe("代行訂單列表：商品欄", () => {
	it("鑑別力：真的切得到那一格（切不到的話底下每一條都會空過）", () => {
		const cell = productCell();
		expect(cell).not.toBe("");
		expect(cell).toContain("order.firstProductName");
		expect(cell.length).toBeGreaterThan(80);
	});

	it("鑑別力：切得到主行與副行本身", () => {
		expect(primaryLine()).not.toBe("");
		expect(extraCountLine()).not.toBe("");
	});

	it("品名顯示在商品欄之內，而不是別的地方", () => {
		expect(primaryLine()).toContain("order.firstProductName");
	});

	it("品名為空走破折號，與同表其他欄位同一個 fallback", () => {
		expect(primaryLine()).toMatch(/order\.firstProductName \|\| "—"/);
	});

	it("第二行是「等 N 件」，且只在多品項時出現", () => {
		expect(extraCountLine()).toContain("order.itemCount");
		expect(extraCountLine()).toContain("等");
		expect(extraCountLine()).toContain("件");
		expect(productCell()).toContain("hasMoreThanOneItem(order.itemCount)");
	});

	it("用既有 strong／small 元素承載兩行，不自帶行內樣式", () => {
		const cell = productCell();
		expect(cell).toContain("<strong>");
		expect(cell).toContain("<small>");
		expect(cell).not.toContain("style={{");
	});

	it("兩行式樣式與買家欄共用同一條 CSS 規則", () => {
		const css = readFileSync(
			join(ROOT, "styles/features/seller-center.css"),
			"utf8",
		);
		expect(css).toContain(
			".seller-table__buyer strong,\n.seller-table__product strong {",
		);
		expect(css).toContain(
			".seller-table__buyer small,\n.seller-table__product small {",
		);
	});
});
