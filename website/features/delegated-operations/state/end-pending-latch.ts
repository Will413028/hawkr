export const DELEGATED_END_PENDING_STORAGE_KEY = "hawkr:adm:end-pending";

type StorageLike = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function browserSessionStore(): StorageLike | null {
	if (typeof window === "undefined") return null;
	try {
		return window.sessionStorage;
	} catch {
		return null;
	}
}

export function readEndPendingSessionId(
	store: StorageLike | null = browserSessionStore(),
): string | null {
	if (!store) return null;
	try {
		const raw = store.getItem(DELEGATED_END_PENDING_STORAGE_KEY);
		return raw !== null && raw.length > 0 ? raw : null;
	} catch {
		return null;
	}
}

export function writeEndPendingSessionId(
	sessionId: string,
	store: StorageLike | null = browserSessionStore(),
): void {
	if (!store || sessionId.length === 0) return;
	try {
		store.setItem(DELEGATED_END_PENDING_STORAGE_KEY, sessionId);
	} catch {}
}

export function clearEndPendingSessionId(
	store: StorageLike | null = browserSessionStore(),
): void {
	if (!store) return;
	try {
		store.removeItem(DELEGATED_END_PENDING_STORAGE_KEY);
	} catch {}
}

export function isEndLatched(input: {
	blockedInMemory: boolean;

	pendingSessionId: string | null;

	currentSessionId: string | null;
}): boolean {
	if (input.blockedInMemory) return true;
	return (
		input.pendingSessionId !== null &&
		input.pendingSessionId === input.currentSessionId
	);
}
