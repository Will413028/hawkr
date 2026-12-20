const PENDING_KEY = "hawkr:pending_purchase";
const TRACKED_PREFIX = "hawkr:purchase_tracked:";

export interface PendingPurchase {
	orderNos: string[];
	currency: string | undefined;
}

export function setPendingPurchase(
	orderNos: string[],
	currency: string | undefined,
): void {
	if (typeof sessionStorage === "undefined" || orderNos.length === 0) return;
	try {
		sessionStorage.setItem(PENDING_KEY, JSON.stringify({ orderNos, currency }));
	} catch {}
}

export function readPendingPurchase(): PendingPurchase {
	const none = { orderNos: [], currency: undefined };
	if (typeof sessionStorage === "undefined") return none;
	try {
		const raw = sessionStorage.getItem(PENDING_KEY);
		const parsed = raw ? (JSON.parse(raw) as unknown) : null;
		if (typeof parsed !== "object" || parsed === null) return none;
		const { orderNos, currency } = parsed as Record<string, unknown>;
		if (!Array.isArray(orderNos)) return none;
		return {
			orderNos: orderNos.map(String),
			currency: typeof currency === "string" && currency ? currency : undefined,
		};
	} catch {
		return none;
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
