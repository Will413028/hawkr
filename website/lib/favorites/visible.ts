import type { Favorite } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";

export function isDisplayableFavorite(favorite: Favorite): boolean {
	const product = favorite.product;
	return Boolean(
		product &&
			!product.deleted &&
			product.available &&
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
