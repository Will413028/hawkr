import { ACCEPTED_CURRENCIES, BOOKING_DECIMALS } from "./money.gen";

const NANOS_PER_UNIT = 1_000_000_000;

export const DEFAULT_CURRENCY = "TWD";

export type MoneyValue = {
	currencyCode: string;
	units: bigint;
	nanos: number;
};

export class MoneyError extends Error {
	constructor(message: string) {
		super(message);
		this.name = "MoneyError";
	}
}

export function isAcceptedCurrency(currency: string): boolean {
	return ACCEPTED_CURRENCIES.includes(currency);
}

export function currencyDecimals(currency: string): number {
	const decimals = BOOKING_DECIMALS.get(currency);
	if (decimals === undefined) {
		throw new MoneyError(
			`currency ${JSON.stringify(currency)} is not in the platform currency table`,
		);
	}
	return decimals;
}

export function moneyToMinor(money: MoneyValue): bigint {
	const decimals = currencyDecimals(money.currencyCode);
	const { units, nanos } = money;
	if (nanos >= NANOS_PER_UNIT || nanos <= -NANOS_PER_UNIT) {
		throw new MoneyError("nanos must be within (-1e9, 1e9)");
	}
	if ((units < BigInt(0) && nanos > 0) || (units > BigInt(0) && nanos < 0)) {
		throw new MoneyError("units and nanos have different signs");
	}
	const step = NANOS_PER_UNIT / 10 ** decimals;
	if (nanos % step !== 0) {
		throw new MoneyError("nanos are finer than the currency's minor unit");
	}
	return units * BigInt(10 ** decimals) + BigInt(nanos / step);
}

export function moneyToNumber(money: MoneyValue): number {
	const minor = moneyToMinor(money);
	if (
		minor > BigInt(Number.MAX_SAFE_INTEGER) ||
		minor < BigInt(Number.MIN_SAFE_INTEGER)
	) {
		throw new MoneyError("amount does not fit in a safe integer");
	}
	return Number(minor);
}

export function minorToMoney(
	currency: string,
	minor: bigint | number,
): MoneyValue {
	const decimals = currencyDecimals(currency);
	const value = typeof minor === "number" ? BigInt(minor) : minor;
	const scale = BigInt(10 ** decimals);
	return {
		currencyCode: currency,
		units: value / scale,
		nanos: Number(value % scale) * (NANOS_PER_UNIT / 10 ** decimals),
	};
}

const CURRENCY_PREFIX: Record<string, string> = { TWD: "NT$", USD: "US$" };

export function formatMoney(money: MoneyValue): string {
	const minor = moneyToMinor(money);
	const decimals = currencyDecimals(money.currencyCode);
	const scale = BigInt(10) ** BigInt(decimals);
	const negative = minor < BigInt(0);
	const abs = negative ? -minor : minor;
	const whole = (abs / scale).toLocaleString("en-US");
	const fraction =
		decimals === 0
			? ""
			: `.${(abs % scale).toString().padStart(decimals, "0")}`;
	const prefix = CURRENCY_PREFIX[money.currencyCode] ?? money.currencyCode;
	return `${prefix} ${negative ? "-" : ""}${whole}${fraction}`;
}
