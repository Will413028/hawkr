import { foldSlaCountdown } from "@/lib/invoices/slaCountdown";

const TONE_CLASS = {
	neutral: "border-divider bg-content2 text-foreground-soft",
	warning: "border-warning-200 bg-warning-50 text-warning-700",
	danger: "border-danger-200 bg-danger-50 text-danger-700",
} as const;

interface SlaCountdownProps {
	remainingBusinessDays: string;

	overdueBusinessDays: string;
	className?: string;
}

export function SlaCountdown({
	remainingBusinessDays,
	overdueBusinessDays,
	className,
}: SlaCountdownProps) {
	const display = foldSlaCountdown(remainingBusinessDays, overdueBusinessDays);
	return (
		<span
			aria-live="polite"
			className={[
				"inline-flex shrink-0 items-center rounded-full border px-3 py-1 text-xs font-bold tabular-nums",
				TONE_CLASS[display.tone],
				className,
			]
				.filter(Boolean)
				.join(" ")}
		>
			{display.text}
		</span>
	);
}
