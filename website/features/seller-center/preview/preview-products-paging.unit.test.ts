import { createRouterTransport } from "@connectrpc/connect";
import {
	type ListMyProductsRequest,
	ProductStatus,
	SellerCatalogAppService,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { myProductsInfiniteOptions } from "@/lib/hooks/useSellerProducts";
import { createProductRepo } from "@/lib/products/repo";
import { PREVIEW_PRODUCT_FILTER } from "@/lib/seller/storefront-preview";
import { PREVIEW_PRODUCTS_PAGE_SIZE } from "./PreviewProductsTab";

describe("preview products paging", () => {
	it("filters ACTIVE on every page and sends the previous page's token for load more", async () => {
		const seen: ListMyProductsRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					listMyProducts(req) {
						seen.push(req);
						const page = seen.length;
						return {
							products: [{ id: `p${page}` }],
							nextPageToken: page < 2 ? `tok-${page}` : "",
						};
					},
				});
			}),
		);
		const options = myProductsInfiniteOptions(
			repo,
			PREVIEW_PRODUCT_FILTER,
			PREVIEW_PRODUCTS_PAGE_SIZE,
		);
		const result = await new QueryClient().fetchInfiniteQuery({
			queryKey: ["preview-products"],
			...options,
			pages: 2,
		});
		expect(seen.map((r) => r.pageToken)).toEqual(["", "tok-1"]);
		expect(seen.every((r) => r.pageSize === PREVIEW_PRODUCTS_PAGE_SIZE)).toBe(
			true,
		);
		expect(seen.every((r) => r.filter?.status === ProductStatus.ACTIVE)).toBe(
			true,
		);
		expect(result.pages.flatMap((p) => p.products.map((x) => x.id))).toEqual([
			"p1",
			"p2",
		]);
	});
});
