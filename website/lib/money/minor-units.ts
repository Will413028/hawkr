import {
	DEFAULT_CURRENCY,
	MoneyError,
	type MoneyValue,
	moneyToMinor,
	moneyToNumber,
} from "@hawkr/api/proto/money";

function wholeUnits(money: MoneyValue): MoneyValue {
	if (money.currencyCode !== DEFAULT_CURRENCY) {
		throw new MoneyError(
			`currency ${JSON.stringify(money.currencyCode)} cannot be shown as whole ${DEFAULT_CURRENCY} units`,
		);
	}
	return money;
}

export function minorUnits(money: MoneyValue): bigint {
	return moneyToMinor(wholeUnits(money));
}

export function minorUnitsOrUndefined(
	money: MoneyValue | undefined,
): bigint | undefined {
	return money === undefined ? undefined : moneyToMinor(wholeUnits(money));
}

export function minorUnitsOrZero(money: MoneyValue | undefined): bigint {
	return money === undefined ? BigInt(0) : moneyToMinor(wholeUnits(money));
}

export function currencyCodeOf(money: MoneyValue | undefined): string {
	if (money === undefined) throw new MoneyError("amount is missing");
	return money.currencyCode;
}

export function minorNumber(money: MoneyValue | undefined): number {
	if (money === undefined) throw new MoneyError("amount is missing");
	return moneyToNumber(wholeUnits(money));
}
