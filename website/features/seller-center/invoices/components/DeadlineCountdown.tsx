"use client";

import { taipeiDaysUntil } from "@/lib/invoices/display";

interface Props {
	deadlineAt: string;
	className?: string;
}

const TONE_CLASS = {
	neutral: "text-[var(--hkui-foreground-soft)]",
	warning: "text-warning-700",
	danger: "text-danger",
} as const;

export function DeadlineCountdown({ deadlineAt, className }: Props) {
	const days = taipeiDaysUntil(deadlineAt);
	if (days === null) return null;

	const tone = days < 0 ? "danger" : days <= 2 ? "warning" : "neutral";
	const text = days < 0 ? `已逾期 ${Math.abs(days)} 天` : `剩餘 ${days} 天`;

	return (
		<span
			aria-live="polite"
			className={[
				"text-[0.8125rem] font-bold tabular-nums",
				TONE_CLASS[tone],
				className,
			]
				.filter(Boolean)
				.join(" ")}
		>
			{text}
		</span>
	);
}

export default DeadlineCountdown;
