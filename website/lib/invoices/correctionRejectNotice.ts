import { INVOICE_CORRECTION_REJECT_REASON_LABEL } from "@/lib/codemeta/generated";

export function correctionResultNotice(result: {
	statusNotice: string;
	rejectReasonCode: string;
}): string {
	const base = result.statusNotice || "已收到你的修改申請。";
	const label = INVOICE_CORRECTION_REJECT_REASON_LABEL[result.rejectReasonCode];
	if (!label) return base;
	const lead = base.replace(/[，,]?\s*請見下方原因[。.]?\s*$/u, "");
	const joiner = lead === base ? "" : "。";
	return `${lead}${joiner}原因：${label}。`;
}
