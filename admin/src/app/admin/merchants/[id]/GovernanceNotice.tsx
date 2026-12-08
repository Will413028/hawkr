"use client";

import { ConnectError } from "@connectrpc/connect";
import { isNoResponse } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";
import type { Ref } from "react";
import { errorMessage } from "@/lib/error-text";
import { ApiClientError } from "@/services/api-error";

export interface GovernanceNotice {
	tone: "success" | "error";

	text: string | readonly string[];
}

function NoticeText({ text }: { text: GovernanceNotice["text"] }) {
	if (typeof text === "string") return <div>{text}</div>;
	return (
		<div>
			{text.map((line) => (
				<div key={line}>{line}</div>
			))}
		</div>
	);
}

export function governanceErrorText(caught: unknown, fallback: string): string {
	if (!(caught instanceof ApiClientError)) {
		return caught instanceof Error && !isNoResponse(caught)
			? caught.message
			: fallback;
	}
	const code = typeof caught.code === "number" ? `（代碼 ${caught.code}）` : "";
	const trace = caught.traceId ? `（追蹤編號 ${caught.traceId}）` : "";
	return `${caught.message || fallback}${code}${trace}`;
}

export function GovernanceNoticeBanner({
	notice,
	ref,
}: {
	notice: GovernanceNotice | null;
	ref?: Ref<HTMLDivElement>;
}) {
	if (!notice) return null;
	if (notice.tone === "success") {
		return (
			<div ref={ref} className="adm-authorization-notice" role="status">
				<MaterialSymbol name="check_circle" />
				<NoticeText text={notice.text} />
			</div>
		);
	}
	return (
		<div ref={ref} className="adm-operation-error" role="alert">
			<MaterialSymbol name="error" />
			<NoticeText text={notice.text} />
		</div>
	);
}
