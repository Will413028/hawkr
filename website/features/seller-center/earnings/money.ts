import {
	formatMoney,
	type MoneyValue,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";

export function amountText(money: MoneyValue | undefined): string {
	return money ? formatMoney(money) : "";
}

export function signedAmountText(money: MoneyValue | undefined): string {
	if (!money) return "";
	const minor = moneyToMinor(money);
	if (minor < BigInt(0)) {
		return `−${formatMoney(minorToMoney(money.currencyCode, -minor))}`;
	}
	return minor > BigInt(0) ? `+${formatMoney(money)}` : formatMoney(money);
}

export function deductedAmountText(money: MoneyValue | undefined): string {
	if (!money) return "";
	return signedAmountText(
		minorToMoney(money.currencyCode, -moneyToMinor(money)),
	);
}

export function isPositive(money: MoneyValue | undefined): boolean {
	return money !== undefined && moneyToMinor(money) > BigInt(0);
}

export function isNegative(money: MoneyValue | undefined): boolean {
	return money !== undefined && moneyToMinor(money) < BigInt(0);
}
