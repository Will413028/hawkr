import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type Case,
	CaseOrder,
	CaseState,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";
import {
	type DeadlineDisplay,
	deadlineDisplay,
	durationText,
} from "@/lib/deadline";
import { formatDateTimeShort } from "@/lib/format";
import { timeText } from "./case-snapshot";
import {
	caseStateText,
	caseStateVariant,
	targetKindText,
} from "./moderation-text";

export const CASES_PAGE_SIZE = 20;

export const CASE_STATE_FILTERS: readonly {
	key: string;
	state: CaseState;
	awaitingSeller: boolean;
	label: string;
}[] = [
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
	{
		key: "all",
		state: CaseState.UNSPECIFIED,
		awaitingSeller: false,
		label: "全部",
	},
];

export const CASE_ORDER_OPTIONS: readonly {
	order: CaseOrder;
	label: string;
}[] = [
	{ order: CaseOrder.CREATE_TIME, label: "開案時間新到舊" },
	{ order: CaseOrder.DUE_TIME, label: "處理期限近到遠" },
];

export interface CaseFilters {
	state: CaseState;
	awaitingSeller: boolean;
	targetKind: ReportTargetKind;
	order: CaseOrder;
}

export const DEFAULT_CASE_FILTERS: CaseFilters = {
	state: CaseState.OPEN,
	awaitingSeller: false,
	targetKind: ReportTargetKind.UNSPECIFIED,
	order: CaseOrder.CREATE_TIME,
};

export function listCasesRequest(filters: CaseFilters, pageToken: string) {
	return {
		pageSize: CASES_PAGE_SIZE,
		pageToken,
		state: filters.state,
		awaitingSeller: filters.awaitingSeller,
		targetKinds:
			filters.targetKind === ReportTargetKind.UNSPECIFIED
				? []
				: [filters.targetKind],
		order: filters.order,
	};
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
	targetKind: string;
	targetId: string;
	reportCount: string;
	state: string;
	stateVariant: "warning" | "gray";
	severity: string;
	awaitingSeller: boolean;
	due: DeadlineDisplay;
	dueText: string;
	createTime: string;
	dwell: string;
}

export function caseRow(kase: Case, now: Date): CaseRow {
	const created = kase.createTime ? timestampDate(kase.createTime) : undefined;
	const end = kase.resolveTime ? timestampDate(kase.resolveTime) : now;
	return {
		id: kase.id,
		targetKind: targetKindText(
			kase.target?.kind ?? ReportTargetKind.UNSPECIFIED,
		),
		targetId: kase.target?.id ?? "",
		reportCount: kase.reportCount.toString(),
		state: caseStateText(kase.state),
		stateVariant: caseStateVariant(kase.state),
		severity: violationSeverityText(kase.severity),
		awaitingSeller: kase.awaitingSeller,
		due: caseDueDisplay(kase, now),
		dueText: timeText(kase.dueTime),
		createTime: created ? formatDateTimeShort(created) : "-",
		dwell: created ? durationText(end.getTime() - created.getTime()) : "-",
	};
}
