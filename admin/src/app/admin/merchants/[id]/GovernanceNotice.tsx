"use client";

import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import type { Ref } from "react";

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
