import {
	currencyPrefix,
	formatMoney,
	minorToMoney,
} from "@hawkr/api/proto/money";

export function buyerCurrencySymbol(currencyCode: string): string {
	return currencyCode ? currencyPrefix(currencyCode) : "";
}

export function buyerCurrencyName(
	currencyCode: string,
	locale = "zh-TW",
): string {
	if (!currencyCode) return "";
	try {
		return (
			new Intl.DisplayNames(locale, { type: "currency" }).of(currencyCode) ??
			currencyCode
		);
	} catch {
		return currencyCode;
	}
}

export function formatBuyerAmount(
	amountMinor: string,
	currencyCode: string,
): string {
	return formatMoney(minorToMoney(currencyCode, BigInt(amountMinor)));
}
