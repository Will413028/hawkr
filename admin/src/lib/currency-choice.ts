import { MoneyError } from "@hawkr/api/proto/money";

export function chosenCurrency(
	available: readonly string[],
	picked: string | undefined,
): string | undefined {
	if (picked !== undefined)
		return available.includes(picked) ? picked : undefined;
	return available.length === 1 ? available[0] : undefined;
}

export function requireCurrency(currency: string | undefined): string {
	if (currency === undefined || currency === "") {
		throw new MoneyError("currency is not chosen");
	}
	return currency;
}
