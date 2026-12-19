import type { PreviewRfqPriceResponse } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { minorNumber } from "@/lib/money/minor-units";
import { buyerCurrencyName } from "./buyer-currency";
import type { ProcurementFailure } from "./errors";

export interface RfqBuyerRequestedRange {
	lowerBoundAmount: string;
	upperBoundAmount: string;

	basisQuantity: string;
	basisUnit: string;
}

export interface RfqQuoteTotalRange {
	lowerBoundAmount: string;
	upperBoundAmount: string;
	quantity: string;
	quantityUnit: string;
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
			basisQuantity: range.basisQuantity > 0 ? String(range.basisQuantity) : "",
			basisUnit: range.basisUnit,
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
): string | null {
	const currency = buyerCurrencyName(currencyCode, locale);
	const normalizedLower = lower.trim();
	const normalizedUpper = upper.trim();
	if (!normalizedLower || !normalizedUpper) {
		return "請完整填寫希望下限與上限。";
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedLower)) {
		return t("rangeLowerInvalid", { currency });
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedUpper)) {
		return t("rangeUpperInvalid", { currency });
	}
	if (BigInt(normalizedLower) > BigInt(normalizedUpper)) {
		return "希望上限不可低於下限。";
	}
	return null;
}

export function hasPriceBasis(preview: RfqPricePreview): boolean {
	const { basisQuantity, basisUnit } = preview.buyerRequestedRange;
	return basisQuantity !== "" && basisUnit !== "";
}
