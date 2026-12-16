import { sellerPublicClient } from "@/lib/connect/seller-public";
import { defaultLocale } from "@/lib/intl/locales";
import { isStoreAbsentError, isStoreCodeShape } from "./public-store";

const STORE_PATH = /^\/sellers\/([^/]+)(\/.*)?$/;

const LOOKUP_TIMEOUT_MS = 1_500;

export const PRESENT_TTL_MS = 60_000;
const MEMO_MAX_ENTRIES = 500;

export function createPresentMemo<V>() {
	const entries = new Map<string, { value: V; at: number }>();
	return {
		get(key: string): V | undefined {
			const hit = entries.get(key);
			if (!hit) return undefined;
			if (Date.now() - hit.at < PRESENT_TTL_MS) return hit.value;
			entries.delete(key);
			return undefined;
		},
		set(key: string, value: V): void {
			if (entries.size >= MEMO_MAX_ENTRIES) entries.clear();
			entries.set(key, { value, at: Date.now() });
		},
		delete(key: string): void {
			entries.delete(key);
		},
		clear(): void {
			entries.clear();
		},
	};
}

const presentStoreMemo = createPresentMemo<string>();

export function __resetStorefrontGuardMemoForTest(): void {
	presentStoreMemo.clear();
}

export type StoreLookup =
	| { kind: "present"; storeId: string }
	| { kind: "absent" }
	| { kind: "unknown" };

export type StorefrontOutcome =
	| { kind: "pass"; storeId?: string }
	| { kind: "not-found" };

export function parseStorefrontPath(
	pathname: string,
): { storeCode: string; tail: string } | null {
	const match = STORE_PATH.exec(pathname);
	return match ? { storeCode: match[1], tail: match[2] ?? "" } : null;
}

export async function lookupStore(
	storeCode: string,
	visitorIp?: string | null,
): Promise<StoreLookup> {
	const memoised = presentStoreMemo.get(storeCode);
	if (memoised) return { kind: "present", storeId: memoised };
	try {
		const res = await sellerPublicClient({
			locale: defaultLocale,
			visitorIp: visitorIp ?? undefined,
		}).getStore({ storeCode }, { timeoutMs: LOOKUP_TIMEOUT_MS });
		const storeId = res.store?.id ?? "";
		if (!storeId) return { kind: "unknown" };
		presentStoreMemo.set(storeCode, storeId);
		return { kind: "present", storeId };
	} catch (err) {
		return isStoreAbsentError(err) ? { kind: "absent" } : { kind: "unknown" };
	}
}

export async function resolveStorefrontRequest(
	pathname: string,
	lookup: (storeCode: string) => Promise<StoreLookup> = lookupStore,
): Promise<StorefrontOutcome> {
	const parsed = parseStorefrontPath(pathname);
	if (!parsed) return { kind: "pass" };
	if (!isStoreCodeShape(parsed.storeCode)) return { kind: "not-found" };
	const result = await lookup(parsed.storeCode);
	if (result.kind === "absent") return { kind: "not-found" };
	return result.kind === "present"
		? { kind: "pass", storeId: result.storeId }
		: { kind: "pass" };
}
