export type SlaTone = "neutral" | "warning" | "danger";

export interface SlaCountdownDisplay {
	text: string;
	tone: SlaTone;

	unknown: boolean;
}

const PENDING: SlaCountdownDisplay = {
	text: "處理期限計算中",
	tone: "neutral",
	unknown: true,
};

export function foldSlaCountdown(
	remainingBusinessDays: string,
	overdueBusinessDays: string,
): SlaCountdownDisplay {
	if (remainingBusinessDays === "") return PENDING;
	const remaining = Number(remainingBusinessDays);
	if (!Number.isFinite(remaining)) return PENDING;

	if (remaining < 0) {
		const parsedOverdue =
			overdueBusinessDays === "" ? Number.NaN : Number(overdueBusinessDays);
		const overdue =
			Number.isFinite(parsedOverdue) && parsedOverdue > 0
				? parsedOverdue
				: -remaining;
		return {
			text: `已逾期 ${overdue} 個工作天`,
			tone: "danger",
			unknown: false,
		};
	}

	if (remaining === 0) {
		return { text: "今天到期", tone: "warning", unknown: false };
	}

	return {
		text: `剩餘 ${remaining} 個工作天`,
		tone: remaining >= 3 ? "neutral" : "warning",
		unknown: false,
	};
}
