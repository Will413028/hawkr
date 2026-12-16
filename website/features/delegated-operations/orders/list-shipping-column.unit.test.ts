import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { ShippingStatus } from "@/lib/codemeta/enums";
import { shippingStatusText } from "./display";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const PAGE = "features/delegated-operations/orders/DelegatedOrdersPage.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

describe("shippingStatusText", () => {
	it("優先用後端下發的 label", () => {
		expect(
			shippingStatusText(ShippingStatus.IN_TRANSIT, "配送中（後端）"),
		).toBe("配送中（後端）");
	});

	it("後端沒送 label 時查 CodeMeta", () => {
		expect(shippingStatusText(ShippingStatus.IN_TRANSIT, "")).toBe("配送中");
		expect(shippingStatusText(ShippingStatus.ABNORMAL, "")).toBe("異常訂單");
	});

	it("未知碼原樣顯示，不編字", () => {
		expect(shippingStatusText("99999", "")).toBe("99999");
	});

	it("空碼回空字串，呼叫端據此顯示破折號", () => {
		expect(shippingStatusText("", "")).toBe("");
	});
});

describe("代行訂單列表：物流狀態欄", () => {
	const source = read(PAGE);

	it("表頭有「物流狀態」", () => {
		expect(source).toContain("<th>物流狀態</th>");
	});

	it("列內容讀的是列表 DTO 的物流欄位，不是訂單狀態", () => {
		expect(source).toContain("shippingStatusText(");
		expect(source).toContain("order.shippingStatus");
		expect(source).toContain("order.shippingStatusLabel");
	});

	it("colSpan 與表頭欄數一致", () => {
		const thead = source.match(/<thead>([\s\S]*?)<\/thead>/);
		expect(thead).not.toBeNull();
		const columns = (thead?.[1].match(/<th>/g) ?? []).length;
		expect(columns).toBe(7);
		const spans = [...source.matchAll(/colSpan=\{(\d+)\}/g)].map((m) =>
			Number(m[1]),
		);
		expect(spans.length).toBeGreaterThanOrEqual(3);
		for (const span of spans) expect(span).toBe(columns);
	});
});
