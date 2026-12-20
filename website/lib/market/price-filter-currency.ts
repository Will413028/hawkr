import { formatMoney, minorToMoney } from "@hawkr/api/proto/money";
import * as React from "react";

let current = "";
const listeners = new Set<() => void>();

export function publishPriceFilterCurrency(code: string): void {
	if (!code || code === current) return;
	current = code;
	for (const listener of listeners) listener();
}

export function readPriceFilterCurrency(): string {
	return current;
}

export function resetPriceFilterCurrency(): void {
	current = "";
	for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
	listeners.add(listener);
	return () => listeners.delete(listener);
}

export function usePriceFilterCurrency(): string {
	return React.useSyncExternalStore(
		subscribe,
		readPriceFilterCurrency,
		() => "",
	);
}

function formatBound(raw: string, currency: string): string {
	if (!currency || !/^\d+$/.test(raw)) return raw;
	try {
		return formatMoney(minorToMoney(currency, BigInt(raw)));
	} catch {
		return raw;
	}
}

export interface PriceFilterRange {
	min: string;
	max: string;
	noMax: string;
}

export function formatPriceFilterRange(
	range: PriceFilterRange,
	currency: string,
): string {
	return `${formatBound(range.min || "0", currency)} – ${
		range.max ? formatBound(range.max, currency) : range.noMax
	}`;
}
