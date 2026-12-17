import {
	MoneyError,
	type MoneyValue,
	moneyToMinor,
	moneyToNumber,
} from "@hawkr/api/proto/money";

export function minorUnits(money: MoneyValue): bigint {
	return moneyToMinor(money);
}

export function minorUnitsOrUndefined(
	money: MoneyValue | undefined,
): bigint | undefined {
	return money === undefined ? undefined : moneyToMinor(money);
}

export function minorUnitsOrZero(money: MoneyValue | undefined): bigint {
	return money === undefined ? BigInt(0) : moneyToMinor(money);
}

export function currencyCodeOf(money: MoneyValue | undefined): string {
	if (money === undefined) throw new MoneyError("amount is missing");
	return money.currencyCode;
}

export function minorNumber(money: MoneyValue | undefined): number {
	if (money === undefined) throw new MoneyError("amount is missing");
	return moneyToNumber(money);
}
