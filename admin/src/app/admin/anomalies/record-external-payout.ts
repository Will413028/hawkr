import { Code } from "@connectrpc/connect";
import { parseDate } from "@hawkr/api/proto/date";
import type { MoneyValue } from "@hawkr/api/proto/money";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";

export const EXTERNAL_PAYOUT_TEXT = {
	button: "登記已用其他方式撥付",
	dateLabel: "匯款日期",
	referenceLabel: "參考編號",
	referenceHint: "不要填賣家的銀行帳號",
	cancel: "取消",
	success: "已登記撥付。",
	failed: defaultErrorTextZhTW(Code.Unknown),
	conflict: defaultErrorTextZhTW(Code.Aborted),
} as const;

export function recordExternalPayoutRequest(
	paymentOrderId: string,
	amount: MoneyValue,
	transferredOn: string,
	reference: string,
) {
	const date = parseDate(transferredOn);
	const text = trimGoSpace(reference);
	if (!date || text === "") return null;
	return {
		paymentOrderId,
		expectedAmount: amount,
		transferredOn: date,
		reference: text,
	};
}
