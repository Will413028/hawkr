import type { MessageInitShape } from "@bufbuild/protobuf";
import {
	type Case,
	type ChangeCaseSeverityRequestSchema,
	type CreateCaseNoteRequestSchema,
	type MarkReportRequestSchema,
	ReportMark,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { adminModerationReportMark } from "@hawkr/ui-text/keys";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { staffTextOrUnknown } from "@/lib/ui-text";

export const SEVERITY_NOTE_MAX_LENGTH = 2000;

export const SEVERITY_FAILED_TEXT =
	"改嚴重度失敗，案件沒有變動；請確認網路狀態後再試一次。";
export const MARK_FAILED_TEXT =
	"標記失敗，檢舉沒有變動；請確認網路狀態後再試一次。";
export const CASE_CHANGED_TEXT =
	"這個案件剛被更新，頁面已重新載入；請確認最新狀態後再操作。";

export interface SeverityForm {
	severity: ViolationSeverity;

	note: string;
}

export const EMPTY_SEVERITY_FORM: SeverityForm = {
	severity: ViolationSeverity.UNSPECIFIED,
	note: "",
};

export function validateSeverity(
	form: SeverityForm,
	current: ViolationSeverity,
): string | undefined {
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	if (form.severity === current) return "嚴重度和目前相同。";
	const note = trimGoSpace(form.note);
	if (
		note.length === 0 ||
		goTrimmedRuneCount(note) > SEVERITY_NOTE_MAX_LENGTH
	) {
		return `請填寫原因，最多 ${SEVERITY_NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildChangeSeverity(
	kase: Pick<Case, "id" | "etag">,
	form: SeverityForm,
): MessageInitShape<typeof ChangeCaseSeverityRequestSchema> {
	return {
		id: kase.id,
		severity: form.severity,
		note: trimGoSpace(form.note),
		etag: kase.etag,
	};
}

export function buildCreateCaseNote(
	caseId: string,
	body: string,
): MessageInitShape<typeof CreateCaseNoteRequestSchema> {
	return { caseId, note: { body: trimGoSpace(body) } };
}

export type MarkChoice = ReportMark | "clear" | "";

export const MARK_OPTIONS: readonly ReportMark[] = [
	ReportMark.INSUFFICIENT,
	ReportMark.DUPLICATE,
	ReportMark.ABUSIVE,
];

export function reportMarkText(mark: ReportMark): string {
	return staffTextOrUnknown(adminModerationReportMark(mark));
}

export function buildMarkReport(
	reportId: string,
	etag: string,
	choice: Exclude<MarkChoice, "">,
): MessageInitShape<typeof MarkReportRequestSchema> {
	return {
		reportId,
		etag,
		change:
			choice === "clear"
				? { case: "clear", value: true }
				: { case: "mark", value: choice },
	};
}
