"use client";

import {
	delegatedCapabilityChipLabels,
	delegatedSessionStateCopy,
} from "../labels";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import { formatRemainingDuration } from "../state/session";

export default function OperationContextBar({
	onRequestEnd,
}: {
	onRequestEnd: () => void;
}) {
	const { summary, state, now, ending } = useDelegatedSession();
	if (!summary) return null;
	const copy = delegatedSessionStateCopy(state);
	const chips = delegatedCapabilityChipLabels(summary.capabilities);

	return (
		<section className="adm-context-bar" aria-label="代行工作階段">
			<span className="adm-context-bar__state">
				<span className="adm-context-bar__dot" aria-hidden="true" />
				{copy.label}
			</span>
			<strong className="adm-context-bar__store">
				{summary.target.storeName}
			</strong>
			<span className="adm-context-bar__meta">
				管理員：{summary.actor.displayName}
			</span>
			<span className="adm-context-bar__meta">
				Session {summary.displayCode}
			</span>
			<span className="adm-context-bar__timer">
				剩餘 {formatRemainingDuration(summary.expiresAt, now)}
			</span>
			<span className="adm-context-bar__chips">
				{chips.map((chip) => (
					<span className="adm-chip" key={chip}>
						{chip}
					</span>
				))}
			</span>
			<button
				type="button"
				className="adm-context-bar__end"
				onClick={onRequestEnd}
				disabled={ending}
			>
				{ending ? "正在確認結束" : "結束代行"}
			</button>
			<span className="sr-only" aria-live="polite" aria-atomic="true">
				{copy.label}
			</span>
		</section>
	);
}
