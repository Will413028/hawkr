import {
	ProductStatus,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import { buildMyProductFilter } from "./productFilter";
import { productRoutes } from "./productRoutes";

describe("product list filter", () => {
	it("maps each view to the contract filter", () => {
		expect(buildMyProductFilter(undefined, "")).toEqual({
			status: ProductStatus.UNSPECIFIED,
			stockStatus: StockStatus.UNSPECIFIED,
			query: "",
		});
		expect(buildMyProductFilter("draft", "").status).toBe(ProductStatus.DRAFT);
		expect(buildMyProductFilter("active", "").status).toBe(
			ProductStatus.ACTIVE,
		);
		expect(buildMyProductFilter("archived", "").status).toBe(
			ProductStatus.ARCHIVED,
		);
		expect(buildMyProductFilter("low_stock", " tee ")).toMatchObject({
			stockStatus: StockStatus.LOW,
			query: "tee",
		});
	});

	it("links to the owner or delegated editor routes by the scope's workspace", () => {
		expect(
			productRoutes({
				workspaceBase: "/seller-center",
				hasCapability: () => true,
			}).editHref("p1"),
		).toBe("/seller-center/products/p1/edit");
		expect(
			productRoutes({
				workspaceBase: "/adm/0196a2b0-0000-7000-8000-000000000001",
				hasCapability: () => true,
			}).newHref,
		).toBe("/adm/0196a2b0-0000-7000-8000-000000000001/products/new");
		expect(
			productRoutes({
				workspaceBase: "/adm/0196a2b0-0000-7000-8000-000000000001",
				hasCapability: () => true,
			}).editHref("p1"),
		).toBe("/adm/0196a2b0-0000-7000-8000-000000000001/products/p1/edit");
	});
});
