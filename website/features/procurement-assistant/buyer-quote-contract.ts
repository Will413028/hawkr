import {
	type AcceptSellerQuoteResponse,
	QuoteAcceptability as ProtoAcceptability,
	OrderProvisioningState as ProtoOrderState,
	type BuyerFacingSellerResponse as ProtoSellerResponse,
	TaxInclusionBasis as ProtoTaxBasis,
	SellerResponseStatus,
	SellerResponseType,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	commonUnknown,
	procurementQuoteAcceptability,
} from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import { currencyCodeOf, minorNumber } from "@/lib/money/minor-units";
import type { ProcurementFailure } from "./errors";
import { timestampIso } from "./proto-map";

export function formatTwdAmount(value: string): string {
	const [integer, fraction] = value.split(".");
	if (!/^\d+$/.test(integer ?? "")) return value;
	const grouped = new Intl.NumberFormat("zh-TW").format(BigInt(integer));
	return `NT$${grouped}${fraction ? `.${fraction}` : ""}`;
}

export type SellerQuoteResponseType =
	| "MANUAL_QUOTE"
	| "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE";

export const SELLER_QUOTE_RESPONSE_TYPE_LABEL: Record<
	SellerQuoteResponseType,
	string
> = {
	MANUAL_QUOTE: "自行報價",
	ACCEPT_NON_PRICE_TERMS_WITH_QUOTE: "接受非價格條件並報價",
};

export type TaxInclusionBasis = "TAX_INCLUDED" | "TAX_EXCLUDED";

export const TAX_INCLUSION_BASIS_LABEL: Record<TaxInclusionBasis, string> = {
	TAX_INCLUDED: "總額已含稅",
	TAX_EXCLUDED: "總額未含稅",
};

export type QuoteAcceptability =
	| "ACCEPTABLE"
	| "EXPIRED"
	| "WITHDRAWN"
	| "SUPERSEDED"
	| "INELIGIBLE"
	| "REQUEST_CHANGED";

export function isAcceptableQuote(acceptability: string): boolean {
	return acceptability === "ACCEPTABLE";
}

export function quoteAcceptabilityLabel(
	ut: UiText,
	acceptability: QuoteAcceptability,
): string {
	return (
		optionalText(
			ut,
			procurementQuoteAcceptability(ProtoAcceptability[acceptability]),
		) ?? ut(commonUnknown())
	);
}

export interface SellerIdentityView {
	displayName: string;
	partyType: string;
	storeCode: string;
}

export interface SellerQuotePayload {
	responseType: SellerQuoteResponseType;

	specNote: string;
	unitBasis: { quantity: string; unit: string };
	offeredQuantity: string;
	offeredQuantityUnit: string;

	conversionBasis: string;
	currency: string;
	goodsAmount: string;
	shippingAmount: string;
	taxAmount: string;
	taxInclusionBasis: TaxInclusionBasis;

	totalAmount: string;

	handlingDays: string;

	promisedDeliveryAt: string;

	validUntil: string;
	termsNote: string;
	deviationDisclosure: string;
}

export interface BuyerFacingSellerResponse {
	sellerResponseId: string;
	sellerResponseVersion: string;
	status: string;
	payloadHash: string;
	submittedAt: string;
	seller: SellerIdentityView;
	quote: SellerQuotePayload;

	outsideBuyerRequestedRange: boolean;
	shortlisted: boolean;
	acceptability: QuoteAcceptability;
}

const ACCEPTABILITY_CODE: Partial<
	Record<ProtoAcceptability, QuoteAcceptability>
> = {
	[ProtoAcceptability.ACCEPTABLE]: "ACCEPTABLE",
	[ProtoAcceptability.EXPIRED]: "EXPIRED",
	[ProtoAcceptability.WITHDRAWN]: "WITHDRAWN",
	[ProtoAcceptability.SUPERSEDED]: "SUPERSEDED",
	[ProtoAcceptability.INELIGIBLE]: "INELIGIBLE",
	[ProtoAcceptability.REQUEST_CHANGED]: "REQUEST_CHANGED",
};

function acceptabilityCode(value: ProtoAcceptability): QuoteAcceptability {
	return ACCEPTABILITY_CODE[value] ?? "INELIGIBLE";
}

