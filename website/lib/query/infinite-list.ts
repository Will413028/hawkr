import type {
	InfiniteData,
	QueryClient,
	QueryKey,
} from "@tanstack/react-query";

export interface ListPage<T> {
	records: T[];

	nextPageToken: string;
	pageSize: number;
}

export type ListData<T> = InfiniteData<ListPage<T>, string>;

export const FIRST_PAGE_PARAM: string = "";

export function nextPageParam(last: ListPage<unknown>): string | undefined {
	return last.nextPageToken === "" ? undefined : last.nextPageToken;
}

export function seedPages<T>(page: ListPage<T>): ListData<T> {
	return { pages: [page], pageParams: [FIRST_PAGE_PARAM] };
}

export function flattenPages<T>(
	data: InfiniteData<ListPage<T>, unknown> | undefined,
): T[] {
	return data ? data.pages.flatMap((page) => page.records) : [];
}

export function lastPageLoaded<T>(data: ListData<T> | undefined): boolean {
	if (!data || data.pages.length === 0) return false;
	return data.pages[data.pages.length - 1].nextPageToken === "";
}

export function appendToLastPage<T>(data: ListData<T>, item: T): ListData<T> {
	const last = data.pages.length - 1;
	return {
		...data,
		pages: data.pages.map((page, index) =>
			index === last ? { ...page, records: [...page.records, item] } : page,
		),
	};
}

export function mapItems<T>(
	data: ListData<T>,
	fn: (item: T) => T,
): ListData<T> {
	return {
		...data,
		pages: data.pages.map((page) => ({
			...page,
			records: page.records.map(fn),
		})),
	};
}

export function mapItem<T extends { id: string }>(
	data: ListData<T>,
	id: string,
	fn: (item: T) => T,
): ListData<T> {
	return mapItems(data, (item) => (item.id === id ? fn(item) : item));
}

export function removeItem<T extends { id: string }>(
	data: ListData<T>,
	id: string,
): ListData<T> {
	return {
		...data,
		pages: data.pages.map((page) => ({
			...page,
			records: page.records.filter((item) => item.id !== id),
		})),
	};
}

export interface ItemLocation {
	page: number;
	index: number;
}

export function locateItem<T extends { id: string }>(
	data: ListData<T> | undefined,
	id: string,
): ItemLocation | undefined {
	if (!data) return undefined;
	for (let page = 0; page < data.pages.length; page++) {
		const index = data.pages[page].records.findIndex((item) => item.id === id);
		if (index >= 0) return { page, index };
	}
	return undefined;
}

export function findItem<T extends { id: string }>(
	data: ListData<T> | undefined,
	id: string,
): T | undefined {
	const at = locateItem(data, id);
	return at && data ? data.pages[at.page].records[at.index] : undefined;
}

export function restoreItem<T extends { id: string }>(
	data: ListData<T>,
	item: T,
	at: ItemLocation,
): ListData<T> {
	if (locateItem(data, item.id)) return mapItem(data, item.id, () => item);
	if (data.pages.length === 0) return data;
	const pageIndex = Math.min(at.page, data.pages.length - 1);
	return {
		...data,
		pages: data.pages.map((page, i) => {
			if (i !== pageIndex) return page;
			const records = [...page.records];
			records.splice(Math.min(at.index, records.length), 0, item);
			return { ...page, records };
		}),
	};
}

interface Counted {
	id: string;
	state: string;
	replyCount?: number;
}

export function addReplyCount<T extends Counted>(
	data: ListData<T>,
	id: string,
	delta: number,
): ListData<T> {
	return mapItem(data, id, (item) => ({
		...item,
		replyCount: Math.max(0, (item.replyCount ?? 0) + delta),
	}));
}

export function dropReplyCount<T extends Counted>(
	data: ListData<T>,
	id: string,
): ListData<T> {
	const next = addReplyCount(data, id, -1);
	const parent = findItem(next, id);
	if (parent && parent.state !== "visible" && (parent.replyCount ?? 0) === 0) {
		return removeItem(next, id);
	}
	return next;
}

function fetchingMore(queryClient: QueryClient, key: QueryKey): boolean {
	const state = queryClient.getQueryState(key);
	if (state?.fetchStatus !== "fetching") return false;
	const meta = state.fetchMeta as { fetchMore?: unknown } | null;
	return Boolean(meta?.fetchMore);
}

function settled(queryClient: QueryClient, key: QueryKey): Promise<void> {
	return new Promise((resolve) => {
		const cache = queryClient.getQueryCache();
		const done = () =>
			queryClient.getQueryState(key)?.fetchStatus !== "fetching";
		if (done()) return resolve();
		const unsubscribe = cache.subscribe(() => {
			if (!done()) return;
			unsubscribe();
			resolve();
		});
	});
}

export async function cancelListRefetch(
	queryClient: QueryClient,
	key: QueryKey,
): Promise<void> {
	if (!queryClient.getQueryState(key)?.data) return;
	if (fetchingMore(queryClient, key)) {
		await settled(queryClient, key);
		return;
	}
	await queryClient.cancelQueries({ queryKey: key });
}

export async function invalidateList(
	queryClient: QueryClient,
	key: QueryKey,
): Promise<void> {
	await queryClient.invalidateQueries(
		{ queryKey: key },
		{ cancelRefetch: !fetchingMore(queryClient, key) },
	);
}
