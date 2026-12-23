import type { APIRequestContext, APIResponse } from "@playwright/test";

export const SEARCH_PRODUCTS_PATH =
	"/api/connect/hawkr.catalog.v1alpha1.CatalogPublicService/SearchProducts";

export interface CatalogProductRef {
	productId: string;
	storeId: string;
}

export async function postSearchProducts(
	request: APIRequestContext,
	pageSize: number,
	origin = "",
): Promise<APIResponse> {
	return request.post(`${origin}${SEARCH_PRODUCTS_PATH}`, {
		data: { pageSize },
		headers: { "Connect-Protocol-Version": "1" },
		failOnStatusCode: false,
		timeout: 15_000,
	});
}

function numericId(value: unknown): string {
	return (typeof value === "string" || typeof value === "number") &&
		/^\d+$/.test(String(value))
		? String(value)
		: "";
}

function uuidId(value: unknown): string {
	return typeof value === "string" && /^[0-9a-f-]{36}$/i.test(value)
		? value
		: "";
}

export function catalogProducts(body: unknown): CatalogProductRef[] {
	const products = (
		body as {
			products?: { id?: unknown; store?: { id?: unknown } }[];
		}
	).products;
	return (products ?? []).map((product) => ({
		productId: uuidId(product.id),
		storeId: numericId(product.store?.id),
	}));
}
