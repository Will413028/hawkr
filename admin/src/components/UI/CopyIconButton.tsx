"use client";

import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useState } from "react";
import "./CopyIconButton.css";

export default function CopyIconButton({
	value,
	label,
}: {
	value: string;
	label: string;
}) {
	const [copied, setCopied] = useState(false);
	if (!value) return null;
	return (
		<button
			type="button"
			className="adm-audit-copy-button"
			aria-label={`複製${label}`}
			onClick={(event) => {
				event.stopPropagation();
				navigator.clipboard
					?.writeText(value)
					.then(() => {
						setCopied(true);
						setTimeout(() => setCopied(false), 1500);
					})
					.catch(() => setCopied(false));
			}}
		>
			<MaterialSymbol name={copied ? "check" : "content_copy"} />
		</button>
	);
}
