import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type PaymentDispute,
	PaymentDisputeAction,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { PaymentDisputeStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { paymentPaymentDisputeStatus } from "@hawkr/ui-text/keys";
import type { BadgeVariant } from "@/components/UI/StatusBadge";
import { formatDateTime } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { textProblem } from "./handle-refund";
import { PAYMENT_LIST_PAGE_SIZE } from "./payment-lists";

export interface DisputeFilters {
	orderNo: string;
	needsAssignmentOnly: boolean;
	disputeId: string;
}

export const DISPUTE_TEXT = {
	reasonLabel: "理由",
	orderLegend: "訂單",
	orderProblem: "請選擇訂單。",
	needsAssignment: "待指定",
	absorbed: "平台承擔",
	debitBlocked: "扣款金額讀不出來，款項暫停",
	needsAssignmentOnly: "只看待指定",
	empty: "目前沒有銀行爭議。",
	confirm: "確認處理",
	submitting: "正在處理",
	cancel: "返回",
	success: "已更新爭議。",
	failed: "處理失敗，爭議沒有變動；請確認網路狀態後再試一次。",
} as const;

export const DISPUTE_ACTIONS: readonly {
	action: PaymentDisputeAction;
	title: string;
}[] = [
	{ action: PaymentDisputeAction.ASSIGN, title: "指定訂單" },
	{ action: PaymentDisputeAction.ABSORB, title: "改由平台承擔" },
	{ action: PaymentDisputeAction.CHARGE_SELLER, title: "改回向賣家收" },
];

export function listPaymentDisputesRequest(
	filters: DisputeFilters,
	pageToken: string,
) {
	return {
		orderNo: filters.orderNo,
		needsAssignmentOnly: filters.needsAssignmentOnly,
		disputeId: filters.disputeId,
		pageSize: PAYMENT_LIST_PAGE_SIZE,
		pageToken,
	};
}

export function disputeStatusText(status: PaymentDisputeStatus): string {
	return staffTextOrUnknown(paymentPaymentDisputeStatus(status));
}

export function disputeStatusVariant(
	status: PaymentDisputeStatus,
): BadgeVariant {
	switch (status) {
		case PaymentDisputeStatus.WON:
			return "success";
		case PaymentDisputeStatus.LOST:
			return "danger";
		case PaymentDisputeStatus.CLOSED:
			return "gray";
		default:
			return "warning";
	}
}

export interface DisputeOrderChoice {
	paymentOrderId: string;
	orderNo: string;
}

export interface DisputeTarget {
	disputeId: string;
	externalDisputeId: string;
	choices: DisputeOrderChoice[];
}

export interface DisputeRow {
	id: string;
	externalDisputeId: string;
	orderNos: string[];
	amount: string;
	debited: string;
	status: string;
	statusVariant: BadgeVariant;
	chargedTo: string[];
	openTime: string;
	actions: { action: PaymentDisputeAction; title: string }[];
	target: DisputeTarget;
}

function chargedTo(d: PaymentDispute): string[] {
	if (d.status === PaymentDisputeStatus.CLOSED) return ["—"];
	if (d.needsAssignment) return [DISPUTE_TEXT.needsAssignment];
	if (d.platformAbsorbed) return [DISPUTE_TEXT.absorbed];
	const lines = d.orders.flatMap((o) =>
		o.deduction ? [`${o.orderNo} ${formatMoney(o.deduction)}`] : [],
	);
	return lines.length > 0 ? lines : ["—"];
}

export function disputeRow(d: PaymentDispute): DisputeRow {
	const allocated = d.orders.filter((o) => o.allocated);
	const current = allocated.length === 1 ? allocated[0].paymentOrderId : "";
	return {
		id: d.id,
		externalDisputeId: d.externalDisputeId,
		orderNos: d.orders.map((o) => o.orderNo),
		amount: d.amount ? formatMoney(d.amount) : "—",
		debited: d.debitBlocked
			? DISPUTE_TEXT.debitBlocked
			: d.debitedAmount
				? formatMoney(d.debitedAmount)
				: "—",
		status: disputeStatusText(d.status),
		statusVariant: disputeStatusVariant(d.status),
		chargedTo: chargedTo(d),
		openTime: d.openTime ? formatDateTime(timestampDate(d.openTime)) : "—",
		actions: DISPUTE_ACTIONS.filter((a) =>
			d.availableActions.includes(a.action),
		),
		target: {
			disputeId: d.id,
			externalDisputeId: d.externalDisputeId,
			choices: d.orders
				.filter((o) => o.paymentOrderId !== current)
				.map((o) => ({
					paymentOrderId: o.paymentOrderId,
					orderNo: o.orderNo,
				})),
		},
	};
}

export function disputeProblem(
	action: PaymentDisputeAction,
	paymentOrderId: string,
	reason: string,
): string | null {
	if (action === PaymentDisputeAction.ASSIGN && paymentOrderId === "") {
		return DISPUTE_TEXT.orderProblem;
	}
	return textProblem(reason, DISPUTE_TEXT.reasonLabel);
}

export function assignDisputeRequest(
	disputeId: string,
	paymentOrderId: string,
	reason: string,
) {
	return { disputeId, paymentOrderId, reason: trimGoSpace(reason) };
}

export function absorbDisputeRequest(
	disputeId: string,
	action: PaymentDisputeAction,
	reason: string,
) {
	return {
		disputeId,
		platformAbsorbed: action === PaymentDisputeAction.ABSORB,
		reason: trimGoSpace(reason),
	};
}
