import {
	ProductStatus,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { ProductFilter } from "@/lib/products/repo";
import type { ProductStatusView } from "./productsUiStore";

export function buildMyProductFilter(
	view: ProductStatusView,
	query: string,
): ProductFilter {
	const trimmed = query.trim();
	return {
		status:
			view === "draft"
				? ProductStatus.DRAFT
				: view === "active"
					? ProductStatus.ACTIVE
					: view === "archived"
						? ProductStatus.ARCHIVED
						: ProductStatus.UNSPECIFIED,
		stockStatus:
			view === "low_stock" ? StockStatus.LOW : StockStatus.UNSPECIFIED,
		query: trimmed,
	};
}
