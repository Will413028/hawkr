"use client";

import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";

export const CHECKOUT_DRAFT_STORAGE_KEY = LOCAL_PRIVATE_KEYS.checkoutDraft.key;
/**
 * Recipient carries the buyer's name, phone and address (PII).
 * They live in sessionStorage, not localStorage, so they survive a reload of
 * the checkout page but do NOT linger on a shared machine after the tab closes.
 * The non-PII selection (skus / delivery temperature / coupon) stays in localStorage so the
 * cross-tab `storage` double-submit guard keeps working.
 */
const CHECKOUT_DRAFT_PII_KEY = LOCAL_PRIVATE_KEYS.checkoutDraftPii.key;

export interface CheckoutDraftRecipient {
	id?: number | string;
	name: string;
	phone: string;
	line: string;
}

export interface CheckoutDraftCoupon {
	templateId: string;
	instanceId?: string;
	title: string;
	kind: string;
	estimatedDiscount: number;
}

export interface CheckoutDraftSeller {
	key: string;
	name: string;
	logoUrl?: string;
}

/**
 * Checkout 跨頁載體 — 只記「選擇」不記「快照」。
 *
 * Items 來源在 checkout 頁 mount 時直接 await loadCart() 拿後端權威 cart,
 * 與 buyer-app 行為對齊(後端是唯一真實來源)。draft 只負責跨路由傳遞
 * 使用者在 /cart 頁的選擇:勾了哪些 sku、選哪家賣家、配送溫層、優惠券、收件人。
 *
 * 不存 items 快照與 totals,避免 stale 資料被誤帶進 confirm payload。
 */
export interface CheckoutDraft {
	version: 2;
	createdAt: number;
	validateAt: number;
	seller: CheckoutDraftSeller;
	selectedSkuIds: string[];
	deliveryTemp: string;
	recipient?: CheckoutDraftRecipient;
	coupon?: CheckoutDraftCoupon;
	note: string;
}

interface CheckoutDraftPii {
	recipient?: CheckoutDraftRecipient;
}

function isCheckoutDraft(value: unknown): value is CheckoutDraft {
	if (!value || typeof value !== "object") return false;
	const draft = value as Partial<CheckoutDraft>;
	return (
		draft.version === 2 &&
		Array.isArray(draft.selectedSkuIds) &&
		draft.selectedSkuIds.length > 0 &&
		draft.selectedSkuIds.every(
			(id) => typeof id === "string" && id.length > 0,
		) &&
		typeof draft.deliveryTemp === "string" &&
		typeof draft.seller?.key === "string" &&
		typeof draft.createdAt === "number"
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
		if (!isCheckoutDraft(parsed)) return null;
		const pii = readPii();
		return {
			...parsed,
			recipient: pii.recipient ?? parsed.recipient,
		};
	} catch {
		return null;
	}
}

export function writeCheckoutDraft(draft: CheckoutDraft) {
	if (typeof window === "undefined") return;
	const { recipient, ...base } = draft;
	window.localStorage.setItem(CHECKOUT_DRAFT_STORAGE_KEY, JSON.stringify(base));
	try {
		if (recipient) {
			window.sessionStorage.setItem(
				CHECKOUT_DRAFT_PII_KEY,
				JSON.stringify({ recipient }),
			);
		} else {
			window.sessionStorage.removeItem(CHECKOUT_DRAFT_PII_KEY);
		}
	} catch {}
}

export function clearCheckoutDraft() {
	if (typeof window === "undefined") return;
	window.localStorage.removeItem(CHECKOUT_DRAFT_STORAGE_KEY);
	try {
		window.sessionStorage.removeItem(CHECKOUT_DRAFT_PII_KEY);
	} catch {}
}
