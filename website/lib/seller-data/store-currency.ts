import { MoneyError } from "@hawkr/api/proto/money";

export function storeCurrencyOf(response: {
	store?: { currencyCode?: string };
}): string {
	const currency = response.store?.currencyCode;
	if (!currency) throw new MoneyError("store currency is missing");
	return currency;
}
