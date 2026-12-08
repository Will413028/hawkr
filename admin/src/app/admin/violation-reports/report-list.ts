import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	type Case,
	CaseCloseReason,
	CaseDecision,
	CaseState,
	type ListCasesRequestSchema,
	type ListReportsRequestSchema,
	type Report,
	ReportState,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportOutcome } from "@hawkr/api/gen/hawkr/seller/v1alpha1/report_pb";
import { SELLER_CREATE_REPORT_REQUEST_CATEGORY } from "@hawkr/ui-text/accepted";
import { type DeadlineView, deadlineView } from "@/lib/deadline";
import {
	ALL_CATEGORIES,
	STORE_ASSESSABLE_CATEGORIES,
} from "@/lib/policy-category";
import { caseStatusText, reportStatusText } from "./report-text";

export type ReportTabKey = "awaiting-triage" | "cases" | "all-reports";

export interface ReportListTab {
	key: ReportTabKey;
	label: string;

	source: "reports" | "cases";

	categories: readonly PolicyCategory[];

	emptyText: string;

	emptyFilteredText: string;
}

export const REPORT_LIST_TABS: readonly ReportListTab[] = [
	{
		key: "awaiting-triage",
		label: "待分案",
		source: "reports",
		categories: SELLER_CREATE_REPORT_REQUEST_CATEGORY,
		emptyText: "沒有待分案的通報",
		emptyFilteredText: "沒有待分案的通報",
	},
	{
		key: "cases",
		label: "案件",
		source: "cases",
		categories: STORE_ASSESSABLE_CATEGORIES,
		emptyText: "尚無案件",
		emptyFilteredText: "沒有符合條件的案件",
	},
	{
		key: "all-reports",
		label: "所有通報",
		source: "reports",
		categories: ALL_CATEGORIES,
		emptyText: "尚無通報",
		emptyFilteredText: "沒有符合條件的通報",
	},
];

export interface ReportListFilters {
	category: PolicyCategory;

	caseState: CaseState;

	awaitingSeller: boolean;
}

export const NO_FILTERS: ReportListFilters = {
	category: PolicyCategory.UNSPECIFIED,
	caseState: CaseState.UNSPECIFIED,
	awaitingSeller: false,
};

export const CASE_STATE_FILTERS: readonly {
	key: string;
	state: CaseState;
	awaitingSeller: boolean;
	label: string;
}[] = [
	{
		key: "all",
		state: CaseState.UNSPECIFIED,
		awaitingSeller: false,
		label: "全部",
	},
	{
		key: "open",
		state: CaseState.OPEN,
		awaitingSeller: false,
		label: "進行中",
	},
	{
		key: "awaiting-seller",
		state: CaseState.OPEN,
		awaitingSeller: true,
		label: "等賣家",
	},
	{
		key: "closed",
		state: CaseState.CLOSED,
		awaitingSeller: false,
		label: "已結案",
	},
];

export function caseStateFilterKey(filters: ReportListFilters): string {
	return (
		CASE_STATE_FILTERS.find(
			(option) =>
				option.state === filters.caseState &&
				option.awaitingSeller === filters.awaitingSeller,
		)?.key ?? "all"
	);
}

export function isFiltered(
	tab: ReportListTab,
	filters: ReportListFilters,
): boolean {
	return (
		filters.category !== PolicyCategory.UNSPECIFIED ||
		(tab.source === "cases" &&
			(filters.caseState !== CaseState.UNSPECIFIED || filters.awaitingSeller))
	);
}

export function emptyTextOf(
	tab: ReportListTab,
	filters: ReportListFilters,
): string {
	return isFiltered(tab, filters) ? tab.emptyFilteredText : tab.emptyText;
}

export function reportListRequest(
	tab: ReportListTab,
	filters: ReportListFilters,
	pageToken: string,
	pageSize: number,
): MessageInitShape<typeof ListReportsRequestSchema> {
	return {
		category: filters.category,
		state:
			tab.key === "awaiting-triage"
				? ReportState.AWAITING_TRIAGE
				: ReportState.UNSPECIFIED,
		pageToken,
		pageSize,
	};
}

export function caseListRequest(
	filters: ReportListFilters,
	pageToken: string,
	pageSize: number,
): MessageInitShape<typeof ListCasesRequestSchema> {
	return {
		category: filters.category,
		state: filters.caseState,
		awaitingSeller: filters.awaitingSeller,
		pageToken,
		pageSize,
	};
}

export function storeLabel(row: {
	storeName: string;
	storeId: string;
}): string {
	return row.storeName || row.storeId;
}

export function caseColumnText(report: Pick<Report, "caseId">): string {
	return report.caseId ? `案件 ${report.caseId}` : "-";
}

export function triageDeadline(
	report: Pick<Report, "triageDeadline">,
	now: Date,
): DeadlineView {
	return deadlineView(report.triageDeadline, now);
}

export const NEW_SUPPLEMENTS_MARK = "有新的補充";

export type StatusVariant = "success" | "danger" | "warning" | "gray" | "info";

export function reportStatusBadge(report: Pick<Report, "state" | "outcome">): {
	label: string;
	variant: StatusVariant;
} {
	const label = reportStatusText(report);
	switch (report.state) {
		case ReportState.AWAITING_TRIAGE:
			return { label, variant: "warning" };
		case ReportState.IN_CASE:
			return { label, variant: "info" };
		case ReportState.RESOLVED:
			return {
				label,
				variant:
					report.outcome === ReportOutcome.ACTION_TAKEN ? "success" : "gray",
			};
		default:
			return { label, variant: "gray" };
	}
}

export function caseStatusBadge(
	kase: Pick<Case, "state" | "closeReason" | "decision">,
): { label: string; variant: StatusVariant } {
	const label = caseStatusText(kase);
	if (kase.state === CaseState.OPEN) return { label, variant: "info" };
	if (
		kase.state === CaseState.CLOSED &&
		kase.closeReason === CaseCloseReason.DECIDED &&
		kase.decision === CaseDecision.ACTION_TAKEN
	) {
		return { label, variant: "success" };
	}
	return { label, variant: "gray" };
}
