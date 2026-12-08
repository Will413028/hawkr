import type { CartInput, CartItem } from "@/lib/cart";
import {
	getProduct,
	type Product,
	ProductAvailability,
} from "@/lib/catalog/public";
import { imageUri } from "@/lib/media/image";

function pickSku(product: Product) {
	return (
		product.skus.find(
			(s) => s.availability === ProductAvailability.AVAILABLE,
		) ?? product.skus[0]
	);
}

export async function resolveCartInputSku(
	input: CartInput,
): Promise<CartInput> {
	if (input.skuId && input.productId != null) return input;

	const productId = String(input.productId ?? input.id);
	const product = await getProduct(productId);
	const sku = product ? pickSku(product) : undefined;

	if (!product || !sku) {
		throw new Error("此商品目前沒有可購買規格，請進入商品頁確認後再加入購物車");
	}

	const price = Number(sku.price);
	const unit = [sku.option1, sku.option2].filter(Boolean).join(" / ");
	const store = product.store;

	return {
		...input,
		id: sku.id,
		skuId: sku.id,
		productId: product.id,
		name: input.name || product.title || "商品",
		price: price > 0 ? String(price) : input.price,
		image: input.image || imageUri(product.gallery[0]?.image, "card"),
		unit: unit || input.unit,
		sellerName: input.sellerName || store?.name?.trim() || undefined,
		sellerStoreId: input.sellerStoreId || store?.id || undefined,
		sellerLogoUrl: input.sellerLogoUrl || imageUri(store?.logo, "avatar"),
		href: input.href || `/products/${product.id}`,
	};
}

export async function resolveLegacyCartItem(
	item: CartItem,
): Promise<CartInput | null> {
	try {
		return await resolveCartInputSku({
			id: item.productId != null ? String(item.productId) : item.id,
			skuId: item.productId != null ? item.skuId : undefined,
			productId: item.productId,
			name: item.name,
			price: item.price,
			image: item.image,
			unit: item.unit,
			href: item.href,
			status: item.status,
			sellerName: item.sellerName,
			sellerStoreId: item.sellerStoreId,
			sellerLogoUrl: item.sellerLogoUrl,
			quantity: item.quantity,
		});
	} catch {
		return null;
	}
}
