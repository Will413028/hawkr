import { timestampDate } from "@bufbuild/protobuf/wkt";
import type {
	BlockedSettlement,
	Payment,
	PaymentMovement,
	PaymentRefund,
	PaymentRefundDuplicate,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import {
	PaymentMovementKind,
	PaymentMovementStatus,
	PaymentRefundStatus,
	PaymentStatus,
	SettlementBlockedReason,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	formatMoney,
	MoneyError,
	type MoneyValue,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import {
	paymentPaymentMovementKind,
	paymentPaymentMovementStatus,
	paymentPaymentRefundStatus,
	paymentPaymentStatus,
	paymentSettlementBlockedReason,
} from "@hawkr/ui-text/keys";
import type { BadgeVariant } from "@/components/UI/StatusBadge";
import { formatDateTime } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { type HandleTarget, handleTarget, waitingText } from "./handle-refund";
import {
	movementResolveTargets,
	paymentResolveTargets,
	type ResolveTarget,
	refundResolveTargets,
} from "./resolve-anomaly";

export const PAYMENT_LIST_PAGE_SIZE = 20;

export interface PaymentFilters {
	status: PaymentStatus;
	orderNo: string;
}

export interface RefundFilters {
	status: PaymentRefundStatus;
	orderNo: string;
	anomalyOnly: boolean;
}

export interface MovementFilters {
	status: PaymentMovementStatus;
	kind: PaymentMovementKind;
	orderNo: string;
}

export interface BlockedFilters {
	reason: SettlementBlockedReason;
	orderNo: string;
}

export const DEFAULT_PAYMENT_FILTERS: PaymentFilters = {
	status: PaymentStatus.ANOMALY,
	orderNo: "",
};
export const DEFAULT_REFUND_FILTERS: RefundFilters = {
	status: PaymentRefundStatus.UNSPECIFIED,
	orderNo: "",
	anomalyOnly: true,
};
export const DEFAULT_MOVEMENT_FILTERS: MovementFilters = {
	status: PaymentMovementStatus.ANOMALY,
	kind: PaymentMovementKind.UNSPECIFIED,
	orderNo: "",
};
export const DEFAULT_BLOCKED_FILTERS: BlockedFilters = {
	reason: SettlementBlockedReason.UNSPECIFIED,
	orderNo: "",
};

function statusOf<E extends number>(status: E): E | undefined {
	return status === 0 ? undefined : status;
}

export function listPaymentsRequest(
	filters: PaymentFilters,
	pageToken: string,
) {
	return {
		status: statusOf(filters.status),
		orderNo: filters.orderNo,
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export function changeRefundFilters(
	filters: RefundFilters,
	patch: Partial<RefundFilters>,
): RefundFilters {
	const next = { ...filters, ...patch };
	if (patch.status) return { ...next, anomalyOnly: false };
	if (patch.anomalyOnly) {
		return { ...next, status: PaymentRefundStatus.UNSPECIFIED };
	}
	return next;
}

export function listPaymentRefundsRequest(
	filters: RefundFilters,
	pageToken: string,
) {
	return {
		status: statusOf(filters.status),
		orderNo: filters.orderNo,
		anomalyOnly: filters.anomalyOnly,
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export function listPaymentMovementsRequest(
	filters: MovementFilters,
	pageToken: string,
) {
	return {
		status: statusOf(filters.status),
		kind: statusOf(filters.kind),
		orderNo: filters.orderNo,
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export function listBlockedSettlementsRequest(
	filters: BlockedFilters,
	pageToken: string,
) {
	return {
		reason: statusOf(filters.reason),
		orderNo: filters.orderNo,
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export const PAYMENT_STATUS_OPTIONS: readonly PaymentStatus[] = [
	PaymentStatus.ANOMALY,
	PaymentStatus.CREATE_FAILED,
	PaymentStatus.CREATING,
	PaymentStatus.AWAITING_PAYMENT,
	PaymentStatus.PROCESSING,
	PaymentStatus.SUCCEEDED,
	PaymentStatus.CANCELED,
];

export const REFUND_STATUS_OPTIONS: readonly PaymentRefundStatus[] = [
	PaymentRefundStatus.ANOMALY,
	PaymentRefundStatus.NEEDS_ACTION,
	PaymentRefundStatus.PENDING,
	PaymentRefundStatus.REFUNDING,
	PaymentRefundStatus.SUCCEEDED,
	PaymentRefundStatus.REFUNDED_EXTERNALLY,
	PaymentRefundStatus.RECOVERED_BY_DISPUTE,
	PaymentRefundStatus.WAIVED,
];

export const MOVEMENT_STATUS_OPTIONS: readonly PaymentMovementStatus[] = [
	PaymentMovementStatus.ANOMALY,
	PaymentMovementStatus.FAILED,
	PaymentMovementStatus.CALLING,
	PaymentMovementStatus.SUCCEEDED,
];

export const MOVEMENT_KIND_OPTIONS: readonly PaymentMovementKind[] = [
	PaymentMovementKind.TRANSFER,
	PaymentMovementKind.REVERSAL,
];

export const BLOCKED_REASON_OPTIONS: readonly SettlementBlockedReason[] = [
	SettlementBlockedReason.PROVIDER_REFUSED,
	SettlementBlockedReason.PLATFORM_BALANCE,
	SettlementBlockedReason.PROVIDER_THROTTLED,
	SettlementBlockedReason.RECONCILE_ERROR,
	SettlementBlockedReason.FACTS_PENDING,
	SettlementBlockedReason.SOURCE_CAPACITY,
];

export function paymentStatusText(status: PaymentStatus): string {
	return staffTextOrUnknown(paymentPaymentStatus(status));
}

export function refundStatusText(status: PaymentRefundStatus): string {
	return staffTextOrUnknown(paymentPaymentRefundStatus(status));
}

export function movementStatusText(status: PaymentMovementStatus): string {
	return staffTextOrUnknown(paymentPaymentMovementStatus(status));
}

export function movementKindText(kind: PaymentMovementKind): string {
	return staffTextOrUnknown(paymentPaymentMovementKind(kind));
}

export function blockedReasonText(reason: SettlementBlockedReason): string {
	return staffTextOrUnknown(paymentSettlementBlockedReason(reason));
}

export function paymentStatusVariant(status: PaymentStatus): BadgeVariant {
	switch (status) {
		case PaymentStatus.SUCCEEDED:
			return "success";
		case PaymentStatus.ANOMALY:
		case PaymentStatus.CREATE_FAILED:
			return "danger";
		case PaymentStatus.CANCELED:
			return "gray";
		default:
			return "warning";
	}
}

export function refundStatusVariant(status: PaymentRefundStatus): BadgeVariant {
	switch (status) {
		case PaymentRefundStatus.SUCCEEDED:
		case PaymentRefundStatus.REFUNDED_EXTERNALLY:
		case PaymentRefundStatus.RECOVERED_BY_DISPUTE:
			return "success";
		case PaymentRefundStatus.ANOMALY:
		case PaymentRefundStatus.NEEDS_ACTION:
			return "danger";
		case PaymentRefundStatus.WAIVED:
			return "gray";
		default:
			return "warning";
	}
}

export function movementStatusVariant(
	status: PaymentMovementStatus,
): BadgeVariant {
	switch (status) {
		case PaymentMovementStatus.SUCCEEDED:
			return "success";
		case PaymentMovementStatus.ANOMALY:
		case PaymentMovementStatus.FAILED:
			return "danger";
		default:
			return "warning";
	}
}

export function amountText(amount: MoneyValue | undefined): string {
	if (amount === undefined) throw new MoneyError("amount is missing");
	return formatMoney(amount);
}

function timeText(ts: Payment["createTime"]): string {
	return ts ? formatDateTime(timestampDate(ts)) : "—";
}

function orDash(value: string): string {
	return value === "" ? "—" : value;
}

export interface PaymentOrderRow {
	orderNo: string;
	storeId: string;
}

export interface PaymentRow {
	id: string;

	resolveTargets: ResolveTarget[];

	orders: PaymentOrderRow[];
	externalPaymentId: string;
	buyerId: string;
	amount: string;
	provider: string;
	status: string;
	statusVariant: BadgeVariant;

	lastError: string;
	failureReason: string;
	createTime: string;
}

export function paymentRow(p: Payment): PaymentRow {
	return {
		id: p.id,
		resolveTargets: paymentResolveTargets(p),
		orders: p.orders.map((o) => ({
			orderNo: orDash(o.orderNo),
			storeId: orDash(o.storeId),
		})),
		externalPaymentId: p.externalPaymentId,
		buyerId: orDash(p.buyerId),
		amount: amountText(p.amount),
		provider: orDash(p.provider),
		status: paymentStatusText(p.status),
		statusVariant: paymentStatusVariant(p.status),
		lastError: p.lastError,
		failureReason: p.failureReason,
		createTime: timeText(p.createTime),
	};
}

export interface RefundRow {
	id: string;

	resolveTargets: ResolveTarget[];
	orderNo: string;
	amount: string;
	auto: string;
	status: string;
	statusVariant: BadgeVariant;
	externalRefundId: string;
	failureReason: string;
	createTime: string;
	handleTarget: HandleTarget | null;
	waiting: string;
}

export function refundRow(
	r: PaymentRefund,
	now: number = Date.now(),
): RefundRow {
	return {
		id: r.id,
		resolveTargets: refundResolveTargets(r),
		orderNo: orDash(r.orderNo),
		amount: amountText(r.amount),
		auto: r.auto ? "自動" : "人工",
		status: refundStatusText(r.status),
		statusVariant: refundStatusVariant(r.status),
		externalRefundId: r.externalRefundId,
		failureReason: r.failureReason,
		createTime: timeText(r.createTime),
		handleTarget: handleTarget(r),
		waiting: waitingText(r, now),
	};
}

export interface DuplicateRow {
	id: string;
	refundId: string;
	orderNo: string;
	amount: string;
	externalRefundId: string;
	foundTime: string;
}

export function duplicateRow(d: PaymentRefundDuplicate): DuplicateRow {
	return {
		id: d.id,
		refundId: d.refundId,
		orderNo: orDash(d.orderNo),
		amount: amountText(d.amount),
		externalRefundId: d.externalRefundId,
		foundTime: timeText(d.foundTime),
	};
}

export function listPaymentRefundDuplicatesRequest(
	orderNo: string,
	pageToken: string,
) {
	return {
		orderNo: orderNo.trim(),
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export interface MovementRow {
	id: string;

	resolveTargets: ResolveTarget[];
	orderNo: string;
	storeId: string;
	kind: string;
	amount: string;
	status: string;
	statusVariant: BadgeVariant;
	externalId: string;
	failureReason: string;
	providerErrorCode: string;
	createTime: string;
}

export function movementRow(m: PaymentMovement): MovementRow {
	return {
		id: m.id,
		resolveTargets: movementResolveTargets(m),
		orderNo: orDash(m.orderNo),
		storeId: orDash(m.storeId),
		kind: movementKindText(m.kind),
		amount: amountText(m.amount),
		status: movementStatusText(m.status),
		statusVariant: movementStatusVariant(m.status),
		externalId: m.externalId,
		failureReason: m.failureReason,
		providerErrorCode: m.providerErrorCode,
		createTime: timeText(m.createTime),
	};
}

export const OUTSTANDING_UNKNOWN_TEXT = "尚未確定";

export function outstandingText(amount: MoneyValue | undefined): string {
	if (amount === undefined) return OUTSTANDING_UNKNOWN_TEXT;
	const minor = moneyToMinor(amount);
	if (minor === BigInt(0)) return formatMoney(amount);
	const shown = formatMoney({
		...amount,
		units: amount.units < BigInt(0) ? -amount.units : amount.units,
		nanos: Math.abs(amount.nanos),
	});
	return minor > BigInt(0) ? `待補 ${shown}` : `待收回 ${shown}`;
}

export interface BlockedRow {
	paymentOrderId: string;
	orderNo: string;
	storeId: string;
	reason: string;
	outstanding: string;
	recordablePayout: BlockedSettlement["outstandingAmount"];
	lastRefused: string;
	blockedTime: string;
}

export function lastRefusedText(m: PaymentMovement | undefined): string {
	if (!m) return "—";
	const parts = [
		movementKindText(m.kind),
		amountText(m.amount),
		orDash(m.providerErrorCode),
		timeText(m.createTime),
	];
	return parts.join("　");
}

export function blockedRow(b: BlockedSettlement): BlockedRow {
	return {
		paymentOrderId: b.paymentOrderId,
		orderNo: orDash(b.orderNo),
		storeId: orDash(b.storeId),
		reason: blockedReasonText(b.reason),
		outstanding: outstandingText(b.outstandingAmount),
		recordablePayout: b.canRecordExternalPayout
			? b.outstandingAmount
			: undefined,
		lastRefused: lastRefusedText(b.lastRefusedMovement),
		blockedTime: timeText(b.blockedTime),
	};
}
