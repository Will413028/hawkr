import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type Case,
	CaseOrder,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { type DeadlineDisplay, deadlineDisplay } from "@/lib/deadline";
import { firstPage, type PageTokens } from "@/lib/keyset-pages";
import { policyCategoryText } from "@/lib/policy-category";
import { timeText } from "./case-snapshot";
import {
	caseStateText,
	caseStateVariant,
	TARGET_KIND_OPTIONS,
	targetKindText,
} from "./moderation-text";

export const CASES_PAGE_SIZE = 20;

export const CASE_LIST_PATH = "/admin/reports";

export const CASE_LIST_TABS = [
	{ key: "open", label: "進行中" },
	{ key: "closed", label: "已結案" },
	{ key: "reports", label: "全部檢舉" },
] as const;

export type CaseListTab = (typeof CASE_LIST_TABS)[number]["key"];

export const REPORT_CATEGORY_OPTIONS: readonly PolicyCategory[] = Object.values(
	PolicyCategory,
).filter(
	(value): value is PolicyCategory =>
		typeof value === "number" && value !== PolicyCategory.UNSPECIFIED,
);

export interface CaseFilters {
	tab: CaseListTab;
	targetKind: ReportTargetKind;
	category: PolicyCategory;
	severity: ViolationSeverity;
	awaitingSeller: boolean;
}

export const DEFAULT_CASE_FILTERS: CaseFilters = {
	tab: "open",
	targetKind: ReportTargetKind.UNSPECIFIED,
	category: PolicyCategory.UNSPECIFIED,
	severity: ViolationSeverity.UNSPECIFIED,
	awaitingSeller: false,
};

export function parseCaseList(params: URLSearchParams): {
	filters: CaseFilters;
	pageTokens: PageTokens;
} {
	const named = <E extends number>(
		name: string,
		options: readonly E[],
		names: Record<number, string>,
		fallback: E,
	): E => {
		const raw = params.get(name);
		return options.find((option) => names[option] === raw) ?? fallback;
	};
	return {
		filters: {
			tab:
				CASE_LIST_TABS.find((t) => t.key === params.get("tab"))?.key ??
				DEFAULT_CASE_FILTERS.tab,
			targetKind: named(
				"target",
				TARGET_KIND_OPTIONS,
				ReportTargetKind,
				ReportTargetKind.UNSPECIFIED,
			),
			category: named(
				"category",
				REPORT_CATEGORY_OPTIONS,
				PolicyCategory,
				PolicyCategory.UNSPECIFIED,
			),
			severity: named(
				"severity",
				VIOLATION_SEVERITY_OPTIONS,
				ViolationSeverity,
				ViolationSeverity.UNSPECIFIED,
			),
			awaitingSeller: params.get("awaiting") === "1",
		},
		pageTokens: [...firstPage(), ...params.getAll("p")],
	};
}

export function caseListQuery(
	filters: CaseFilters,
	pageTokens: PageTokens = firstPage(),
): string {
	const params = new URLSearchParams();
	if (filters.tab !== DEFAULT_CASE_FILTERS.tab) params.set("tab", filters.tab);
	if (filters.targetKind) {
		params.set("target", ReportTargetKind[filters.targetKind]);
	}
	if (filters.category) {
		params.set("category", PolicyCategory[filters.category]);
	}
	if (filters.severity) {
		params.set("severity", ViolationSeverity[filters.severity]);
	}
	if (filters.awaitingSeller) params.set("awaiting", "1");
	for (const token of pageTokens.slice(1)) params.append("p", token);
	return params.toString();
}

export function caseListHref(query: string | null): string {
	return query ? `${CASE_LIST_PATH}?${query}` : CASE_LIST_PATH;
}

export function caseHref(
	caseId: string,
	listQuery: string,
	reportId?: string,
): string {
	const query = listQuery ? `?list=${encodeURIComponent(listQuery)}` : "";
	const hash = reportId ? `#${reportAnchorId(reportId)}` : "";
	return `/admin/moderation/cases/${caseId}${query}${hash}`;
}

export function reportAnchorId(reportId: string): string {
	return `report-${reportId}`;
}

function selected<E extends number>(value: E): E[] {
	return value ? [value] : [];
}

export function listCasesRequest(filters: CaseFilters, pageToken: string) {
	const closed = filters.tab === "closed";
	return {
		pageSize: CASES_PAGE_SIZE,
		pageToken,
		state: closed ? CaseState.CLOSED : CaseState.OPEN,
		targetKinds: selected(filters.targetKind),
		categories: selected(filters.category),
		severities: selected(filters.severity),
		awaitingSeller: !closed && filters.awaitingSeller,
		order: closed ? CaseOrder.CREATE_TIME : CaseOrder.DUE_TIME,
	};
}

export function listReportsRequest(filters: CaseFilters, pageToken: string) {
	return {
		pageSize: CASES_PAGE_SIZE,
		pageToken,
		targetKinds: selected(filters.targetKind),
		categories: selected(filters.category),
	};
}

export const CLEARED_TARGET_TEXT = "內容已清除";

export const NO_TEXT_TARGET_TEXT = "沒有文字內容";

export function targetText(
	kind: ReportTargetKind,
	{
		targetSummary,
		targetSnapshotCleared,
	}: { targetSummary: string; targetSnapshotCleared: boolean },
): string {
	const content = targetSnapshotCleared
		? CLEARED_TARGET_TEXT
		: targetSummary || NO_TEXT_TARGET_TEXT;
	return `${targetKindText(kind)}・${content}`;
}

export function categoriesText(categories: readonly PolicyCategory[]): string {
	return categories.map(policyCategoryText).join("、") || "-";
}

export function caseDueDisplay(kase: Case, now: Date): DeadlineDisplay {
	if (kase.state === CaseState.CLOSED) {
		return { text: timeText(kase.dueTime), tone: "" };
	}
	if (kase.pausedTime) {
		return { text: "暫停中（等賣家）", tone: "" };
	}
	return deadlineDisplay({
		due: kase.dueTime ? timestampDate(kase.dueTime) : undefined,
		start: kase.createTime ? timestampDate(kase.createTime) : undefined,
		now,
	});
}

export interface CaseRow {
	id: string;
	target: string;
	categories: string;
	reportCount: string;
	state: string;
	stateVariant: "warning" | "gray";
	severity: string;
	awaitingSeller: boolean;
	due: DeadlineDisplay;
	dueText: string;
}

export function caseRow(kase: Case, now: Date): CaseRow {
	return {
		id: kase.id,
		target: targetText(kase.target?.kind ?? ReportTargetKind.UNSPECIFIED, kase),
		categories: categoriesText(kase.categories),
		reportCount:
			kase.supplementCount > 0
				? `${kase.reportCount} 有補充`
				: kase.reportCount.toString(),
		state: caseStateText(kase.state),
		stateVariant: caseStateVariant(kase.state),
		severity: violationSeverityText(kase.severity),
		awaitingSeller: kase.awaitingSeller,
		due: caseDueDisplay(kase, now),
		dueText: timeText(kase.dueTime),
	};
}
