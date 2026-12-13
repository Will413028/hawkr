import {
	ProductStatus,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { ProductFilter } from "@/lib/products/repo";
import type { InventoryFilter } from "./inventoryUiStore";

export function stockStatusOf(filter: InventoryFilter): StockStatus {
	if (filter === "low") return StockStatus.LOW;
	if (filter === "out") return StockStatus.OUT_OF_STOCK;
	return StockStatus.UNSPECIFIED;
}

export function buildInventoryFilter(
	filter: InventoryFilter,
	query: string,
): ProductFilter {
	return {
		status: ProductStatus.UNSPECIFIED,
		stockStatus: stockStatusOf(filter),
		query: query.trim(),
	};
}

export type SkuStockLevel = "out" | "low" | "ok";

export function skuStockLevel(
	stockQty: number,
	threshold: number | undefined,
): SkuStockLevel {
	if (stockQty <= 0) return "out";
	if (threshold !== undefined && stockQty <= threshold) return "low";
	return "ok";
}
