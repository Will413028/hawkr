import {
	codeLabel,
	INVOICE_DOCUMENT_STATUS_LABEL,
	INVOICE_DOCUMENT_TIMELINE_EVENT_LABEL,
} from "@/lib/codemeta";

export function documentTimelineLabel(event: string): string {
	if (event === "") return "—";
	return (
		INVOICE_DOCUMENT_STATUS_LABEL[event] ??
		INVOICE_DOCUMENT_TIMELINE_EVENT_LABEL[event] ??
		event
	);
}

export function fileUnavailableText(reason: string): string {
	return reason === "" ? "沒有可下載的檔案" : `沒有可下載的檔案（${reason}）`;
}
