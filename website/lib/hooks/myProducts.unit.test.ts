import { createRouterTransport } from "@connectrpc/connect";
import {
	type ListMyProductsRequest,
	ProductStatus,
	SellerCatalogAppService,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { createProductRepo } from "@/lib/products/repo";
import { myProductsInfiniteOptions } from "./useSellerProducts";

describe("my products infinite list", () => {
	it("sends the previous page's token for the next page and stops when the token is empty", async () => {
		const seen: ListMyProductsRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					listMyProducts(req) {
						seen.push(req);
						const page = seen.length;
						return {
							products: [{ id: `p${page}` }],
							nextPageToken: page < 3 ? `tok-${page}` : "",
						};
					},
				});
			}),
		);
		const client = new QueryClient();
		const filter = { status: ProductStatus.ACTIVE };
		const options = myProductsInfiniteOptions(repo, filter, 20);
		const result = await client.fetchInfiniteQuery({
			queryKey: ["products"],
			...options,
			pages: 3,
		});
		expect(seen.map((r) => r.pageToken)).toEqual(["", "tok-1", "tok-2"]);
		expect(seen.every((r) => r.pageSize === 20)).toBe(true);
		expect(seen.every((r) => r.filter?.status === ProductStatus.ACTIVE)).toBe(
			true,
		);
		expect(result.pages.flatMap((p) => p.products.map((x) => x.id))).toEqual([
			"p1",
			"p2",
			"p3",
		]);
		expect(options.getNextPageParam(result.pages[2])).toBeUndefined();
	});
});
