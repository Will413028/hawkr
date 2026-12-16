import { describe, expect, it } from "vitest";
import { ProductSort } from "@/lib/catalog/public";
import { mapSort } from "./listFilters";

describe("mapSort", () => {
	it.each([
		["最新上架", ProductSort.LATEST],
		["銷量最高", ProductSort.SALES],
		["價格低到高", ProductSort.PRICE_ASC],
		["價格高到低", ProductSort.PRICE_DESC],
		["評分最高", ProductSort.RATING],
	])("maps the shared label %s to its product sort", (label, value) => {
		expect(mapSort(label)).toBe(value);
	});

	it("leaves recommendation to the list default", () => {
		expect(mapSort("推薦")).toBeUndefined();
	});

	it("ignores unknown labels", () => {
		expect(mapSort("未知排序")).toBeUndefined();
	});
});
