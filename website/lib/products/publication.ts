import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";

export interface PurchaseAvailability {
	purchasable: boolean;
	canSubscribeRestock: boolean;
	discontinued: boolean;
}

export function derivePurchaseAvailability(
	availability: ProductAvailability | undefined,
): PurchaseAvailability {
	return {
		purchasable: availability === ProductAvailability.IN_STOCK,
		canSubscribeRestock: availability === ProductAvailability.OUT_OF_STOCK,
		discontinued:
			availability !== ProductAvailability.IN_STOCK &&
			availability !== ProductAvailability.OUT_OF_STOCK,
	};
}
