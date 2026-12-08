export function updateUrlParams(
	updates: Record<string, string | null | undefined>,
	options?: { replace?: boolean },
): void {
	if (typeof window === "undefined") return;
	const params = new URLSearchParams(window.location.search);
	for (const [key, value] of Object.entries(updates)) {
		if (value == null || value === "") params.delete(key);
		else params.set(key, value);
	}
	const qs = params.toString();
	const url = qs
		? `${window.location.pathname}?${qs}`
		: window.location.pathname;
	if (options?.replace) window.history.replaceState(null, "", url);
	else window.history.pushState(null, "", url);
}
