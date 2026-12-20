import {
	currencyDecimals,
	MoneyError,
	type MoneyValue,
	minorToMoney,
	moneyToMinor,
	moneyToNumber,
} from "@hawkr/api/proto/money";

function wholeUnits(money: MoneyValue): MoneyValue {
	if (currencyDecimals(money.currencyCode) !== 0) {
		throw new MoneyError(
			`currency ${JSON.stringify(money.currencyCode)} cannot be shown as whole units`,
		);
	}
	return money;
}

export function isWholeUnitCurrency(currency: string): boolean {
	try {
		return currencyDecimals(currency) === 0;
	} catch {
		return false;
	}
}

export function minorToWholeMoney(
	currency: string,
	minor: bigint | number,
): MoneyValue {
	return wholeUnits(minorToMoney(currency, minor));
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
