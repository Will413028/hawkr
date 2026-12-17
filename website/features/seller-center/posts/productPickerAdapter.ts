import type { SellerProductSummary } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { imageUri } from "@/lib/media/image";
import { minorNumber } from "@/lib/money/minor-units";
import {
	formatPriceRange,
	type ProductPriceDisplay,
} from "@/lib/products/pricing";

export interface ProductRow {
	id: string;
	name: string;
	imageUrl?: string;
	price: ProductPriceDisplay;
}

function upperOrUndefined(min: number, max: number): number | undefined {
	return max > min ? max : undefined;
}

export function mapProductSummary(product: SellerProductSummary): ProductRow {
	const min = minorNumber(product.minPrice);
	const onSale = product.compareAtMinPrice !== undefined;
	const compareMin = product.compareAtMinPrice
		? minorNumber(product.compareAtMinPrice)
		: 0;
	const compareMax = product.compareAtMaxPrice
		? minorNumber(product.compareAtMaxPrice)
		: 0;
	return {
		id: product.id,
		name: product.title,
		imageUrl: imageUri(product.coverImage, "thumb"),
		price: {
			effectiveText: formatPriceRange(
				min,
				upperOrUndefined(min, minorNumber(product.maxPrice)),
			),
			...(onSale
				? {
						originalText: formatPriceRange(
							compareMin,
							upperOrUndefined(compareMin, compareMax),
						),
					}
				: {}),
			isOnSale: onSale,
		},
	};
}

export function mapProductSummaries(
	products: readonly SellerProductSummary[],
): ProductRow[] {
	return products.map(mapProductSummary);
}
