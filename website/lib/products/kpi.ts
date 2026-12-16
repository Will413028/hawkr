import {
	ProductStatus,
	StockStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { ProductRepo } from "./repo";

export interface ProductKpi {
	total: number;
	draft: number;
	active: number;
	archived: number;
	lowStock: number;
}

export async function fetchProductKpi(
	repo: ProductRepo,
	signal?: AbortSignal,
): Promise<ProductKpi> {
	const [total, draft, active, archived, lowStock] = await Promise.all([
		repo.count(undefined, { signal }),
		repo.count({ status: ProductStatus.DRAFT }, { signal }),
		repo.count({ status: ProductStatus.ACTIVE }, { signal }),
		repo.count({ status: ProductStatus.ARCHIVED }, { signal }),
		repo.count({ stockStatus: StockStatus.LOW }, { signal }),
	]);
	return {
		total: total.count,
		draft: draft.count,
		active: active.count,
		archived: archived.count,
		lowStock: lowStock.count,
	};
}
