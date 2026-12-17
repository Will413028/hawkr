import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import {
	type BatchArchiveProductsRequest,
	type DeleteProductRequest,
	type GetMyProductRequest,
	ProductStatus,
	SellerCatalogAppService,
	type SellerProduct,
	SellerProductSchema,
	SellerProductSummarySchema,
	type SetProductStatusRequest,
	type UpdateProductRequest,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import { createProductRepo } from "@/lib/products/repo";
import { twd } from "@/tests/helpers/money";
import {
	actionFailure,
	batchFailure,
	deleteProduct,
	saveSkuPrices,
	setShelfStatus,
	unpublishProducts,
} from "./productActions";
import { initialPriceEdits, priceEditsValid } from "./skuPrice";

function fixtureProduct(etag: string): SellerProduct {
	return create(SellerProductSchema, {
		id: "p1",
		title: "Tee",
		categoryId: "cat-1",
		status: ProductStatus.ACTIVE,
		etag,
		axes: [{ name: "Size", values: ["S", "M"] }],
		skus: [
			{ id: "s-s", option1: "S", price: twd(100), stockQty: 4 },
			{
				id: "s-m",
				option1: "M",
				price: twd(120),
				compareAtPrice: twd(150),
				stockQty: 0,
			},
		],
	});
}

function summary(id: string, etag: string) {
	return create(SellerProductSummarySchema, {
		id,
		etag,
		status: ProductStatus.ACTIVE,
	});
}

const defaults = () => "default";

describe("product list actions", () => {
	it("status toggle carries the list row's etag", async () => {
		const seen: SetProductStatusRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					setProductStatus(req) {
						seen.push(req);
						return { product: { id: req.productId } };
					},
				});
			}),
		);
		await setShelfStatus(
			repo,
			summary("p1", "etag-row"),
			ProductStatus.ARCHIVED,
		);
		expect(seen[0]).toMatchObject({
			productId: "p1",
			etag: "etag-row",
			status: ProductStatus.ARCHIVED,
		});
	});

	it("batch unpublish sends every selected product with its own etag", async () => {
		const seen: BatchArchiveProductsRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					batchArchiveProducts(req) {
						seen.push(req);
						return { products: [] };
					},
				});
			}),
		);
		await unpublishProducts(repo, [summary("a", "ea"), summary("b", "eb")]);
		expect(
			seen[0]?.items.map((i) => ({ id: i.productId, etag: i.etag })),
		).toEqual([
			{ id: "a", etag: "ea" },
			{ id: "b", etag: "eb" },
		]);
	});

	it("delete carries the row's etag", async () => {
		const seen: DeleteProductRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					deleteProduct(req) {
						seen.push(req);
						return {};
					},
				});
			}),
		);
		await deleteProduct(repo, summary("p1", "etag-row"));
		expect(seen[0]).toMatchObject({ productId: "p1", etag: "etag-row" });
	});

	it("price save replaces the whole product with the fetched etag and changes only SKU prices", async () => {
		const gets: GetMyProductRequest[] = [];
		const updates: UpdateProductRequest[] = [];
		const repo = createProductRepo(
			createRouterTransport(({ service }) => {
				service(SellerCatalogAppService, {
					getMyProduct(req) {
						gets.push(req);
						return { product: fixtureProduct("etag-fetched") };
					},
					updateProduct(req) {
						updates.push(req);
						return { product: fixtureProduct("etag-new") };
					},
				});
			}),
		);
		const fetched = await repo.get("p1");
		const edits = {
			...initialPriceEdits(fetched),
			"s-s": { price: "90", compareAt: "130" },
			"s-m": { price: "120", compareAt: "" },
		};
		await saveSkuPrices(repo, fetched, edits);
		const sent = updates[0];
		expect(sent?.etag).toBe("etag-fetched");
		expect(sent?.productId).toBe("p1");
		expect(sent?.product?.title).toBe("Tee");
		expect(sent?.product?.categoryId).toBe("cat-1");
		expect(sent?.product?.axes.map((a) => [a.name, a.values])).toEqual([
			["Size", ["S", "M"]],
		]);
		expect(
			sent?.product?.skus.map((s) => [
				s.option1,
				s.price,
				s.compareAtPrice,
				s.initialStock,
			]),
		).toEqual([
			["S", twd(90), twd(130), 4],
			["M", twd(120), undefined, 0],
		]);
	});

	it("validates price edits as whole numbers with an optional compare-at", () => {
		const fetched = fixtureProduct("e");
		expect(priceEditsValid(initialPriceEdits(fetched))).toBe(true);
		expect(priceEditsValid({ "s-s": { price: "9.5", compareAt: "" } })).toBe(
			false,
		);
		expect(priceEditsValid({ "s-s": { price: "", compareAt: "" } })).toBe(
			false,
		);
		expect(priceEditsValid({ "s-s": { price: "5", compareAt: "x" } })).toBe(
			false,
		);
	});

	it("classifies ABORTED and FAILED_PRECONDITION on a batch as a conflict, other errors as a message", () => {
		expect(batchFailure(new ConnectError("x", Code.Aborted), defaults)).toEqual(
			{ kind: "conflict" },
		);
		expect(
			batchFailure(new ConnectError("x", Code.FailedPrecondition), defaults),
		).toEqual({ kind: "conflict" });
		expect(
			batchFailure(new ConnectError("x", Code.Unavailable), defaults).kind,
		).toBe("message");
		expect(
			actionFailure(new ConnectError("x", Code.Unavailable), defaults).kind,
		).toBe("message");
	});
});
