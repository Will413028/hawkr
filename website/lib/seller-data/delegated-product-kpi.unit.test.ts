import { describe, expect, it } from "vitest";
import { formatNullableCount } from "@/lib/seller/order-dashboard-counts";
import { delegatedProductKpi } from "./delegated-product-kpi";

describe("delegatedProductKpi", () => {
	it("四支探詢都成功 → 逐格回真值", () => {
		expect(
			delegatedProductKpi({ all: 15, active: 1, off: 10, draft: 4 }),
		).toEqual({ total: 15, active: 1, off: 10, lowStock: null, draft: 4 });
	});

	it("真正的 0 仍然是 0（不得被當成未知）", () => {
		const kpi = delegatedProductKpi({ all: 0, active: 0, off: 0, draft: 0 });
		expect(kpi).toEqual({
			total: 0,
			active: 0,
			off: 0,
			lowStock: null,
			draft: 0,
		});
		expect(formatNullableCount(kpi.active)).toBe("0");
		expect(formatNullableCount(kpi.total)).toBe("0");
	});

	it("未知（載入中／探詢失敗）→ 四格全 null，而且不借用清單的 total", () => {
		expect(delegatedProductKpi(null)).toEqual({
			total: null,
			active: null,
			off: null,
			lowStock: null,
			draft: null,
		});
	});

	it("未知渲染成破折號，不是 0", () => {
		const kpi = delegatedProductKpi(null);
		expect(formatNullableCount(kpi.active)).toBe("—");
		expect(formatNullableCount(kpi.off)).toBe("—");
		expect(formatNullableCount(kpi.draft)).toBe("—");
		expect(formatNullableCount(kpi.total)).toBe("—");
	});

	it("代行不渲染庫存預警，該格恆為未知", () => {
		expect(
			delegatedProductKpi({ all: 15, active: 1, off: 10, draft: 4 }).lowStock,
		).toBeNull();
	});
});
