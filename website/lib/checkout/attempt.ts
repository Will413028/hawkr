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

export function readAttempt(scope: string): CheckoutAttempt | null {
	const attempt = read<CheckoutAttempt>(ATTEMPT_KEY);
	return attempt?.scope === scope ? attempt : null;
}

export function idempotencyKeyFor(scope: string, content: unknown): string {
	const fingerprint = JSON.stringify(content);
	const previous = readAttempt(scope);
	if (previous?.fingerprint === fingerprint) return previous.key;
	const key = crypto.randomUUID();
	write(ATTEMPT_KEY, { scope, fingerprint, key });
	return key;
}

export function clearAttempt() {
	remove(ATTEMPT_KEY);
}
