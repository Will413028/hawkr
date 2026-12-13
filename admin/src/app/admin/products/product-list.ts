import type { MessageInitShape } from "@bufbuild/protobuf";
import type { ListProductsRequestSchema } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import type { Store } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import {
	type Category,
	ProductStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	currentToken,
	firstPage,
	nextPage,
	type PageTokens,
} from "@/lib/keyset-pages";
import { unknownText } from "@/lib/ui-text";

export const PRODUCT_PAGE_SIZE = 10;

export const PRODUCT_STATUS_FILTERS = [
	ProductStatus.DRAFT,
	ProductStatus.ACTIVE,
	ProductStatus.ARCHIVED,
] as const;

const STATUS_PARAM: Readonly<Partial<Record<ProductStatus, string>>> = {
	[ProductStatus.DRAFT]: "draft",
	[ProductStatus.ACTIVE]: "active",
	[ProductStatus.ARCHIVED]: "archived",
};

export interface ProductListState {
	query: string;
	status: ProductStatus;
	cursor: string;
}

export function parseProductListState(
	params: Pick<URLSearchParams, "get">,
): ProductListState {
	const raw = params.get("status");
	const status =
		PRODUCT_STATUS_FILTERS.find((s) => STATUS_PARAM[s] === raw) ??
		ProductStatus.UNSPECIFIED;
	return {
		query: params.get("q") ?? "",
		status,
		cursor: params.get("cursor") ?? "",
	};
}

export function productListSearch(state: ProductListState): string {
	const params = new URLSearchParams();
	if (state.query) params.set("q", state.query);
	const statusParam = STATUS_PARAM[state.status];
	if (statusParam) params.set("status", statusParam);
	if (state.cursor) params.set("cursor", state.cursor);
	return params.toString();
}

export function tokensFromCursor(cursor: string): PageTokens {
	return cursor ? nextPage(firstPage(), cursor) : firstPage();
}

export function productListRequest(args: {
	query: string;
	status: ProductStatus;
	storeId?: string;
	tokens: PageTokens;
}): MessageInitShape<typeof ListProductsRequestSchema> {
	return {
		query: args.query,
		storeId: args.storeId ?? "",
		status: args.status,
		pageSize: PRODUCT_PAGE_SIZE,
		pageToken: currentToken(args.tokens),
	};
}

export function categoryNames(
	categories: readonly Category[],
): ReadonlyMap<string, string> {
	const names = new Map<string, string>();
	for (const top of categories) {
		names.set(top.id, top.name);
		for (const leaf of top.children) {
			names.set(leaf.id, `${top.name} / ${leaf.name}`);
		}
	}
	return names;
}

export function categoryLabel(
	names: ReadonlyMap<string, string>,
	categoryId: string,
): string {
	return names.get(categoryId) ?? unknownText();
}

export function storeNames(
	stores: readonly Pick<Store, "id" | "storeName">[],
): ReadonlyMap<string, string> {
	return new Map(stores.map((store) => [store.id, store.storeName]));
}

export function storeLabel(
	names: ReadonlyMap<string, string>,
	storeId: string,
): string {
	return names.get(storeId) || storeId;
}
