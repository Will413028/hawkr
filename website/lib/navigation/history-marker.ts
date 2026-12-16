const ENTRY_INDEX_KEY = "hk:entry-index";
const CURRENT_PATH_KEY = "hk:current-pathname";
const PREVIOUS_PATH_KEY = "hk:previous-pathname";

const BOUNCE_PREFIXES = ["/login", "/register", "/checkout/success"];

function readStore(): Storage | null {
	if (typeof window === "undefined") return null;
	try {
		return window.sessionStorage;
	} catch {
		return null;
	}
}

export function markAppEntry(): void {
	const store = readStore();
	if (!store) return;
	try {
		if (store.getItem(ENTRY_INDEX_KEY) !== null) return;
		store.setItem(ENTRY_INDEX_KEY, String(window.history.length));
	} catch {}
}

export function recordPathname(pathname: string): void {
	const store = readStore();
	if (!store || !pathname) return;
	try {
		const current = store.getItem(CURRENT_PATH_KEY);
		if (current === pathname) return;
		if (current) store.setItem(PREVIOUS_PATH_KEY, current);
		store.setItem(CURRENT_PATH_KEY, pathname);
	} catch {}
}

export function isBouncePathname(pathname: string | null): boolean {
	if (!pathname) return false;
	return BOUNCE_PREFIXES.some(
		(prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
	);
}

export function previousPathname(): string | null {
	const store = readStore();
	if (!store) return null;
	try {
		return store.getItem(PREVIOUS_PATH_KEY);
	} catch {
		return null;
	}
}

export function canGoBackInApp(): boolean {
	if (typeof window === "undefined") return false;
	const store = readStore();
	if (!store) return false;
	let entryIndex: string | null;
	try {
		entryIndex = store.getItem(ENTRY_INDEX_KEY);
	} catch {
		return false;
	}
	if (entryIndex === null) return false;
	const entry = Number.parseInt(entryIndex, 10);
	if (!Number.isFinite(entry)) return false;
	if (window.history.length <= entry) return false;
	return !isBouncePathname(previousPathname());
}
