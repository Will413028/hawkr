import {
	type ReviewQueueItem,
	ReviewQueueItemKind,
} from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { PaymentRefundStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { amountText, refundStatusText } from "../anomalies/payment-lists";

export const QUEUE_KIND_TEXT: Record<
	Exclude<ReviewQueueItemKind, ReviewQueueItemKind.UNSPECIFIED>,
	string
> = {
	[ReviewQueueItemKind.REPORT_TRIAGE]: "分案通報",
	[ReviewQueueItemKind.CASE_DECISION]: "決定案件",
	[ReviewQueueItemKind.CASE_INQUIRY_OVERDUE]: "跟進逾期的詢問",
	[ReviewQueueItemKind.AUTHORITY_ORDER]: "處理主管機關來函",
	[ReviewQueueItemKind.AUTHORITY_TARGET_NOTICE]: "確認是否告知被指名者",
	[ReviewQueueItemKind.MEASURE_APPEAL]: "裁定申覆",
	[ReviewQueueItemKind.MEASURE_LIFT_REQUEST]: "裁定解除請求",
	[ReviewQueueItemKind.MEASURE_REVIEW]: "複審停權",
	[ReviewQueueItemKind.KYC_APPLICATION]: "審核商家認證",
	[ReviewQueueItemKind.PAYMENT_ACCOUNT_CREATE_FAILED]: "重試建立收款帳戶",
	[ReviewQueueItemKind.SHARED_BANK_ACCOUNT]: "共用銀行帳號",
	[ReviewQueueItemKind.PAYMENT_ACCOUNT_PURGE_STUCK]: "處理無法關閉的收款帳戶",
	[ReviewQueueItemKind.MODERATION_CASE]: "決定社群檢舉案件",
	[ReviewQueueItemKind.CONTENT_MATCH]: "審核疑似重刊內容",
	[ReviewQueueItemKind.PAYMENT_REFUND_NEEDS_ACTION]: refundStatusText(
		PaymentRefundStatus.NEEDS_ACTION,
	),
	[ReviewQueueItemKind.PAYMENT_REFUND_DUPLICATE]: "重複退款",
	[ReviewQueueItemKind.PAYMENT_DISPUTE_NEEDS_ASSIGNMENT]:
		"指定銀行爭議由哪張訂單負擔",
	[ReviewQueueItemKind.PAYMENT_DISPUTE_DEBIT_UNREADABLE]:
		"核對銀行爭議的扣款金額",
	[ReviewQueueItemKind.PAYMENT_EARNINGS_MISMATCH]: "收入明細不一致",
};

export const QUEUE_KIND_OPTIONS: readonly ReviewQueueItemKind[] = (
	Object.keys(QUEUE_KIND_TEXT) as unknown as string[]
).map((key) => Number(key) as ReviewQueueItemKind);

export function queueKindText(kind: ReviewQueueItemKind): string | undefined {
	return (QUEUE_KIND_TEXT as Record<number, string | undefined>)[kind];
}

export function queueItemDescription(
	item: ReviewQueueItem,
): string | undefined {
	if (item.subject.case !== "paymentEarningsMismatch") return undefined;
	const { recordedAmount, expectedAmount } = item.subject.value;
	if (!recordedAmount || !expectedAmount) return undefined;
	return `這張訂單的收入明細合計是 ${amountText(recordedAmount)}，應得金額是 ${amountText(expectedAmount)}。款項轉帳不受影響，請工程人員查明原因。`;
}

export function queueStoreText(item: ReviewQueueItem): string {
	if (item.storeName) return item.storeName;
	if (item.storeId) return `店家 ${item.storeId}`;
	const subject = item.subject;
	if (subject.case === "authorityTarget" && subject.value.accountId) {
		return `帳號 ${subject.value.accountId}`;
	}
	return "-";
}

export function itemHref(item: ReviewQueueItem): string | undefined {
	const subject = item.subject;
	switch (subject.case) {
		case "reportId":
			return `/admin/violation-reports/${subject.value}`;
		case "caseId":
			return `/admin/violation-reports/cases/${subject.value}`;
		case "caseInquiry":
			return `/admin/violation-reports/cases/${subject.value.caseId}#inquiry-${subject.value.inquiryId}`;
		case "authorityOrderId":
			return `/admin/authority-orders/${subject.value}`;
		case "authorityTarget":
			return `/admin/authority-orders/${subject.value.orderId}#target-${subject.value.position}`;
		case "measureRequest":
			return `/admin/measures/${subject.value.measureId}`;
		case "measureId":
			return `/admin/measures/${subject.value}`;
		case "kycApplication":
			return `/admin/merchants/${subject.value.storeId}#kyc`;
		case "paymentAccount":
			return `/admin/merchants/${subject.value.storeId}#payment-account`;
		case "sharedBankAccount":
			return `/admin/measures/${subject.value.measureId}#linked-account-${subject.value.accountId}`;
		case "moderationCaseId":
			return `/admin/moderation/cases/${subject.value}`;
		case "matchReviewId":
			return `/admin/match-reviews/${subject.value}`;
		case "paymentRefund":
			return `/admin/anomalies?tab=refunds&order_no=${encodeURIComponent(subject.value.orderNo)}`;
		case "paymentRefundDuplicate":
			return `/admin/anomalies?tab=refunds&order_no=${encodeURIComponent(subject.value.orderNo)}&list=duplicates`;
		case "paymentEarningsMismatch":
			return `/admin/transactions/${encodeURIComponent(subject.value.orderNo)}`;
		case "paymentDispute":
			return `/admin/anomalies?tab=disputes&order_no=${encodeURIComponent(subject.value.orderNo)}&dispute_id=${encodeURIComponent(subject.value.disputeId)}`;
		default:
			return undefined;
	}
}
