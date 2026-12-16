import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const PAGE = "features/delegated-operations/orders/DelegatedOrdersPage.tsx";

const source = readFileSync(join(ROOT, PAGE), "utf8");

function buyerCell(): string {
	const start = source.indexOf('<td className="seller-table__buyer">');
	if (start < 0) return "";
	const end = source.indexOf("</td>", start);
	return end < 0 ? "" : source.slice(start, end);
}

function recipientLine(): string {
	const m = buyerCell().match(/<small>([\s\S]*?)<\/small>/);
	return m ? m[1].trim() : "";
}

describe("代行訂單列表：買家欄的收件人副行", () => {
	it("鑑別力：真的切得到那一格（切不到的話底下每一條都會空過）", () => {
		const cell = buyerCell();
		expect(cell).not.toBe("");
		expect(cell).toContain("order.buyer.displayName");
		expect(cell.length).toBeGreaterThan(120);
	});

	it("鑑別力：切得到副行本身（切不到的話前綴那條會空過）", () => {
		expect(recipientLine()).not.toBe("");
	});

	it("收件人顯示在買家欄之內，而不是別的地方", () => {
		expect(buyerCell()).toContain("order.recipient.name");
	});

	it("帶「收件人：」前綴——兩行都是人名，不標分不出誰是誰", () => {
		expect(recipientLine()).toContain("收件人：");
		expect(recipientLine()).toContain("order.recipient.name");
	});

	it("空值走破折號，與明細面板同一個 fallback", () => {
		expect(recipientLine()).toMatch(/order\.recipient\.name \|\| "—"/);
	});

	it("不是條件式顯示：買家欄內沒有拿收件人與買家比對的分支", () => {
		const cell = buyerCell();
		expect(cell).not.toMatch(/recipient\.name\s*!==\s*buyer/);
		expect(cell).not.toMatch(/buyer\.displayName\s*!==\s*.*recipient/);
	});

	it("用既有 small 元素承載副行，不自帶行內樣式", () => {
		const cell = buyerCell();
		expect(cell).toContain("<small>");
		expect(cell).not.toContain("style={{");
	});
});
