"use client";

import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";
import { type CheckoutDraft, writeCheckoutDraft } from "./draft";

const PLACED_KEY = LOCAL_PRIVATE_KEYS.checkoutPlaced.key;

export interface PlacedCheckout {
	scope: string;
	orderNo: string;
}

export function writePlacedCheckout(placed: PlacedCheckout) {
	if (typeof window === "undefined") return;
	try {
		window.sessionStorage.setItem(PLACED_KEY, JSON.stringify(placed));
	} catch {}
}

export function readPlacedCheckout(): PlacedCheckout | null {
	if (typeof window === "undefined") return null;
	try {
		const raw = window.sessionStorage.getItem(PLACED_KEY);
		return raw ? (JSON.parse(raw) as PlacedCheckout) : null;
	} catch {
		return null;
	}
}

export function clearPlacedCheckout() {
	if (typeof window === "undefined") return;
	try {
		window.sessionStorage.removeItem(PLACED_KEY);
	} catch {}
}

export function startCheckoutDraft(draft: CheckoutDraft) {
	writeCheckoutDraft(draft);
	clearPlacedCheckout();
}
