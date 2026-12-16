import "./SlaCountdown.css";

export type SlaTone = "neutral" | "warning" | "danger";

export interface SlaCountdownProps {
	remainingBusinessDays: string;

	overdueBusinessDays: string;
}

export default function SlaCountdown({
	remainingBusinessDays,
	overdueBusinessDays,
}: SlaCountdownProps) {
	const overdue = Number(overdueBusinessDays);
	if (overdueBusinessDays !== "" && Number.isFinite(overdue) && overdue > 0) {
		return (
			<span className="adm-sla adm-sla--danger" aria-live="polite">
				已逾期 {overdue} 個工作天
			</span>
		);
	}

	if (remainingBusinessDays === "") {
		return (
			<span className="adm-sla" aria-live="polite">
				處理期限計算中
			</span>
		);
	}

	const remaining = Number(remainingBusinessDays);
	if (!Number.isFinite(remaining)) {
		return (
			<span className="adm-sla" aria-live="polite">
				{remainingBusinessDays}
			</span>
		);
	}
	if (remaining < 0) {
		return (
			<span className="adm-sla adm-sla--danger" aria-live="polite">
				已逾期 {Math.abs(remaining)} 個工作天
			</span>
		);
	}

	const tone: SlaTone = remaining >= 3 ? "neutral" : "warning";
	return (
		<span className={`adm-sla adm-sla--${tone}`} aria-live="polite">
			剩餘 {remaining} 個工作天
		</span>
	);
}
