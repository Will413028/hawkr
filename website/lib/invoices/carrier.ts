import {
	INVOICE_CARRIER_TYPE_LABEL,
	InvoiceCarrierType,
	type InvoiceCarrierTypeValue,
} from "@/lib/codemeta/generated";

export const INVOICE_CARRIER_TYPES: readonly InvoiceCarrierTypeValue[] = [
	InvoiceCarrierType.MOBILE_BARCODE,
	InvoiceCarrierType.CITIZEN_CERT,
	InvoiceCarrierType.TAX_ID,
	InvoiceCarrierType.DONATION,
];

export function invoiceCarrierLabel(carrierType: string): string {
	return INVOICE_CARRIER_TYPE_LABEL[carrierType] ?? carrierType;
}

export function isKnownCarrierType(
	carrierType: string,
): carrierType is InvoiceCarrierTypeValue {
	return carrierType in INVOICE_CARRIER_TYPE_LABEL;
}

const MOBILE_BARCODE_RE = /^\/[0-9A-Z+\-.]{7}$/;
const CITIZEN_CERT_RE = /^[A-Z]{2}[0-9]{14}$/;
const DONATION_RE = /^[0-9]{3,7}$/;
const TAX_ID_RE = /^[0-9]{8}$/;

export const BUYER_NAME_MAX_RUNES = 60;

export const CARRIER_VALUE_MAX_LENGTH: Record<string, number> = {
	[InvoiceCarrierType.MOBILE_BARCODE]: 8,
	[InvoiceCarrierType.CITIZEN_CERT]: 16,
	[InvoiceCarrierType.DONATION]: 7,
};

export const TAX_ID_MAX_LENGTH = 8;

export type CarrierShapeError =
	| "mobileBarcode"
	| "citizenCert"
	| "donation"
	| "taxId"
	| "buyerName";

export function validateCarrierValue(
	carrierType: string,
	value: string,
): CarrierShapeError | null {
	switch (carrierType) {
		case InvoiceCarrierType.MOBILE_BARCODE:
			return MOBILE_BARCODE_RE.test(value) ? null : "mobileBarcode";
		case InvoiceCarrierType.CITIZEN_CERT:
			return CITIZEN_CERT_RE.test(value) ? null : "citizenCert";
		case InvoiceCarrierType.DONATION:
			return DONATION_RE.test(value) ? null : "donation";
		case InvoiceCarrierType.TAX_ID:
			return null;
		default:
			return null;
	}
}

export function validateTaxId(taxId: string): CarrierShapeError | null {
	return TAX_ID_RE.test(taxId) ? null : "taxId";
}

export function validateBuyerName(buyerName: string): CarrierShapeError | null {
	const runes = [...buyerName.trim()].length;
	return runes >= 1 && runes <= BUYER_NAME_MAX_RUNES ? null : "buyerName";
}

export function carrierValueIsMasked(carrierType: string): boolean {
	return (
		carrierType !== InvoiceCarrierType.TAX_ID &&
		carrierType !== InvoiceCarrierType.DONATION
	);
}
