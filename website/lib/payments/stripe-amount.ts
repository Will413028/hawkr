import type { MoneyValue } from "@hawkr/api/proto/money";

function exponentOf(currency: string): number {
	return (
		new Intl.NumberFormat("en", {
			style: "currency",
			currency,
		}).resolvedOptions().maximumFractionDigits ?? 2
	);
}

export function stripeAmount(money: MoneyValue): number {
	const scale = 10 ** exponentOf(money.currencyCode);
	return Number(money.units) * scale + Math.round((money.nanos * scale) / 1e9);
}
