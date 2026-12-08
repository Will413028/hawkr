export type RoleSlot = "buyer" | "seller";

export const ACTIVE_ROLE_STORAGE_KEY = "hkui:auth:active-role";

function isBrowser() {
	return typeof window !== "undefined";
}

export function parseRole(v: unknown): RoleSlot | null {
	return v === "buyer" || v === "seller" ? v : null;
}

export function roleToHeader(role: RoleSlot | null): string | undefined {
	if (role === "buyer") return "BUYER";
	if (role === "seller") return "SELLER";
	return undefined;
}

export function canUsePerspective(
	account: { isSeller: boolean },
	slot: RoleSlot,
): boolean {
	return slot === "buyer" || account.isSeller;
}

export function effectiveActiveRole(
	account: { isSeller: boolean },
	stored: RoleSlot | null = getStoredActiveRole(),
): RoleSlot {
	return stored && canUsePerspective(account, stored) ? stored : "buyer";
}

export function getStoredActiveRole(): RoleSlot | null {
	if (!isBrowser()) return null;

	try {
		return parseRole(localStorage.getItem(ACTIVE_ROLE_STORAGE_KEY));
	} catch {
		return null;
	}
}

export function setStoredActiveRole(role: RoleSlot | null): void {
	if (!isBrowser()) return;
	try {
		if (role) localStorage.setItem(ACTIVE_ROLE_STORAGE_KEY, role);
		else localStorage.removeItem(ACTIVE_ROLE_STORAGE_KEY);
	} catch {}
}
