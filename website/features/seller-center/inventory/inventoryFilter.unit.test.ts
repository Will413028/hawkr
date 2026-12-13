import {
	ProductStatus,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import {
	buildInventoryFilter,
	skuStockLevel,
	stockStatusOf,
} from "./inventoryFilter";
import { normalizeInventoryFilter } from "./inventoryUiStore";

describe("inventory filter", () => {
	it("maps the view to the server stock status", () => {
		expect(stockStatusOf("all")).toBe(StockStatus.UNSPECIFIED);
		expect(stockStatusOf("low")).toBe(StockStatus.LOW);
		expect(stockStatusOf("out")).toBe(StockStatus.OUT_OF_STOCK);
	});

	it("sends the trimmed query and no status restriction", () => {
		expect(buildInventoryFilter("low", "  tea ")).toEqual({
			status: ProductStatus.UNSPECIFIED,
			stockStatus: StockStatus.LOW,
			query: "tea",
		});
	});

	it("drops persisted views the page no longer has", () => {
		expect(normalizeInventoryFilter("ok")).toBe("all");
		expect(normalizeInventoryFilter("out")).toBe("out");
	});

	it("grades a sku against the server threshold", () => {
		expect(skuStockLevel(0, 10)).toBe("out");
		expect(skuStockLevel(10, 10)).toBe("low");
		expect(skuStockLevel(11, 10)).toBe("ok");
		expect(skuStockLevel(3, undefined)).toBe("ok");
	});
});
