import { type Timestamp, timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type AfterSale,
	type AfterSaleSummary,
	type BuyerOrder,
	NotReceivedReportStatus,
	type OrderRefund,
	OrderRefundState,
	OrderStatus,
	ReturnReason,
	ReturnRequestStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { type MoneyValue, moneyToMinor } from "@hawkr/api/proto/money";

export const AFTER_SALE_PHOTO_LIMIT = 3;
const REQUEST_LIMIT_PER_TYPE = 2;
const DAY_MS = 24 * 60 * 60 * 1000;

const REFUND_ATTENTION: readonly OrderRefundState[] = [
	OrderRefundState.NOT_COMPLETED,
	OrderRefundState.IN_PROGRESS,
	OrderRefundState.REFUNDED,
];

export function primaryRefund(
	refunds: readonly OrderRefund[],
): OrderRefund | undefined {
	for (const state of REFUND_ATTENTION) {
		const found = refunds.find((refund) => refund.state === state);
		if (found) return found;
	}
	return refunds[0];
}

function minor(money: MoneyValue | undefined): bigint {
	return money ? moneyToMinor(money) : BigInt(0);
}

export function refundedMinor(refunds: readonly OrderRefund[]): bigint {
	return refunds
		.filter((refund) => refund.state !== OrderRefundState.REVOKED)
		.reduce((sum, refund) => sum + minor(refund.amount), BigInt(0));
}

export function refundableMinor(
	payable: MoneyValue | undefined,
	refunds: readonly OrderRefund[],
): bigint {
	const left = minor(payable) - refundedMinor(refunds);
	return left > BigInt(0) ? left : BigInt(0);
}

export function refundsNotFromSeller(
	refunds: readonly OrderRefund[],
	sellerRefunds: readonly { refund?: OrderRefund }[],
): OrderRefund[] {
	const rest = [...refunds];
	for (const { refund } of sellerRefunds) {
		if (!refund) continue;
		const index = rest.findIndex(
			(candidate) =>
				candidate.state === refund.state &&
				minor(candidate.amount) === minor(refund.amount),
		);
		if (index >= 0) rest.splice(index, 1);
	}
	return rest;
}

export function isFullyRefunded(
	payable: MoneyValue | undefined,
	refunds: readonly OrderRefund[],
): boolean {
	return refunds.length > 0 && refundedMinor(refunds) >= minor(payable);
}

export function sellerMayRefund(
	order: {
		status: OrderStatus;
		amounts?: { payableAmount?: MoneyValue };
		refunds: readonly OrderRefund[];
		afterSales: readonly AfterSale[];
	},
	{ canHandle }: { canHandle: boolean },
): boolean {
	return (
		canHandle &&
		order.status === OrderStatus.SHIPPED &&
		openAfterSale(order.afterSales) === undefined &&
		refundableMinor(order.amounts?.payableAmount, order.refunds) > BigInt(0)
	);
}

export function minimumReturnRefundMinor(refundable: bigint): bigint {
	return refundable - refundable / BigInt(2);
}

type OpenCandidate = AfterSale | AfterSaleSummary;

export function returnStatusOf(
	entry: OpenCandidate,
): ReturnRequestStatus | undefined {
	if ("detail" in entry) {
		return entry.detail.case === "returnRequest"
			? entry.detail.value.status
			: undefined;
	}
	return entry.status.case === "returnStatus" ? entry.status.value : undefined;
}

export function notReceivedStatusOf(
	entry: OpenCandidate,
): NotReceivedReportStatus | undefined {
	if ("detail" in entry) {
		return entry.detail.case === "notReceivedReport"
			? entry.detail.value.status
			: undefined;
	}
	return entry.status.case === "notReceivedStatus"
		? entry.status.value
		: undefined;
}

export function isOpenAfterSale(entry: OpenCandidate): boolean {
	const returned = returnStatusOf(entry);
	return (
		returned === ReturnRequestStatus.REQUESTED ||
		returned === ReturnRequestStatus.APPROVED ||
		returned === ReturnRequestStatus.SHIPPED_BACK ||
		notReceivedStatusOf(entry) === NotReceivedReportStatus.REPORTED
	);
}

export function awaitsSellerReply(entry: OpenCandidate): boolean {
	return (
		returnStatusOf(entry) === ReturnRequestStatus.REQUESTED ||
		notReceivedStatusOf(entry) === NotReceivedReportStatus.REPORTED
	);
}

export function openAfterSale(
	entries: readonly AfterSale[],
): AfterSale | undefined {
	return entries.find(isOpenAfterSale);
}

export function latestAfterSale(
	entries: readonly AfterSale[],
): AfterSale | undefined {
	return (
		openAfterSale(entries) ??
		[...entries].sort(
			(a, b) => timeMs(b.createdAt, 0) - timeMs(a.createdAt, 0),
		)[0]
	);
}

function timeMs(time: Timestamp | undefined, fallback: number): number {
	return time ? timestampMs(time) : fallback;
}

export function isBefore(due: Timestamp | undefined, now: number): boolean {
	return due !== undefined && now < timestampMs(due);
}

export function daysLeft(due: Timestamp | undefined, now: number): number {
	return Math.max(0, Math.ceil((timeMs(due, now) - now) / DAY_MS));
}

export type AfterSaleEligibility = "ok" | "open" | "closed" | "not_allowed";

type EligibilityOrder = Pick<
	BuyerOrder,
	"status" | "amounts" | "refunds" | "afterSales" | "timeline"
>;

function baseEligibility(order: EligibilityOrder): AfterSaleEligibility {
	if (openAfterSale(order.afterSales)) return "open";
	if (order.status === OrderStatus.COMPLETED) return "closed";
	const payable = order.amounts?.payableAmount;
	if (
		order.status !== OrderStatus.SHIPPED ||
		minor(payable) <= BigInt(0) ||
		isFullyRefunded(payable, order.refunds) ||
		order.afterSales.some(
			(entry) => returnStatusOf(entry) === ReturnRequestStatus.RECEIVED,
		)
	) {
		return "not_allowed";
	}
	return "ok";
}

export function returnEligibility(
	order: EligibilityOrder,
): AfterSaleEligibility {
	const base = baseEligibility(order);
	if (base !== "ok") return base;
	const used = order.afterSales.filter(
		(entry) => entry.detail.case === "returnRequest",
	).length;
	return used < REQUEST_LIMIT_PER_TYPE ? "ok" : "not_allowed";
}

export function notReceivedEligibility(
	order: EligibilityOrder,
): AfterSaleEligibility {
	const base = baseEligibility(order);
	if (base !== "ok") return base;
	if (order.timeline?.receiptConfirmedAt) return "not_allowed";
	const used = order.afterSales.filter(
		(entry) => entry.detail.case === "notReceivedReport",
	).length;
	return used < REQUEST_LIMIT_PER_TYPE ? "ok" : "not_allowed";
}

export interface BuyerActions {
	withdraw: boolean;
	shipBack: boolean;
}

export function buyerActions(entry: AfterSale, now: number): BuyerActions {
	const detail = entry.detail;
	const withdraw =
		(detail.case === "returnRequest" &&
			detail.value.status === ReturnRequestStatus.REQUESTED &&
			isBefore(detail.value.respondDueAt, now)) ||
		(detail.case === "notReceivedReport" &&
			detail.value.status === NotReceivedReportStatus.REPORTED &&
			isBefore(detail.value.respondDueAt, now));
	const shipBack =
		detail.case === "returnRequest" &&
		detail.value.status === ReturnRequestStatus.APPROVED &&
		isBefore(detail.value.shipBackDueAt, now);
	return { withdraw, shipBack };
}

export function sellerMayReject(reason: ReturnReason): boolean {
	return (
		reason === ReturnReason.CHANGE_OF_MIND || reason === ReturnReason.OTHER
	);
}

export interface SellerActions {
	approveReturn: boolean;
	refundWithoutReturn: boolean;
	rejectReturn: boolean;
	confirmReceipt: boolean;
	extendConfirmation: boolean;
	approveNotReceived: boolean;
	rejectNotReceived: boolean;
}

const NO_SELLER_ACTIONS: SellerActions = {
	approveReturn: false,
	refundWithoutReturn: false,
	rejectReturn: false,
	confirmReceipt: false,
	extendConfirmation: false,
	approveNotReceived: false,
	rejectNotReceived: false,
};

export function sellerActions(
	entry: AfterSale,
	{ canHandle, now }: { canHandle: boolean; now: number },
): SellerActions {
	if (!canHandle) return NO_SELLER_ACTIONS;
	const detail = entry.detail;
	if (detail.case === "returnRequest") {
		const request = detail.value;
		if (
			request.status === ReturnRequestStatus.REQUESTED &&
			isBefore(request.respondDueAt, now)
		) {
			return {
				...NO_SELLER_ACTIONS,
				approveReturn: true,
				refundWithoutReturn: true,
				rejectReturn: sellerMayReject(request.reason),
			};
		}
		if (
			request.status === ReturnRequestStatus.SHIPPED_BACK &&
			isBefore(request.confirmDueAt, now)
		) {
			return {
				...NO_SELLER_ACTIONS,
				confirmReceipt: true,
				extendConfirmation: request.confirmExtendedAt === undefined,
			};
		}
	}
	if (
		detail.case === "notReceivedReport" &&
		detail.value.status === NotReceivedReportStatus.REPORTED &&
		isBefore(detail.value.respondDueAt, now)
	) {
		return {
			...NO_SELLER_ACTIONS,
			approveNotReceived: true,
			rejectNotReceived: true,
		};
	}
	return NO_SELLER_ACTIONS;
}
