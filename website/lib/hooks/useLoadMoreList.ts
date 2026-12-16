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

export function readLoadMoreUrlToken(): string {
	return (
		new URLSearchParams(window.location.search).get(LOAD_MORE_URL_PARAM) ?? ""
	);
}

export function writeLoadMoreUrlToken(token: string) {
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
	const [restored, setRestored] = React.useState(false);
	const fingerprint = JSON.stringify(initial);
	const [seen, setSeen] = React.useState(fingerprint);
	const controller = React.useRef<AbortController | null>(null);
	const fetchRef = React.useRef(fetchPage);
	fetchRef.current = fetchPage;

	if (seen !== fingerprint) {
		setSeen(fingerprint);
		if (!restored) {
			setItems(initial.items);
			setNext(initial.nextPageToken);
		}
	}

	const load = React.useCallback(
		async (token: string, mode: "append" | "restore") => {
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
				if (mode === "restore") setRestored(true);
				writeLoadMoreUrlToken(token);
			} catch {
				if (ctl.signal.aborted) return;
				if (mode === "restore") writeLoadMoreUrlToken("");
				else setError(true);
			} finally {
				if (controller.current === ctl) setLoading(false);
			}
		},
		[],
	);

	React.useEffect(() => {
		const token = readLoadMoreUrlToken();
		if (token) void load(token, "restore");
		return () => controller.current?.abort();
	}, [load]);

	const loadMore = React.useCallback(async () => {
		if (!next || loading) return;
		await load(next, "append");
	}, [next, loading, load]);

	const restart = React.useCallback(() => {
		controller.current?.abort();
		setItems(initial.items);
		setNext(initial.nextPageToken);
		setRestored(false);
		setError(false);
		setLoading(false);
		writeLoadMoreUrlToken("");
	}, [initial]);

	return {
		items,
		hasMore: next !== "",
		loading,
		error,
		restored,
		loadMore,
		restart,
	};
}
