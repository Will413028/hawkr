const PENDING_KEY = "hawkr:pending_purchase";
const TRACKED_PREFIX = "hawkr:purchase_tracked:";

export function setPendingPurchase(orderNos: string[]): void {
	if (typeof sessionStorage === "undefined" || orderNos.length === 0) return;
	try {
		sessionStorage.setItem(PENDING_KEY, JSON.stringify(orderNos));
	} catch {}
}

export function readPendingPurchase(): string[] {
	if (typeof sessionStorage === "undefined") return [];
	try {
		const raw = sessionStorage.getItem(PENDING_KEY);
		const parsed = raw ? (JSON.parse(raw) as unknown) : null;
		return Array.isArray(parsed) ? parsed.map(String) : [];
	} catch {
		return [];
	}
}

export function clearPendingPurchase(): void {
	if (typeof sessionStorage === "undefined") return;
	try {
		sessionStorage.removeItem(PENDING_KEY);
	} catch {}
}

export function markPurchaseTracked(orderNo: string): boolean {
	if (typeof sessionStorage === "undefined") return true;
	const key = `${TRACKED_PREFIX}${orderNo}`;
	try {
		if (sessionStorage.getItem(key)) return false;
		sessionStorage.setItem(key, "1");
		return true;
	} catch {
		return true;
	}
}
