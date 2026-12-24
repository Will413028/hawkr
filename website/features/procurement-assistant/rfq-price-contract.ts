import type { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import type { PreviewRfqPriceResponse } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { type ErrorRef, errorRef } from "@/lib/errors/coded";
import { minorNumber } from "@/lib/money/minor-units";
import { buyerCurrencyName } from "./buyer-currency";
import type { ProcurementFailure } from "./errors";

export interface RfqBuyerRequestedRange {
	lowerBoundAmount: string;
	upperBoundAmount: string;
}

export interface RfqQuoteTotalRange {
	lowerBoundAmount: string;
	upperBoundAmount: string;
	quantity: string;
	quantityUnit: Unit;
}

export interface RfqPricePreview {
	buyerCurrencyCode: string;
	buyerRequestedRange: RfqBuyerRequestedRange;

	quoteTotalRange: RfqQuoteTotalRange | null;
}

export function pricePreviewFromProto(
	res: PreviewRfqPriceResponse,
): RfqPricePreview | null {
	const range = res.buyerRequestedRange;
	if (!range) return null;
	const total = res.quoteTotalRange;
	return {
		buyerCurrencyCode: res.buyerCurrencyCode,
		buyerRequestedRange: {
			lowerBoundAmount: String(range.lowerBoundAmountMinor),
			upperBoundAmount: String(range.upperBoundAmountMinor),
		},
		quoteTotalRange: total
			? {
					lowerBoundAmount: String(minorNumber(total.lowerBoundAmount)),
					upperBoundAmount: String(minorNumber(total.upperBoundAmount)),
					quantity: String(total.quantity),
					quantityUnit: total.quantityUnit,
				}
			: null,
	};
}

export interface RfqPricePreviewCommand {
	expectedRevisionId: string;
	buyerRequestedRange: {
		lowerBoundAmount: string;
		upperBoundAmount: string;
	};
}

export const BUYER_NOTE_MAX_LENGTH = 200;

export type RfqCommandFailure = ProcurementFailure;

export type RfqCommandResult<T> =
	| { ok: true; data: T }
	| { ok: false; error: RfqCommandFailure };

export function validateBuyerDesiredRange(
	lower: string,
	upper: string,
	currencyCode: string,
	locale: string,
	t: (
		key: "rangeLowerInvalid" | "rangeUpperInvalid",
		values: { currency: string },
	) => string,
	errorText: (ref: ErrorRef) => string,
): string | null {
	const currency = buyerCurrencyName(currencyCode, locale);
	const normalizedLower = lower.trim();
	const normalizedUpper = upper.trim();
	if (!normalizedLower || !normalizedUpper) {
		return errorText(errorRef("procurement.rangeIncomplete"));
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedLower)) {
		return t("rangeLowerInvalid", { currency });
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedUpper)) {
		return t("rangeUpperInvalid", { currency });
	}
	if (BigInt(normalizedLower) > BigInt(normalizedUpper)) {
		return errorText(errorRef("procurement.rangeOrder"));
	}
	return null;
}
