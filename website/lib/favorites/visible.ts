import type { Favorite } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";

export function isDisplayableFavorite(favorite: Favorite): boolean {
	const product = favorite.product;
	return Boolean(
		product &&
			!product.deleted &&
			product.availability === ProductAvailability.IN_STOCK &&
			product.name.trim() &&
			product.image?.uriTemplate.trim(),
	);
}

export function displayableFavorites(items: Favorite[]): Favorite[] {
	return items.filter(isDisplayableFavorite);
}

export function isBrowsableFavorite(favorite: Favorite): boolean {
	return Boolean(favorite.product?.id);
}

export function browsableFavorites(items: Favorite[]): Favorite[] {
	return items.filter(isBrowsableFavorite);
}

export function isUnreachableFavorite(
	product: Favorite["product"] | undefined,
): boolean {
	return Boolean(!product || product.deleted || !product.visible);
}
