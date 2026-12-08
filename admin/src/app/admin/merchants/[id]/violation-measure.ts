import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	MeasureKind,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { STORE_ASSESSABLE_CATEGORIES } from "@/lib/policy-category";
import {
	DAY_MS,
	fromLocalInput,
	NOTE_MAX_LENGTH,
	STATEMENT_MAX_LENGTH,
	sortedIds,
	sourceAuthorityOrderField,
	sourceCaseField,
	toLocalInput,
} from "./measure";

export const SOURCE_REPORTS_MAX = 20;

export const VIOLATION_MEASURE_OPTIONS = [
	{ case: "warning", kind: MeasureKind.WARNING },
	{ case: "suspension", kind: MeasureKind.SUSPENSION },
] as const;

export type ViolationMeasureChoice =
	| { case: undefined }
	| { case: "warning" }
	| { case: "suspension"; endTime: string };

export const VIOLATION_SEVERITY_OPTIONS: readonly ViolationSeverity[] = [
	ViolationSeverity.LOW,
	ViolationSeverity.MEDIUM,
	ViolationSeverity.HIGH,
	ViolationSeverity.CRITICAL,
];

export interface ViolationMeasureForm {
	measure: ViolationMeasureChoice;
	category: PolicyCategory;
	severity: ViolationSeverity;

	sourceReportIds: readonly string[];

	citedFindingIds: readonly string[];

	statement: string;

	note: string;

	sourceCaseId?: string;

	sourceAuthorityOrderId?: string;

	sourceAuthorityOrderIds?: readonly string[];
}

export interface CreateMeasureInitial {
	measure?: { case: "warning" } | { case: "suspension"; endTime?: string };

	statement?: string;
	category?: PolicyCategory;

	sourceReportIds?: readonly string[];

	sourceAuthorityOrderIds?: readonly string[];
}

export function measureInitialFromSuggestion(
	suggestion: { suggestedSuspendDays: string; suggestedReason: string },
	now: Date,
): CreateMeasureInitial {
	const initial: CreateMeasureInitial = {};
	let endTime: string | undefined;
	const days = /^\d+$/u.test(suggestion.suggestedSuspendDays)
		? Number(suggestion.suggestedSuspendDays)
		: 0;
	const end = new Date(now.getTime() + days * DAY_MS);
	if (days > 0 && !Number.isNaN(end.getTime())) {
		const text = toLocalInput(end);
		if (fromLocalInput(text)) endTime = text;
	}
	initial.measure = endTime
		? { case: "suspension", endTime }
		: { case: "suspension" };
	if (suggestion.suggestedReason !== "") {
		initial.statement = suggestion.suggestedReason;
	}
	return initial;
}

export function validateViolationMeasure(
	form: ViolationMeasureForm,
	now: Date,
	resend = false,
): string | undefined {
	if (form.measure.case === undefined) return "請選擇種類。";
	if (!STORE_ASSESSABLE_CATEGORIES.includes(form.category)) {
		return "請選擇類別。";
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	if (form.sourceReportIds.length > SOURCE_REPORTS_MAX) {
		return `來源通報最多 ${SOURCE_REPORTS_MAX} 筆。`;
	}
	const statement = trimGoSpace(form.statement);
	if (statement.length === 0) return "請填寫給賣家的理由。";
	if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
		return `給賣家的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
	}
	if (form.measure.case === "suspension") {
		if (form.measure.endTime === "") return "請填寫結束時間。";
		const end = fromLocalInput(form.measure.endTime);
		if (!end) return "結束時間的格式不正確。";
		if (!resend && end.getTime() <= now.getTime()) {
			return "結束時間必須晚於現在。";
		}
	}
	const note = trimGoSpace(form.note);
	if (note.length === 0) return "請填寫內部註記。";
	if (goTrimmedRuneCount(note) > NOTE_MAX_LENGTH) {
		return `內部註記最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildCreateViolationMeasure(
	requestId: string,
	storeId: string,
	form: ViolationMeasureForm,
): MessageInitShape<typeof CreateMeasureRequestSchema> {
	if (!STORE_ASSESSABLE_CATEGORIES.includes(form.category)) {
		throw new Error("類別不是有效的值");
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		throw new Error("嚴重度不是有效的值");
	}
	const violation = {
		finding: {
			category: form.category,
			severity: form.severity,
			sourceReportIds: sortedIds(form.sourceReportIds),
			sourceAuthorityOrderIds: sortedIds(form.sourceAuthorityOrderIds ?? []),
		},
		citedFindingIds: sortedIds(form.citedFindingIds),
	};
	const base = {
		requestId,
		storeId,
		statement: trimGoSpace(form.statement),
		note: trimGoSpace(form.note),
		...sourceCaseField(form.sourceCaseId),
		...sourceAuthorityOrderField(form.sourceAuthorityOrderId),
	};
	switch (form.measure.case) {
		case "warning":
			return { ...base, measure: { case: "warning", value: { violation } } };
		case "suspension": {
			const end = fromLocalInput(form.measure.endTime);
			if (!end) throw new Error("結束時間不是有效的時間");
			return {
				...base,
				measure: {
					case: "suspension",
					value: {
						basis: { case: "violation", value: violation },
						endTime: timestampFromDate(end),
					},
				},
			};
		}
		case undefined:
			throw new Error("種類不是警告或停權");
	}
}

export function violationMeasureRequestKey(
	storeId: string,
	form: ViolationMeasureForm,
): string {
	return JSON.stringify([
		storeId,
		form.measure.case,
		form.category,
		form.severity,
		sortedIds(form.sourceReportIds),
		sortedIds(form.citedFindingIds),
		trimGoSpace(form.statement),
		form.measure.case === "suspension" ? form.measure.endTime : "",
		trimGoSpace(form.note),
		form.sourceCaseId ?? "",
		form.sourceAuthorityOrderId ?? "",
		sortedIds(form.sourceAuthorityOrderIds ?? []),
	]);
}
