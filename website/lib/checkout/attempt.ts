"use client";

import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";

const ATTEMPT_KEY = LOCAL_PRIVATE_KEYS.checkoutAttempt.key;

export interface CheckoutAttempt {
	scope: string;
	fingerprint: string;
	key: string;
}

function read<T>(storageKey: string): T | null {
	if (typeof window === "undefined") return null;
	try {
		const raw = window.sessionStorage.getItem(storageKey);
		return raw ? (JSON.parse(raw) as T) : null;
	} catch {
		return null;
	}
}

function write(storageKey: string, value: unknown) {
	if (typeof window === "undefined") return;
	try {
		window.sessionStorage.setItem(storageKey, JSON.stringify(value));
	} catch {}
}

function remove(storageKey: string) {
	if (typeof window === "undefined") return;
	try {
		window.sessionStorage.removeItem(storageKey);
	} catch {}
}

type Attempts = Record<string, Omit<CheckoutAttempt, "scope">>;

function attempts(): Attempts {
	return read<Attempts>(ATTEMPT_KEY) ?? {};
}

export function storedAttempt(
	owns: (scope: string) => boolean,
): CheckoutAttempt | null {
	const found = Object.entries(attempts()).find(([scope]) => owns(scope));
	return found ? { scope: found[0], ...found[1] } : null;
}

export function openAttempt(scope: string, fingerprint: string): string {
	const key = crypto.randomUUID();
	write(ATTEMPT_KEY, { ...attempts(), [scope]: { fingerprint, key } });
	return key;
}

export function clearAttempt(scope: string) {
	const { [scope]: _cleared, ...rest } = attempts();
	if (Object.keys(rest).length === 0) remove(ATTEMPT_KEY);
	else write(ATTEMPT_KEY, rest);
}
