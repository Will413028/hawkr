import type { ProductCard } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { minorUnitsOrZero } from "../money/minor-units";

export function productCardPriceRange(product: ProductCard | undefined): {
	min: number;
	max: number;
} {
	return {
		min: Number(minorUnitsOrZero(product?.minPrice)),
		max: Number(minorUnitsOrZero(product?.maxPrice)),
	};
}
