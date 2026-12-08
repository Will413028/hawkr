"use client";

import * as React from "react";

export const LOAD_MORE_URL_PARAM = "after";

export interface TokenPage<T> {
	items: T[];
	nextPageToken: string;
}

interface Options<T> {
	initial: TokenPage<T>;
	fetchPage: (token: string, signal: AbortSignal) => Promise<TokenPage<T>>;
}

function urlToken(): string {
	return (
		new URLSearchParams(window.location.search).get(LOAD_MORE_URL_PARAM) ?? ""
	);
}

function writeUrlToken(token: string) {
	const url = new URL(window.location.href);
	if (token) url.searchParams.set(LOAD_MORE_URL_PARAM, token);
	else url.searchParams.delete(LOAD_MORE_URL_PARAM);
	window.history.replaceState(window.history.state, "", url);
}

export function useLoadMoreList<T>({ initial, fetchPage }: Options<T>) {
	const [items, setItems] = React.useState(initial.items);
	const [next, setNext] = React.useState(initial.nextPageToken);
	const [loading, setLoading] = React.useState(false);
	const [error, setError] = React.useState(false);
	const controller = React.useRef<AbortController | null>(null);
	const fetchRef = React.useRef(fetchPage);
	fetchRef.current = fetchPage;

	const load = React.useCallback(
		async (token: string, mode: "append" | "replace") => {
			controller.current?.abort();
			const ctl = new AbortController();
			controller.current = ctl;
			setLoading(true);
			setError(false);
			try {
				const page = await fetchRef.current(token, ctl.signal);
				if (ctl.signal.aborted) return;
				setItems((prev) =>
					mode === "append" ? [...prev, ...page.items] : page.items,
				);
				setNext(page.nextPageToken);
				writeUrlToken(token);
			} catch {
				if (!ctl.signal.aborted) setError(true);
			} finally {
				if (controller.current === ctl) setLoading(false);
			}
		},
		[],
	);

	React.useEffect(() => {
		const token = urlToken();
		if (token) void load(token, "replace");
		return () => controller.current?.abort();
	}, [load]);

	const loadMore = React.useCallback(async () => {
		if (!next || loading) return;
		await load(next, "append");
	}, [next, loading, load]);

	return { items, hasMore: next !== "", loading, error, loadMore };
}
