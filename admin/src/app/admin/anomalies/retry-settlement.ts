import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { NOTE_MAX_RUNES } from "./resolve-anomaly";

export const RETRY_TEXT = {
	button: "重新嘗試",
	title: "重新嘗試這張訂單",
	description:
		"系統會重新計算這張訂單，必要時再向金流商送出一次轉帳或收回。請先確認上次被拒的原因已經排除。",
	noteLabel: "備註",
	confirm: "確認重新嘗試",
	cancel: "取消",
	success: "已排入處理。",
	failed: "重新嘗試失敗，訂單沒有變動；請確認網路狀態後再試一次。",
} as const;

export type RetryInvalid = "note" | "noteTooLong";

export const RETRY_INVALID_TEXT: Readonly<Record<RetryInvalid, string>> = {
	note: "請填寫備註。",
	noteTooLong: `備註最多 ${NOTE_MAX_RUNES} 字。`,
};

export function validateRetryNote(note: string): RetryInvalid | null {
	const length = goTrimmedRuneCount(note);
	if (length === 0) return "note";
	if (length > NOTE_MAX_RUNES) return "noteTooLong";
	return null;
}

export function retryOrderSettlementRequest(
	paymentOrderId: string,
	note: string,
) {
	return { paymentOrderId, note: trimGoSpace(note) };
}
