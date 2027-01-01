"use client";

import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	SellerAdminService,
	type Store,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useQuery } from "@tanstack/react-query";
import { errorMessage } from "@/lib/error-text";
import { mergeStoreLists } from "@/lib/store-search";
import { useStoreSearch } from "@/lib/use-store-search";
import type { Choice, SearchResults, SearchSource } from "./types";

const STORE_RESULT_LIMIT = 20;
const STORE_BATCH_SIZE = 100;

export function storeChoice(store: Store): Choice {
	return {
		id: store.id,
		name: store.storeName || "沒有店名",
		detail: `店家代碼 ${store.storeCode}`,
		accountId: store.accountId,
	};
}

function useStoreById(keyword: string | null) {
	const transport = useTransport();
	return useQuery({
		queryKey: ["search-select", "store-by-id", keyword],
		enabled: Boolean(keyword),
		queryFn: async () => {
			const client = createClient(SellerAdminService, transport);
			try {
				return (await client.batchGetStores({ ids: [keyword ?? ""] })).stores;
			} catch (error) {
				const code = ConnectError.from(error).code;
				if (code === Code.NotFound || code === Code.InvalidArgument) return [];
				throw error;
			}
		},
	});
}

function useStoreResults(
	keyword: string | null,
	includeClosed: boolean,
): SearchResults {
	const input = {
		keyword: keyword ?? "",
		pageToken: "",
		pageSize: STORE_RESULT_LIMIT,
	};
	const current = useStoreSearch({
		...input,
		tab: "all",
		enabled: Boolean(keyword),
	});
	const closed = useStoreSearch({
		...input,
		tab: "closed",
		enabled: includeClosed && Boolean(keyword),
	});
	const byId = useStoreById(keyword);
	const matched = (byId.data ?? [])
		.filter((item) => includeClosed || item.status !== StoreStatus.CLOSED)
		.map((item) => ({ ...storeChoice(item), match: "ID 相符" }));
	const listed = mergeStoreLists([current.items, closed.items]).flatMap(
		(item) => (item.store ? [storeChoice(item.store)] : []),
	);
	const error = current.error ?? closed.error ?? byId.error;
	return {
		choices: [
			...matched,
			...listed.filter(
				(choice) => !matched.some((found) => found.id === choice.id),
			),
		],
		loading: current.isLoading || closed.isLoading || byId.isLoading,
		error: error ? errorMessage(error) : "",
		retry: () => {
			current.refetch();
			void byId.refetch();
			if (includeClosed) closed.refetch();
		},
		truncated: current.nextPageToken !== "" || closed.nextPageToken !== "",
	};
}

function useStoreDetails(ids: readonly string[]) {
	const transport = useTransport();
	const query = useQuery({
		queryKey: ["search-select", "stores", ids],
		enabled: ids.length > 0,
		queryFn: async () => {
			const client = createClient(SellerAdminService, transport);
			const found: Store[] = [];
			for (let at = 0; at < ids.length; at += STORE_BATCH_SIZE) {
				const res = await client.batchGetStores({
					ids: ids.slice(at, at + STORE_BATCH_SIZE),
				});
				found.push(...res.stores);
			}
			return found;
		},
	});
	return new Map(
		(query.data ?? []).map((store) => [store.id, storeChoice(store)]),
	);
}

const store = {
	placeholder: "店家名稱、店家代碼或店家 ID",
	searchOnEmpty: false,
	useDetails: useStoreDetails,
};

export const currentStoreSource: SearchSource = {
	...store,
	useResults: function useCurrentStores(keyword) {
		return useStoreResults(keyword, false);
	},
};

export const anyStoreSource: SearchSource = {
	...store,
	useResults: function useAnyStores(keyword) {
		return useStoreResults(keyword, true);
	},
};
