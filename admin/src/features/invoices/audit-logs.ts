import { INVOICE_OPERATION_TYPE_LABEL, toOptions } from "@/lib/codemeta";

export const AUDIT_ACTION_GROUPS: {
	key: string;
	label: string;
	prefix: string;
}[] = [
	{ key: "issue", label: "開立", prefix: "ISSUE" },
	{ key: "void", label: "作廢", prefix: "VOID" },
	{ key: "allowance", label: "折讓", prefix: "ALLOWANCE" },
	{ key: "query", label: "查詢", prefix: "QUERY" },
	{ key: "other", label: "其他", prefix: "" },
];

export function auditActionGroupOf(value: string): string {
	let best = "other";
	let bestLength = -1;
	for (const group of AUDIT_ACTION_GROUPS) {
		if (group.prefix === "") continue;
		if (value.startsWith(group.prefix) && group.prefix.length > bestLength) {
			best = group.key;
			bestLength = group.prefix.length;
		}
	}
	return best;
}

export function auditActionOptionGroups(): Array<
	[string, Array<[string, string]>]
> {
	const all = toOptions(INVOICE_OPERATION_TYPE_LABEL);
	return AUDIT_ACTION_GROUPS.map((group) => {
		const options = all.filter(
			([value]) => auditActionGroupOf(value) === group.key,
		);
		return [group.label, options] as [string, Array<[string, string]>];
	}).filter(([, options]) => options.length > 0);
}

export function auditChangeSummary(
	result: string,
	beforeJson: string,
	afterJson: string,
): string {
	if (result === "FAILED") return "未寫入";
	if (beforeJson.trim() === "" && afterJson.trim() === "") return "無欄位差異";
	return "有變更內容，展開查看";
}
