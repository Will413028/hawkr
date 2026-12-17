import type { PreviewRfqPriceResponse } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { minorNumber } from "@/lib/money/minor-units";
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
		buyerRequestedRange: {
			lowerBoundAmount: String(minorNumber(range.lowerBoundAmount)),
			upperBoundAmount: String(minorNumber(range.upperBoundAmount)),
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
): string | null {
	const normalizedLower = lower.trim();
	const normalizedUpper = upper.trim();
	if (!normalizedLower || !normalizedUpper) {
		return "請完整填寫希望下限與上限。";
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedLower)) {
		return "希望下限須為大於 0 的新台幣整數。";
	}
	if (!/^[1-9]\d{0,11}$/.test(normalizedUpper)) {
		return "希望上限須為大於 0 的新台幣整數。";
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
