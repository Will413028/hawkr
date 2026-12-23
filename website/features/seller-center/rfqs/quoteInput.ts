import { create, equals, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type SellerQuote,
	SellerQuoteSchema,
	SellerResponseType,
	type SellerResponseVersion,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	currencyDecimals,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import { trimGoSpace } from "@hawkr/api/text/server-text";

export const VALID_DAY_CHOICES = [7, 14, 30, 60, 90] as const;
export const DEFAULT_VALID_DAYS = 14;
export const NOTE_LIMIT = 1000;
const MAX_QUANTITY = 1_000_000;
const MAX_HANDLING_DAYS = 30;
const DAY_MS = 24 * 60 * 60 * 1000;

export interface QuoteFormValues {
	quantity: string;
	goods: string;
	shipping: string;
	handlingDays: string;
	promisedDate: string;
	validDays: number;
	specNote: string;
	deviation: string;
	terms: string;
}

export type QuoteFormError =
	| "quantity"
	| "goods"
	| "shipping"
	| "handlingDays"
	| "promisedDate"
	| "specNote"
	| "deviation"
	| "terms";

export interface QuoteDraft {
	quantity: number;
	goods: bigint;
	shipping: bigint;
	total: bigint;
	handlingDays: number;
	promisedDate: string;
	validDays: number;
	specNote: string;
	deviation: string;
	terms: string;
}

export function parseAmount(text: string, currency: string): bigint | null {
	const decimals = currencyDecimals(currency);
	const match = /^(\d{1,15})(?:\.(\d+))?$/.exec(
		text.trim().replaceAll(",", ""),
	);
	if (!match) return null;
	const [, whole = "", fraction = ""] = match;
	if (fraction.length > decimals) return null;
	return BigInt(whole + fraction.padEnd(decimals, "0"));
}

export function amountText(quote: SellerQuote["goodsAmount"]): string {
	if (!quote) return "";
	const minor = moneyToMinor(quote);
	const decimals = currencyDecimals(quote.currencyCode);
	if (decimals === 0) return minor.toString();
	const digits = minor.toString().padStart(decimals + 1, "0");
	return `${digits.slice(0, -decimals)}.${digits.slice(-decimals)}`;
}

function dateText(date: SellerQuote["promisedDeliveryDate"]): string {
	if (!date) return "";
	const pad = (value: number, length: number) =>
		String(value).padStart(length, "0");
	return `${pad(date.year, 4)}-${pad(date.month, 2)}-${pad(date.day, 2)}`;
}

export function dateParts(text: string) {
	const [year = 0, month = 0, day = 0] = text.split("-").map(Number);
	return { year, month, day };
}

export function initialQuoteForm(
	previous: SellerQuote | undefined,
	requestedQuantity: number | undefined,
): QuoteFormValues {
	if (!previous) {
		return {
			quantity: requestedQuantity ? String(requestedQuantity) : "",
			goods: "",
			shipping: "",
			handlingDays: "",
			promisedDate: "",
			validDays: DEFAULT_VALID_DAYS,
			specNote: "",
			deviation: "",
			terms: "",
		};
	}
	return {
		quantity: String(previous.offeredQuantity),
		goods: amountText(previous.goodsAmount),
		shipping: amountText(previous.shippingAmount),
		handlingDays:
			previous.handlingDays === undefined ? "" : String(previous.handlingDays),
		promisedDate: dateText(previous.promisedDeliveryDate),
		validDays: DEFAULT_VALID_DAYS,
		specNote: previous.specNote,
		deviation: previous.deviationDisclosure,
		terms: previous.termsNote,
	};
}

function integerIn(text: string, min: number, max: number): number | null {
	if (!/^\d+$/.test(text.trim())) return null;
	const value = Number(text.trim());
	return value >= min && value <= max ? value : null;
}

export function readQuoteForm(
	values: QuoteFormValues,
	currency: string,
	today: string,
):
	| { ok: true; draft: QuoteDraft }
	| { ok: false; errors: readonly QuoteFormError[] } {
	const errors: QuoteFormError[] = [];
	const quantity = integerIn(values.quantity, 1, MAX_QUANTITY);
	if (quantity === null) errors.push("quantity");
	const goods = parseAmount(values.goods, currency);
	if (goods === null || goods <= BigInt(0)) errors.push("goods");
	const shipping = parseAmount(values.shipping, currency);
	if (shipping === null) errors.push("shipping");
	const handlingDays = integerIn(values.handlingDays, 1, MAX_HANDLING_DAYS);
	if (handlingDays === null) errors.push("handlingDays");
	if (values.promisedDate && values.promisedDate < today) {
		errors.push("promisedDate");
	}
	for (const field of ["specNote", "deviation", "terms"] as const) {
		if ([...values[field]].length > NOTE_LIMIT) errors.push(field);
	}
	if (
		errors.length > 0 ||
		quantity === null ||
		goods === null ||
		shipping === null ||
		handlingDays === null
	) {
		return { ok: false, errors };
	}
	return {
		ok: true,
		draft: {
			quantity,
			goods,
			shipping,
			total: goods + shipping,
			handlingDays,
			promisedDate: values.promisedDate,
			validDays: values.validDays,
			specNote: values.specNote,
			deviation: values.deviation,
			terms: values.terms,
		},
	};
}

export function quoteOfDraft(
	draft: QuoteDraft,
	currency: string,
	previous: SellerQuote | undefined,
) {
	return {
		responseType: previous?.responseType || SellerResponseType.MANUAL_QUOTE,
		specNote: draft.specNote,
		offeredQuantity: draft.quantity,
		goodsAmount: minorToMoney(currency, draft.goods),
		shippingAmount: minorToMoney(currency, draft.shipping),
		totalAmount: minorToMoney(currency, draft.total),
		handlingDays: draft.handlingDays,
		promisedDeliveryDate: draft.promisedDate
			? dateParts(draft.promisedDate)
			: undefined,
		validDays: draft.validDays,
		termsNote: draft.terms,
		deviationDisclosure: draft.deviation,
	};
}

export function localIsoDate(now: Date): string {
	const pad = (value: number) => String(value).padStart(2, "0");
	return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

export function estimatedValidUntil(now: Date, validDays: number): Date {
	return new Date(now.getTime() + validDays * DAY_MS);
}

export function matchesSubmitted(
	latest: SellerResponseVersion | undefined,
	sent: MessageInitShape<typeof SellerQuoteSchema> | undefined,
): boolean {
	const stored = latest?.quote;
	if (!stored?.validUntilTime || !latest?.submitTime) return false;
	const wanted = create(SellerQuoteSchema, sent);
	const validDays = Math.round(
		(timestampMs(stored.validUntilTime) - timestampMs(latest.submitTime)) /
			DAY_MS,
	);
	return equals(
		SellerQuoteSchema,
		create(SellerQuoteSchema, {
			...wanted,
			specNote: trimGoSpace(wanted.specNote),
			termsNote: trimGoSpace(wanted.termsNote),
			deviationDisclosure: trimGoSpace(wanted.deviationDisclosure),
		}),
		create(SellerQuoteSchema, {
			...stored,
			validDays,
			validUntilTime: undefined,
		}),
	);
}
