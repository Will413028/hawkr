import {
	type SellerAcceptance,
	type SellerFacingRequestedRange,
	SellerResponseStatus,
	type SellerResponseVersion,
	WriteClosedReason,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	procurementSellerResponseStatus,
	procurementWriteClosedReasonSellerLabel,
} from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export interface RfqStatusInput {
	acceptance: SellerAcceptance | undefined;
	writeClosedReason: WriteClosedReason;
	latestStatus: SellerResponseStatus | undefined;
}

export type RfqStatus =
	| { kind: "won" }
	| { kind: "pending" }
	| { kind: "closed"; reason: WriteClosedReason }
	| { kind: "response"; status: SellerResponseStatus };

export function rfqStatus({
	acceptance,
	writeClosedReason: reason,
	latestStatus,
}: RfqStatusInput): RfqStatus {
	if (acceptance) return { kind: "won" };
	if (
		reason === WriteClosedReason.DECLINED ||
		reason === WriteClosedReason.REQUESTER_DELETED ||
		reason === WriteClosedReason.REQUEST_CLOSED ||
		reason === WriteClosedReason.ACTIVE_ACCEPTANCE
	) {
		return { kind: "closed", reason };
	}
	if (
		latestStatus === SellerResponseStatus.WITHDRAWN ||
		latestStatus === SellerResponseStatus.EXPIRED
	) {
		return { kind: "response", status: latestStatus };
	}
	if (
		reason === WriteClosedReason.DEADLINE_PASSED &&
		latestStatus === undefined
	) {
		return { kind: "closed", reason };
	}
	if (reason === WriteClosedReason.REQUEST_CHANGED) {
		return { kind: "closed", reason };
	}
	if (latestStatus === SellerResponseStatus.ACTIVE) {
		return { kind: "response", status: latestStatus };
	}
	return { kind: "pending" };
}

export function rfqStatusText(
	ut: UiText,
	t: (key: "won" | "pending") => string,
	status: RfqStatus,
): string {
	switch (status.kind) {
		case "won":
			return t("won");
		case "pending":
			return t("pending");
		case "closed":
			return (
				optionalText(
					ut,
					procurementWriteClosedReasonSellerLabel(status.reason),
				) ?? ""
			);
		case "response":
			return (
				optionalText(ut, procurementSellerResponseStatus(status.status)) ?? ""
			);
	}
}

export interface RfqActions {
	quote: "send" | "revise" | "requote" | null;
	withdraw: boolean;
	decline: boolean;
}

const NO_ACTIONS: RfqActions = { quote: null, withdraw: false, decline: false };

export function rfqActions({
	acceptance,
	writeClosedReason: reason,
	latestStatus,
}: RfqStatusInput): RfqActions {
	if (acceptance) return NO_ACTIONS;
	const active = latestStatus === SellerResponseStatus.ACTIVE;
	switch (reason) {
		case WriteClosedReason.UNSPECIFIED:
			if (latestStatus === undefined) {
				return { quote: "send", withdraw: false, decline: true };
			}
			return active
				? { quote: "revise", withdraw: true, decline: true }
				: { quote: "requote", withdraw: false, decline: true };
		case WriteClosedReason.DEADLINE_PASSED:
			return { quote: null, withdraw: active, decline: false };
		case WriteClosedReason.REQUEST_CHANGED:
			return { quote: null, withdraw: active, decline: true };
		default:
			return NO_ACTIONS;
	}
}

export function outsideBudget(
	goodsMinor: bigint,
	quantity: number,
	lowerMinor: bigint,
	upperMinor: bigint,
): boolean {
	if (quantity <= 0) return false;
	const q = BigInt(quantity);
	const one = BigInt(1);
	return (
		goodsMinor / q < lowerMinor ||
		(goodsMinor > BigInt(0) && (goodsMinor - one) / q + one > upperMinor)
	);
}

export function budgetCurrency(
	range: SellerFacingRequestedRange | undefined,
): string | undefined {
	return range?.lowerBoundAmount?.currencyCode || undefined;
}

export function versionNumber(version: string | undefined): bigint {
	return version ? BigInt(version) : BigInt(0);
}

export function isNewerVersion(
	latest: SellerResponseVersion | undefined,
	expected: string,
): boolean {
	return versionNumber(latest?.sellerResponseVersion) > versionNumber(expected);
}
