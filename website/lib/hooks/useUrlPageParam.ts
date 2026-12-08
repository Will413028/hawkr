"use client";

import * as React from "react";

export function useUrlPageParam(): [number, (page: number) => void] {
	const [page, setPageState] = React.useState(1);

	React.useEffect(() => {
		const sync = () => {
			const raw = new URLSearchParams(window.location.search).get("page");
			const parsed = Number(raw);
			setPageState(Number.isFinite(parsed) && parsed > 0 ? parsed : 1);
		};
		sync();
		window.addEventListener("popstate", sync);
		return () => window.removeEventListener("popstate", sync);
	}, []);

	const setPage = React.useCallback((next: number) => {
		const target = Number.isFinite(next) && next > 0 ? next : 1;
		const url =
			target > 1
				? `${window.location.pathname}?page=${target}`
				: window.location.pathname;
		window.history.pushState(null, "", url);
		setPageState(target);
		window.scrollTo({ top: 0 });
	}, []);

	return [page, setPage];
}
