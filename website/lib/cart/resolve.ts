import { apiClient } from "@/lib/api/client";
import type { CartInput, ResolvedCartInput } from "@/lib/cart";

type ProductSkuRecord = {
	id?: string | number;
	skuName?: string;
	name?: string;
	price?: string | number;
	salePrice?: string | number;
	sale_price?: string | number;
	listPrice?: string | number;
	list_price?: string | number;
	originalPrice?: string | number;
	original_price?: string | number;
	stockQty?: string | number;
};

type ProductDetailRecord = {
	id?: string | number;
	name?: string;

	imageKey?: string;
	imageKeys?: string[];
	status?: string;
	sellerName?: string;
	seller?: {
		name?: string;
		logoUrl?: string;
		storeId?: string | number;
	};
	storeId?: string | number;
	skus?: ProductSkuRecord[];
};

function toPositiveNumber(value: unknown): number {
	if (value == null || value === "") return 0;
	const n = typeof value === "number" ? value : Number(value);
	return Number.isFinite(n) && n > 0 ? n : 0;
}

function effectiveSkuPrice(sku: ProductSkuRecord): number {
	const regular = toPositiveNumber(sku.price);
	const sale = toPositiveNumber(sku.salePrice ?? sku.sale_price);
	return sale > 0 && sale < regular ? sale : regular;
}

async function fetchProductDetailForCart(
	productId: string | number,
): Promise<ProductDetailRecord | null> {
	const { data } = await apiClient.public.get<ProductDetailRecord>(
		`/products/${encodeURIComponent(String(productId))}`,
		{
			credentials: "omit",
			throwOnHttpError: false,
			throwOnEnvelopeError: false,
		},
	);
	return data ?? null;
}

export async function resolveProductSkuInput(
	input: CartInput,
): Promise<ResolvedCartInput> {
	if (input.skuId) return { ...input, skuId: input.skuId };

	const productId = input.productId ?? input.id;
	const product = await fetchProductDetailForCart(productId);
	const sku = product?.skus?.find((candidate) => candidate.id != null);

	if (!product || !sku?.id) {
		throw new Error();
	}

	const skuId = String(sku.id);
	const resolvedProductId = product.id ?? productId;
	const price = effectiveSkuPrice(sku);

	return {
		...input,
		id: skuId,
		skuId,
		productId: resolvedProductId,
		name: input.name || product.name || "",
		price: price > 0 ? String(price) : input.price,
		image: input.image || product.imageKey || product.imageKeys?.[0],
		unit: sku.skuName || sku.name || input.unit,
		status: product.status ?? input.status,
		sellerName: input.sellerName || product.seller?.name || product.sellerName,
		sellerStoreId:
			input.sellerStoreId ||
			(product.seller?.storeId != null
				? String(product.seller.storeId)
				: product.storeId != null
					? String(product.storeId)
					: undefined),
		sellerLogoUrl:
			input.sellerLogoUrl || product.seller?.logoUrl?.trim() || undefined,
		href: input.href || `/products/${resolvedProductId}`,
	};
}
