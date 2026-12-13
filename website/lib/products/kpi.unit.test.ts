import { createRouterTransport } from "@connectrpc/connect";
import {
	type CountMyProductsRequest,
	ProductStatus,
	SellerCatalogAppService,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import { fetchProductKpi } from "./kpi";
import { createProductRepo } from "./repo";

describe("product KPI", () => {
	it("counts total, DRAFT, ACTIVE, ARCHIVED and low stock with one CountMyProducts each", async () => {
		const seen: CountMyProductsRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					countMyProducts(req) {
						seen.push(req);
						const status = req.filter?.status ?? ProductStatus.UNSPECIFIED;
						if (req.filter?.stockStatus === StockStatus.LOW) {
							return { count: 2 };
						}
						const byStatus: Record<number, number> = {
							[ProductStatus.UNSPECIFIED]: 20,
							[ProductStatus.DRAFT]: 3,
							[ProductStatus.ACTIVE]: 12,
							[ProductStatus.ARCHIVED]: 5,
						};
						return { count: byStatus[status] };
					},
				});
			}),
		);
		expect(await fetchProductKpi(repo)).toEqual({
			total: 20,
			draft: 3,
			active: 12,
			archived: 5,
			lowStock: 2,
		});
		expect(seen).toHaveLength(5);
	});
});
