import { INVOICE_MANUAL_REASON_LABEL } from "@/lib/codemeta/generated";

const ACTION_HINT: Record<string, string> = {
	SELLER_TRACK_INSUFFICIENT:
		"請至財政部電子發票整合服務平台申請新的字軌號碼；配號完成後系統會自動繼續開立，不需要你按重試。",
};

export type ManualReasonNotice = {
	label: string;

	hint: string;
};

export function manualReasonNotice(code: string): ManualReasonNotice {
	if (!code) return { label: "", hint: "" };
	const label = INVOICE_MANUAL_REASON_LABEL[code];
	if (!label) return { label: "", hint: "" };
	return { label, hint: ACTION_HINT[code] ?? "" };
}
