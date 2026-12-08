"use client";

import * as React from "react";

export function useBFCacheReset(onRestore: () => void): void {
	const cbRef = React.useRef(onRestore);
	cbRef.current = onRestore;

	React.useEffect(() => {
		if (typeof window === "undefined") return;
		const onPageShow = (e: PageTransitionEvent) => {
			if (e.persisted) cbRef.current();
		};
		window.addEventListener("pageshow", onPageShow);
		return () => window.removeEventListener("pageshow", onPageShow);
	}, []);
}
