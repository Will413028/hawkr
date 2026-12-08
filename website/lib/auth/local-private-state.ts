import {
	LOCAL_PRIVATE_KEY_SPECS,
	type LocalPrivateKeySpec,
} from "./local-private-keys";
import { runLocalPrivateReset } from "./local-private-resets";

export const LOCAL_STATE_OWNER_KEY = "hawkr:local:owner";

function isBrowser(): boolean {
	return typeof window !== "undefined" && typeof localStorage !== "undefined";
}

function readOwner(): string | null {
	if (!isBrowser()) return null;
	return localStorage.getItem(LOCAL_STATE_OWNER_KEY);
}

function writeOwner(ownerId: string | null): void {
	if (!isBrowser()) return;
	if (ownerId === null) localStorage.removeItem(LOCAL_STATE_OWNER_KEY);
	else localStorage.setItem(LOCAL_STATE_OWNER_KEY, String(ownerId));
}

function notifyCleared(key: string): void {
	if (!isBrowser() || typeof StorageEvent !== "function") return;
	try {
		window.dispatchEvent(
			new StorageEvent("storage", { key, oldValue: null, newValue: null }),
		);
	} catch {}
}

function storageFor(area: "local" | "session"): Storage | null {
	try {
		return area === "local" ? window.localStorage : window.sessionStorage;
	} catch {
		return null;
	}
}

function clearRegisteredKey(spec: LocalPrivateKeySpec): void {
	try {
		runLocalPrivateReset(spec.key);
	} catch {}
	for (const area of spec.in) {
		try {
			storageFor(area)?.removeItem(spec.key);
		} catch {}
	}
	notifyCleared(spec.key);
}

export function syncLocalPrivateState(ownerId: string | null): void {
	if (!isBrowser()) return;
	const previousOwner = readOwner();
	if (previousOwner === ownerId) return;
	writeOwner(ownerId);
	for (const spec of LOCAL_PRIVATE_KEY_SPECS) {
		if (
			spec.clearOn === "leaving-a-signed-in-owner" &&
			previousOwner === null
		) {
			continue;
		}
		clearRegisteredKey(spec);
	}
}