export function sellerResponseFromProto(
	response: ProtoSellerResponse,
	closedStoreName: string,
): BuyerFacingSellerResponse | null {
	const quote = response.quote;
	if (!quote) return null;
	const store = response.store;
	return {
		sellerResponseId: response.sellerResponseId,
		sellerResponseVersion: response.sellerResponseVersion,
		status: SellerResponseStatus[response.status] ?? "",
		payloadHash: response.payloadHash,
		submittedAt: timestampIso(response.submitTime),
		seller: {
			displayName: store?.name?.trim() || closedStoreName,
			partyType: "PLATFORM_STORE",
			storeCode: store?.storeCode ?? "",
		},
		quote: {
			responseType:
				quote.responseType ===
				SellerResponseType.ACCEPT_NON_PRICE_TERMS_WITH_QUOTE
					? "ACCEPT_NON_PRICE_TERMS_WITH_QUOTE"
					: "MANUAL_QUOTE",
			specNote: quote.specNote,
			unitBasis: {
				quantity: quote.unitBasis?.quantity ?? "",
				unit: quote.unitBasis?.unit ?? "",
			},
			offeredQuantity: quote.offeredQuantity,
			offeredQuantityUnit: quote.offeredQuantityUnit,
			conversionBasis: quote.conversionBasis,
			currency: currencyCodeOf(quote.totalAmount),
			goodsAmount: String(minorNumber(quote.goodsAmount)),
			shippingAmount: String(minorNumber(quote.shippingAmount)),
			taxAmount: String(minorNumber(quote.taxAmount)),
			taxInclusionBasis:
				quote.taxInclusionBasis === ProtoTaxBasis.TAX_INCLUDED
					? "TAX_INCLUDED"
					: "TAX_EXCLUDED",
			totalAmount: String(minorNumber(quote.totalAmount)),
			handlingDays:
				quote.handlingDays === undefined ? "" : String(quote.handlingDays),
			promisedDeliveryAt: timestampIso(quote.promisedDeliveryTime),
			validUntil: timestampIso(quote.validUntilTime),
			termsNote: quote.termsNote,
			deviationDisclosure: quote.deviationDisclosure,
		},
		outsideBuyerRequestedRange: response.outsideBuyerRequestedRange,
		shortlisted: response.shortlisted,
		acceptability: acceptabilityCode(response.acceptability),
	};
}

export interface QuoteShortlistTarget {
	sellerResponseId: string;
	sellerResponseVersion: string;
}

export interface BuyerQuoteAcceptanceCommand {
	clientRequestId: string;
	sellerResponseId: string;
	expectedSellerResponseVersion: string;

	expectedSellerFacingHash: string;
}

export type OrderProvisioningState =
	| "CREATING_ORDER"
	| "ORDER_CREATED"
	| "ORDER_FAILED";

export interface BuyerQuoteAcceptanceResponse {
	buyerAcceptanceId: string;
	sellerResponseId: string;
	sellerResponseVersion: string;

	acceptedDealPrice: string;
	currency: string;
	acceptedAt: string;
	orderProvisioningState: OrderProvisioningState;

	orderNo: string;

	paymentDeadline: string;
	replayed: boolean;
}

export function acceptanceFromProto(
	res: AcceptSellerQuoteResponse,
): BuyerQuoteAcceptanceResponse {
	return {
		buyerAcceptanceId: res.buyerAcceptanceId,
		sellerResponseId: res.sellerResponseId,
		sellerResponseVersion: res.sellerResponseVersion,
		acceptedDealPrice: String(minorNumber(res.acceptedDealPrice)),
		currency: currencyCodeOf(res.acceptedDealPrice),
		acceptedAt: timestampIso(res.acceptTime),
		orderProvisioningState:
			res.orderProvisioningState === ProtoOrderState.ORDER_CREATED
				? "ORDER_CREATED"
				: res.orderProvisioningState === ProtoOrderState.ORDER_FAILED
					? "ORDER_FAILED"
					: "CREATING_ORDER",
		orderNo: res.orderNo,
		paymentDeadline: timestampIso(res.paymentDeadline),
		replayed: res.replayed,
	};
}

export const QUOTE_ACCEPTED_HEADLINE =
	"已接受這個報價版本，成交價格已凍結，尚未付款";

export type BuyerQuoteFailure = ProcurementFailure;

export type BuyerQuoteResult<T> =
	| { ok: true; data: T }
	| { ok: false; error: BuyerQuoteFailure };

export function hasComparableUnitBasis(
	responses: readonly BuyerFacingSellerResponse[],
): boolean {
	const bases = new Set(
		responses.map(
			(response) =>
				`${response.quote.unitBasis.quantity} ${response.quote.unitBasis.unit} ${response.quote.offeredQuantityUnit} ${response.quote.conversionBasis}`,
		),
	);
	return bases.size <= 1;
}

export function shortVersionLabel(
	response: Pick<BuyerFacingSellerResponse, "sellerResponseVersion">,
): string {
	return `版本 ${response.sellerResponseVersion.slice(-6)}`;
}
