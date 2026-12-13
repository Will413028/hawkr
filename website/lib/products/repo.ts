import type { MessageInitShape } from "@bufbuild/protobuf";
import { createClient, type Transport } from "@connectrpc/connect";
import {
	type ArchivedProduct,
	type MyProductFilterSchema,
	type ProductInputSchema,
	ProductStatus,
	SellerCatalogAppService,
	type SellerProduct,
	type SellerProductSummary,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";

export type ProductFilter = MessageInitShape<typeof MyProductFilterSchema>;
export type ProductInput = MessageInitShape<typeof ProductInputSchema>;

export const BATCH_ARCHIVE_MAX = 50;

export interface ProductListPage {
	products: SellerProductSummary[];
	nextPageToken: string;
}

export interface ProductCount {
	count: number;
	defaultLowStockThreshold: number;
}

export interface ProductRepo {
	list(params?: {
		filter?: ProductFilter;
		pageSize?: number;
		pageToken?: string;
		signal?: AbortSignal;
	}): Promise<ProductListPage>;
	get(
		productId: string,
		opts?: { signal?: AbortSignal },
	): Promise<SellerProduct>;
	count(
		filter?: ProductFilter,
		opts?: { signal?: AbortSignal },
	): Promise<ProductCount>;
	create(product: ProductInput, requestId?: string): Promise<SellerProduct>;
	update(
		productId: string,
		etag: string,
		product: ProductInput,
		requestId?: string,
	): Promise<SellerProduct>;
	setStatus(
		productId: string,
		status: ProductStatus,
		etag: string,
		requestId?: string,
	): Promise<SellerProduct>;
	remove(productId: string, etag: string, requestId?: string): Promise<void>;
	batchArchive(
		items: readonly { productId: string; etag: string }[],
		requestId?: string,
	): Promise<ArchivedProduct[]>;
}

function newRequestId(): string {
	return crypto.randomUUID();
}

function requireProduct(product: SellerProduct | undefined): SellerProduct {
	if (!product) throw new Error("catalog response carried no product");
	return product;
}

export function createProductRepo(transport: Transport): ProductRepo {
	const client = createClient(SellerCatalogAppService, transport);
	return {
		async list({ filter, pageSize, pageToken, signal } = {}) {
			const res = await client.listMyProducts(
				{ filter, pageSize: pageSize ?? 0, pageToken: pageToken ?? "" },
				{ signal },
			);
			return { products: res.products, nextPageToken: res.nextPageToken };
		},

		async get(productId, opts = {}) {
			const res = await client.getMyProduct(
				{ productId },
				{ signal: opts.signal },
			);
			return requireProduct(res.product);
		},

		async count(filter, opts = {}) {
			const res = await client.countMyProducts(
				{ filter },
				{ signal: opts.signal },
			);
			return {
				count: res.count,
				defaultLowStockThreshold: res.defaultLowStockThreshold,
			};
		},

		async create(product, requestId = newRequestId()) {
			const res = await client.createProduct({ product, requestId });
			return requireProduct(res.product);
		},

		async update(productId, etag, product, requestId = newRequestId()) {
			const res = await client.updateProduct({
				productId,
				etag,
				product,
				requestId,
			});
			return requireProduct(res.product);
		},

		async setStatus(productId, status, etag, requestId = newRequestId()) {
			if (status === ProductStatus.UNSPECIFIED) {
				throw new Error("product status must be specified");
			}
			const res = await client.setProductStatus({
				productId,
				status,
				etag,
				requestId,
			});
			return requireProduct(res.product);
		},

		async remove(productId, etag, requestId = newRequestId()) {
			await client.deleteProduct({ productId, etag, requestId });
		},

		async batchArchive(items, requestId = newRequestId()) {
			if (items.length === 0 || items.length > BATCH_ARCHIVE_MAX) {
				throw new Error(
					`batch archive takes 1 to ${BATCH_ARCHIVE_MAX} products`,
				);
			}
			const res = await client.batchArchiveProducts({
				requestId,
				items: items.map((i) => ({ productId: i.productId, etag: i.etag })),
			});
			return res.products;
		},
	};
}
