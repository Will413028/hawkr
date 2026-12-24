"use client";

import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";

export const CHECKOUT_DRAFT_STORAGE_KEY = LOCAL_PRIVATE_KEYS.checkoutDraft.key;

const CHECKOUT_DRAFT_PII_KEY = LOCAL_PRIVATE_KEYS.checkoutDraftPii.key;

export interface CheckoutRecipient {
	addressId: string;
	name: string;
	phone: string;
	regionCode: string;
	postalCode: string;
	administrativeArea: string;
	locality: string;
	addressLines: string[];
}

export interface CheckoutDraftVoucher {
	id: string;
	title: string;
}

export interface CheckoutDraftStore {
	storeId: string;
	name: string;
	logoUrl?: string;
	skuIds: string[];
	shippingOptionHandle: string;
}

export interface CheckoutDraft {
	version: 3;
	createdAt: number;
	stores: CheckoutDraftStore[];
	recipient?: CheckoutRecipient;
	voucher?: CheckoutDraftVoucher;
	notes: Record<string, string>;
}

interface CheckoutDraftPii {
	recipient?: CheckoutRecipient;
	notes?: Record<string, string>;
}

export function draftSkuIds(draft: CheckoutDraft): string[] {
	return draft.stores.flatMap((store) => store.skuIds);
}

function isStore(value: unknown): value is CheckoutDraftStore {
	if (!value || typeof value !== "object") return false;
	const store = value as Partial<CheckoutDraftStore>;
	return (
		typeof store.storeId === "string" &&
		store.storeId.length > 0 &&
		Array.isArray(store.skuIds) &&
		store.skuIds.length > 0 &&
		store.skuIds.every((id) => typeof id === "string" && id.length > 0) &&
		typeof store.shippingOptionHandle === "string"
	);
}

function isStoredDraft(value: unknown): value is CheckoutDraft {
	if (!value || typeof value !== "object") return false;
	const draft = value as Partial<CheckoutDraft>;
	return (
		draft.version === 3 &&
		typeof draft.createdAt === "number" &&
		Array.isArray(draft.stores) &&
		draft.stores.length > 0 &&
		draft.stores.every(isStore)
	);
}

function readPii(): CheckoutDraftPii {
	try {
		const raw = window.sessionStorage.getItem(CHECKOUT_DRAFT_PII_KEY);
		if (!raw) return {};
		const parsed = JSON.parse(raw) as unknown;
		return parsed && typeof parsed === "object"
			? (parsed as CheckoutDraftPii)
			: {};
	} catch {
		return {};
	}
}

export function readCheckoutDraft(): CheckoutDraft | null {
	if (typeof window === "undefined") return null;
	try {
		const raw = window.localStorage.getItem(CHECKOUT_DRAFT_STORAGE_KEY);
		if (!raw) return null;
		const parsed = JSON.parse(raw) as unknown;
		if (!isStoredDraft(parsed)) return null;
		const pii = readPii();
		return {
			...parsed,
			recipient: pii.recipient?.regionCode ? pii.recipient : undefined,
			notes: pii.notes ?? {},
		};
	} catch {
		return null;
	}
}

export function writeCheckoutDraft(draft: CheckoutDraft) {
	if (typeof window === "undefined") return;
	const { recipient, notes, ...base } = draft;
	window.localStorage.setItem(CHECKOUT_DRAFT_STORAGE_KEY, JSON.stringify(base));
	try {
		window.sessionStorage.setItem(
			CHECKOUT_DRAFT_PII_KEY,
			JSON.stringify({ recipient, notes }),
		);
	} catch {}
}

export function clearCheckoutDraft() {
	if (typeof window === "undefined") return;
	window.localStorage.removeItem(CHECKOUT_DRAFT_STORAGE_KEY);
	try {
		window.sessionStorage.removeItem(CHECKOUT_DRAFT_PII_KEY);
	} catch {}
}
