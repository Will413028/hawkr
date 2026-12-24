import type { MessageInitShape } from "@bufbuild/protobuf";
import type { ListStoresRequestSchema } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { Role } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import {
	KYCStatus,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { AdminError } from "@/lib/error-text";

export const FILTER_TABS = [
	"all",
	"approved",
	"pending",
	"rejected",
	"suspended",
	"closed",
] as const;

export type FilterTab = (typeof FILTER_TABS)[number];

export const FILTER_TAB_LABEL: Record<FilterTab, string> = {
	all: "全部",
	approved: "已核准",
	pending: "待審核",
	rejected: "已退回",
	suspended: "停權中",
	closed: "已關閉",
};

export function parseFilterTab(raw: string | null | undefined): FilterTab {
	return (FILTER_TABS as readonly string[]).includes(raw ?? "")
		? (raw as FilterTab)
		: "all";
}

type ListStoresInit = MessageInitShape<typeof ListStoresRequestSchema>;

export function filterFields(
	tab: FilterTab,
): Pick<
	ListStoresInit,
	"status" | "kycStatus" | "kycAwaitingReview" | "suspended"
> {
	switch (tab) {
		case "all":
			return {};
		case "approved":
			return { kycStatus: KYCStatus.KYC_STATUS_APPROVED };
		case "pending":
			return { kycAwaitingReview: true };
		case "rejected":
			return { kycStatus: KYCStatus.KYC_STATUS_REJECTED };
		case "suspended":
			return { suspended: true };
		case "closed":
			return { status: StoreStatus.CLOSED };
	}
}

export interface ListStoresInput {
	tab: FilterTab;

	query?: string;

	accountId?: string;
	pageToken?: string;
	pageSize: number;
}

export function listStoresRequest(input: ListStoresInput): ListStoresInit {
	const request: ListStoresInit = {
		pageSize: input.pageSize,
		...filterFields(input.tab),
	};
	if (input.query) request.query = input.query;
	if (input.accountId) request.accountId = input.accountId;
	if (input.pageToken) request.pageToken = input.pageToken;
	return request;
}

export type StoreSearch =
	| { kind: "none" }
	| { kind: "text"; query: string }
	| { kind: "email"; email: string };

export function planStoreSearch(keyword: string): StoreSearch {
	const text = keyword.trim();
	if (!text) return { kind: "none" };
	if (text.includes("@")) return { kind: "email", email: text };
	return { kind: "text", query: text };
}

export const ACCOUNT_LOOKUP_PAGE_SIZE = 20;

const ACCOUNT_LOOKUP_MAX_PAGES = 10;

export function accountLookupRequest(
	email: string,
	pageToken: string,
): {
	email: string;
	role: Role;
	pageSize: number;
	pageToken?: string;
} {
	const request = {
		email,
		role: Role.SELLER,
		pageSize: ACCOUNT_LOOKUP_PAGE_SIZE,
	};
	return pageToken ? { ...request, pageToken } : request;
}

export async function collectAccountIds(
	email: string,
	fetchPage: (
		request: ReturnType<typeof accountLookupRequest>,
	) => Promise<{ accounts: readonly { id: string }[]; nextPageToken: string }>,
): Promise<string[]> {
	const ids: string[] = [];
	let pageToken = "";
	for (let page = 0; page < ACCOUNT_LOOKUP_MAX_PAGES; page++) {
		const res = await fetchPage(accountLookupRequest(email, pageToken));
		for (const account of res.accounts) {
			if (!ids.includes(account.id)) ids.push(account.id);
		}
		if (!res.nextPageToken) return ids;
		pageToken = res.nextPageToken;
	}
	throw new AdminError("account.tooManyPages", {
		email,
		pages: ACCOUNT_LOOKUP_MAX_PAGES,
	});
}

export function mergeStoreLists<T extends { store?: { id: string } }>(
	lists: readonly (readonly T[])[],
): T[] {
	const seen = new Set<string>();
	const out: T[] = [];
	for (const item of lists.flat()) {
		const id = item.store?.id ?? "";
		if (id && seen.has(id)) continue;
		if (id) seen.add(id);
		out.push(item);
	}
	return out;
}

export const STORES_PER_ACCOUNT = 100;

export function textSearchRequest(
	search: Exclude<StoreSearch, { kind: "email" }>,
	input: Omit<ListStoresInput, "query" | "accountId">,
): ReturnType<typeof listStoresRequest> {
	return listStoresRequest({
		...input,
		query: search.kind === "text" ? search.query : "",
	});
}
