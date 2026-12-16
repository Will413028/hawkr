import { sellerPublicClient } from "@/lib/connect/seller-public";
import type { PublicTransportOptions } from "@/lib/connect/transport";

export const LIST_STORES_PAGE_SIZE = 1000;

export interface StoreSitemapRow {
	storeCode: string;
	updatedAtMs?: number;
}

export interface StoresPage {
	stores: readonly {
		storeCode: string;
		updateTime?: { seconds: bigint; nanos: number };
	}[];
	nextPageToken: string;
}

export function storeSitemapRows(page: StoresPage): StoreSitemapRow[] {
	return page.stores
		.filter((s) => s.storeCode !== "")
		.map((s) => ({
			storeCode: s.storeCode,
			...(s.updateTime
				? {
						updatedAtMs:
							Number(s.updateTime.seconds) * 1000 +
							Math.floor(s.updateTime.nanos / 1e6),
					}
				: {}),
		}));
}

export async function collectAllStores(
	fetchPage: (pageToken: string) => Promise<StoresPage>,
): Promise<StoreSitemapRow[]> {
	const rows: StoreSitemapRow[] = [];
	const seen = new Set<string>();
	let token = "";
	do {
		const page = await fetchPage(token);
		rows.push(...storeSitemapRows(page));
		token = page.nextPageToken;
		if (token !== "") {
			if (seen.has(token)) {
				throw new Error(`ListStores repeated next_page_token "${token}"`);
			}
			seen.add(token);
		}
	} while (token !== "");
	return rows;
}

type ListStoresClient = {
	listStores(
		req: { pageSize: number; pageToken: string },
		opts: { signal?: AbortSignal },
	): Promise<StoresPage>;
};

export function fetchAllStoresWith(
	client: ListStoresClient,
	pageSignal?: () => AbortSignal,
): Promise<StoreSitemapRow[]> {
	return collectAllStores((pageToken) =>
		client.listStores(
			{ pageSize: LIST_STORES_PAGE_SIZE, pageToken },
			{ signal: pageSignal?.() },
		),
	);
}

export function fetchAllStoresForSitemap(
	opts: PublicTransportOptions & { pageSignal?: () => AbortSignal } = {},
): Promise<StoreSitemapRow[]> {
	const { pageSignal, ...transport } = opts;
	return fetchAllStoresWith(sellerPublicClient(transport), pageSignal);
}
