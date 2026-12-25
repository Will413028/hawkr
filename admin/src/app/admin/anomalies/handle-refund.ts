import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type PaymentRefund,
	PaymentRefundAction,
	PaymentRefundDuplicateResolution,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { NOTE_MAX_RUNES } from "./resolve-anomaly";

export interface HandleTarget {
	refundId: string;
	actions: PaymentRefundAction[];
	retryRequiresConfirmation: boolean;
	hasOpenDispute: boolean;
}

export type RefundChoice = "retry" | "external" | "dispute" | "waive";

export const HANDLE_TEXT = {
	button: "處理退款",
	title: "處理退款",
	description: "買家還沒收到這筆退款。選擇處理方式，操作會留下紀錄。",
	legend: "處理方式",
	confirmedAtProvider: "我已到金流商後台確認前一次沒有退款成功",
	noteLabel: "備註",
	transferredOnLabel: "匯款日期",
	referenceLabel: "參考編號",
	referenceHint: "不要填買家的銀行帳號",
	disputeLabel: "爭議編號",
	reasonLabel: "理由",
	confirm: "確認處理",
	submitting: "正在處理",
	cancel: "返回",
	success: "已處理退款。",
	failed: "處理失敗，退款沒有變動；請確認網路狀態後再試一次。",
} as const;

export const DUPLICATE_TEXT = {
	button: "處理重複退款",
	title: "處理重複退款",
	legend: "處理結果",
	noteLabel: "備註",
	confirm: "確認處理",
	submitting: "正在處理",
	cancel: "返回",
	success: "已處理重複退款。",
	failed: "處理失敗，重複退款沒有變動；請確認網路狀態後再試一次。",
} as const;

export const REFUND_CHOICES: readonly {
	value: RefundChoice;
	title: string;
	note: string;
	action: PaymentRefundAction;
}[] = [
	{
		value: "retry",
		title: "重新退款",
		note: "用原付款方式再退一次。",
		action: PaymentRefundAction.RETRY,
	},
	{
		value: "external",
		title: "已用其他方式退款",
		note: "平台已另外匯款給買家。",
		action: PaymentRefundAction.RECORD_EXTERNAL,
	},
	{
		value: "dispute",
		title: "買家已由銀行爭議取回",
		note: "銀行已把錢退給買家，這筆錢仍不會撥給賣家。",
		action: PaymentRefundAction.RECORD_DISPUTE_RECOVERY,
	},
	{
		value: "waive",
		title: "確定不退",
		note: "退款原因已撤銷，這筆錢會撥給賣家。",
		action: PaymentRefundAction.WAIVE,
	},
];

export function blockedText(
	choice: RefundChoice,
	target: HandleTarget,
): string | null {
	const action = REFUND_CHOICES.find((c) => c.value === choice)?.action;
	if (action !== undefined && target.actions.includes(action)) return null;
	if (choice === "waive") return "取消訂單的退款不能撤銷";
	return target.hasOpenDispute ? "銀行爭議處理中，結束後才能退款" : null;
}

export function handleTarget(r: PaymentRefund): HandleTarget | null {
	if (r.availableActions.length === 0) return null;
	return {
		refundId: r.id,
		actions: [...r.availableActions],
		retryRequiresConfirmation: r.retryRequiresConfirmation,
		hasOpenDispute: r.hasOpenDispute,
	};
}

const DAY_MS = 24 * 60 * 60 * 1000;

export function waitingText(r: PaymentRefund, now: number): string {
	if (!r.needsActionTime) return "";
	const waited = now - timestampDate(r.needsActionTime).getTime();
	return `已等待 ${Math.max(0, Math.floor(waited / DAY_MS))} 天`;
}

export interface HandleDraft {
	choice: RefundChoice | "";
	note: string;
	confirmed: boolean;
	transferredOn: string;
	reference: string;
	disputeId: string;
	reason: string;
}

export const EMPTY_HANDLE_DRAFT: HandleDraft = {
	choice: "",
	note: "",
	confirmed: false,
	transferredOn: "",
	reference: "",
	disputeId: "",
	reason: "",
};

export function textProblem(value: string, label: string): string | null {
	const length = goTrimmedRuneCount(value);
	if (length === 0) return `請填寫${label}。`;
	if (length > NOTE_MAX_RUNES) return `${label}最多 ${NOTE_MAX_RUNES} 字。`;
	return null;
}

export function handleProblem(
	draft: HandleDraft,
	target: HandleTarget,
): string | null {
	switch (draft.choice) {
		case "":
			return "請選擇處理方式。";
		case "retry":
			if (target.retryRequiresConfirmation && !draft.confirmed) {
				return "請先到金流商後台核對，並勾選確認。";
			}
			return textProblem(draft.note, HANDLE_TEXT.noteLabel);
		case "external":
			if (draft.transferredOn === "") return "請填寫匯款日期。";
			return textProblem(draft.reference, HANDLE_TEXT.referenceLabel);
		case "dispute":
			return textProblem(draft.disputeId, HANDLE_TEXT.disputeLabel);
		case "waive":
			return textProblem(draft.reason, HANDLE_TEXT.reasonLabel);
	}
}

export function retryRequest(draft: HandleDraft, target: HandleTarget) {
	return {
		refundId: target.refundId,
		confirmedAtProvider: target.retryRequiresConfirmation && draft.confirmed,
		note: trimGoSpace(draft.note),
	};
}

export function externalRequest(draft: HandleDraft, target: HandleTarget) {
	const [year, month, day] = draft.transferredOn.split("-").map(Number);
	return {
		refundId: target.refundId,
		transferredOn: { year, month, day },
		reference: trimGoSpace(draft.reference),
	};
}

export function disputeRequest(draft: HandleDraft, target: HandleTarget) {
	return {
		refundId: target.refundId,
		externalDisputeId: trimGoSpace(draft.disputeId),
	};
}

export function waiveRequest(draft: HandleDraft, target: HandleTarget) {
	return { refundId: target.refundId, reason: trimGoSpace(draft.reason) };
}

export type DuplicateChoice = "recovered" | "absorbed";

export const DUPLICATE_CHOICES: readonly {
	value: DuplicateChoice;
	title: string;
	resolution: PaymentRefundDuplicateResolution;
}[] = [
	{
		value: "recovered",
		title: "已向買家追回",
		resolution: PaymentRefundDuplicateResolution.RECOVERED,
	},
	{
		value: "absorbed",
		title: "由平台承擔",
		resolution: PaymentRefundDuplicateResolution.ABSORBED,
	},
];

export function duplicateProblem(
	choice: DuplicateChoice | "",
	note: string,
): string | null {
	if (choice === "") return "請選擇處理結果。";
	return textProblem(note, DUPLICATE_TEXT.noteLabel);
}

export function duplicateRequest(
	id: string,
	choice: DuplicateChoice,
	note: string,
) {
	const resolution =
		DUPLICATE_CHOICES.find((c) => c.value === choice)?.resolution ??
		PaymentRefundDuplicateResolution.UNSPECIFIED;
	return { id, resolution, note: trimGoSpace(note) };
}
