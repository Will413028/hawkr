export type ComplaintTabValue =
	| "AWAITING_SELLER"
	| "SELLER_RESPONDED"
	| "ADM_REVIEW"
	| "OVERDUE"
	| "CLOSED";

export interface ComplaintTab {
	value: ComplaintTabValue;
	label: string;

	note?: string;
}

export const COMPLAINT_TABS: readonly ComplaintTab[] = [
	{
		value: "AWAITING_SELLER",
		label: "待賣家處理",
		note: "含已逾期的案件——逾期的案子仍然在等賣家回覆。",
	},
	{ value: "SELLER_RESPONDED", label: "賣家已回覆" },
	{ value: "ADM_REVIEW", label: "待平台判定" },
	{
		value: "OVERDUE",
		label: "已逾期",
		note: "橫切視圖：逾期案件同時也會出現在它原本的分頁，五個分頁的筆數不可相加。",
	},
	{ value: "CLOSED", label: "已結案" },
];

export const COMPLAINT_TAB_VALUES: readonly string[] = COMPLAINT_TABS.map(
	(t) => t.value,
);

export const COMPLAINT_SORTS: ReadonlyArray<{ value: string; label: string }> =
	[
		{ value: "due_at_asc", label: "期限由近到遠" },
		{ value: "created_at_desc", label: "建立時間由新到舊" },
	];

export const COMPLAINT_SORT_VALUES: readonly string[] = COMPLAINT_SORTS.map(
	(s) => s.value,
);
