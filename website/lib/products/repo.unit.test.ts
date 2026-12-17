import {
	Code,
	ConnectError,
	createRouterTransport,
	type ServiceImpl,
} from "@connectrpc/connect";
import {
	type BatchArchiveProductsRequest,
	type CreateProductRequest,
	type ListMyProductsRequest,
	ProductStatus,
	SellerCatalogAppService,
	type SetProductStatusRequest,
	type UpdateProductRequest,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it } from "vitest";
import { twd } from "@/tests/helpers/money";
import { BATCH_ARCHIVE_MAX, createProductRepo } from "./repo";

const UUID4 =
	/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function harness(
	handlers: Partial<ServiceImpl<typeof SellerCatalogAppService>>,
) {
	const transport = createRouterTransport(({ service }) => {
		service(SellerCatalogAppService, handlers);
	});
	return createProductRepo(transport);
}

describe("product repo", () => {
	it("pages with the server token and sends the previous page's token only for the next page", async () => {
		const seen: ListMyProductsRequest[] = [];
		const repo = harness({
			listMyProducts(req) {
				seen.push(req);
				return {
					products: [{ id: `p${seen.length}` }],
					nextPageToken: seen.length === 1 ? "tok-1" : "",
				};
			},
		});
		const first = await repo.list({ pageSize: 20 });
		const second = await repo.list({
			pageSize: 20,
			pageToken: first.nextPageToken,
		});
		expect(seen[0]?.pageToken).toBe("");
		expect(seen[1]?.pageToken).toBe("tok-1");
		expect(second.nextPageToken).toBe("");
		expect(second.products[0]?.id).toBe("p2");
	});

	it("passes the status filter through to ListMyProducts", async () => {
		const seen: ListMyProductsRequest[] = [];
		const repo = harness({
			listMyProducts(req) {
				seen.push(req);
				return {};
			},
		});
		await repo.list({ filter: { status: ProductStatus.DRAFT } });
		expect(seen[0]?.filter?.status).toBe(ProductStatus.DRAFT);
	});

	it("reads the count and the platform low-stock default", async () => {
		const repo = harness({
			countMyProducts: () => ({ count: 7, defaultLowStockThreshold: 5 }),
		});
		expect(await repo.count({ status: ProductStatus.ACTIVE })).toEqual({
			count: 7,
			defaultLowStockThreshold: 5,
		});
	});

	it("rejects a get response without a product", async () => {
		const repo = harness({ getMyProduct: () => ({}) });
		await expect(repo.get("p1")).rejects.toThrow("no product");
	});

	it("creates with a fresh UUIDv4 request id and honours a caller-supplied one", async () => {
		const seen: CreateProductRequest[] = [];
		const repo = harness({
			createProduct(req) {
				seen.push(req);
				return { product: { id: "p1", etag: "e1" } };
			},
		});
		await repo.create({ title: "A", skus: [{ price: twd(10) }] });
		await repo.create({ title: "A", skus: [{ price: twd(10) }] }, "fixed-id");
		expect(seen[0]?.requestId).toMatch(UUID4);
		expect(seen[1]?.requestId).toBe("fixed-id");
		expect(seen[0]?.product?.title).toBe("A");
	});

	it("updates with the etag the caller read", async () => {
		const seen: UpdateProductRequest[] = [];
		const repo = harness({
			updateProduct(req) {
				seen.push(req);
				return { product: { id: req.productId, etag: "e2" } };
			},
		});
		const out = await repo.update("p1", "e1", { title: "B" });
		expect(seen[0]).toMatchObject({ productId: "p1", etag: "e1" });
		expect(seen[0]?.requestId).toMatch(UUID4);
		expect(out.etag).toBe("e2");
	});

	it("sets status with etag and refuses UNSPECIFIED", async () => {
		const seen: SetProductStatusRequest[] = [];
		const repo = harness({
			setProductStatus(req) {
				seen.push(req);
				return { product: { id: req.productId, status: req.status } };
			},
		});
		await repo.setStatus("p1", ProductStatus.ARCHIVED, "e1");
		expect(seen[0]).toMatchObject({
			productId: "p1",
			etag: "e1",
			status: ProductStatus.ARCHIVED,
		});
		await expect(
			repo.setStatus("p1", ProductStatus.UNSPECIFIED, "e1"),
		).rejects.toThrow("specified");
		expect(seen).toHaveLength(1);
	});

	it("deletes with etag", async () => {
		const seen: { productId: string; etag: string }[] = [];
		const repo = harness({
			deleteProduct(req) {
				seen.push({ productId: req.productId, etag: req.etag });
				return {};
			},
		});
		await repo.remove("p1", "e1");
		expect(seen).toEqual([{ productId: "p1", etag: "e1" }]);
	});

	it("batch archives with one etag per item and bounds the batch size", async () => {
		const seen: BatchArchiveProductsRequest[] = [];
		const repo = harness({
			batchArchiveProducts(req) {
				seen.push(req);
				return {
					products: req.items.map((i) => ({
						productId: i.productId,
						etag: "n",
						status: ProductStatus.ARCHIVED,
					})),
				};
			},
		});
		const out = await repo.batchArchive([
			{ productId: "a", etag: "ea" },
			{ productId: "b", etag: "eb" },
		]);
		expect(seen[0]?.items.map((i) => [i.productId, i.etag])).toEqual([
			["a", "ea"],
			["b", "eb"],
		]);
		expect(out.map((p) => p.productId)).toEqual(["a", "b"]);
		await expect(repo.batchArchive([])).rejects.toThrow("1 to");
		const tooMany = Array.from({ length: BATCH_ARCHIVE_MAX + 1 }, (_, i) => ({
			productId: `p${i}`,
			etag: "e",
		}));
		await expect(repo.batchArchive(tooMany)).rejects.toThrow("1 to");
		expect(seen).toHaveLength(1);
	});

	it("surfaces a version conflict as the server's Connect error", async () => {
		const repo = harness({
			updateProduct() {
				throw new ConnectError("stale", Code.FailedPrecondition);
			},
		});
		await expect(
			repo.update("p1", "old", { title: "x" }),
		).rejects.toMatchObject({ code: Code.FailedPrecondition });
	});
});
