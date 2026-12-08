import { useEffect, useRef } from "react";

export function useScrollToHash(ready: boolean): void {
	const done = useRef(false);
	useEffect(() => {
		if (!ready || done.current) return;
		done.current = true;
		const raw = window.location.hash.slice(1);
		if (!raw) return;
		let id = raw;
		try {
			id = decodeURIComponent(raw);
		} catch {}
		document.getElementById(id)?.scrollIntoView({ block: "start" });
	}, [ready]);
}
