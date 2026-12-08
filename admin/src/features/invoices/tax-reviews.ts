export const TAX_REVIEW_FILTERS: ReadonlyArray<{
	value: string;
	label: string;
}> = [
	{ value: "", label: "全部" },
	{ value: "NEW", label: "新申請" },
	{ value: "SUPPLEMENT_REQUIRED", label: "待補件" },
	{ value: "UNDER_REVIEW", label: "審核中" },
	{ value: "NEAR_DEADLINE", label: "即將到期" },
	{ value: "EXTENDED", label: "已延長" },
	{ value: "EXPIRED", label: "已逾期" },
];

export const TAX_REVIEW_FILTER_VALUES = TAX_REVIEW_FILTERS.map((t) => t.value);

export const PENDING_REVIEW_STATUSES: readonly string[] = [
	"SUBMITTED",
	"UNDER_REVIEW",
	"SUPPLEMENT_REQUIRED",
	"SELF_ISSUE_PENDING",
];

export type DeadlineTone = "" | "warning" | "danger";

export function deadlineDisplay(remainingDays: string): {
	text: string;
	tone: DeadlineTone;
} {
	if (remainingDays === "") return { text: "處理期限計算中", tone: "" };
	const days = Number(remainingDays);
	if (!Number.isFinite(days)) return { text: remainingDays, tone: "" };
	if (days < 0) return { text: `已逾期 ${Math.abs(days)} 天`, tone: "danger" };
	if (days <= 7) return { text: `剩 ${days} 天`, tone: "warning" };
	return { text: `剩 ${days} 天`, tone: "" };
}
