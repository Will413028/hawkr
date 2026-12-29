import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AdminRevokeReason,
	type CreateMeasureNoteRequestSchema,
	type DecideAppealRequestSchema,
	type DecideRemediationRequestSchema,
	type Evidence,
	type LiftCorrectionSchema,
	type Measure,
	type MeasureActionUnavailability,
	MeasureSchema,
	type RevokeMeasureRequestSchema,
	type ScheduleMeasureReviewRequestSchema,
	type UpdateMeasureRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	MeasureRequestKind,
	MeasureRequestState,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";

import { fieldMask } from "@hawkr/api/proto/field-mask";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { documentSrc } from "@/lib/document-src";
import { AdminError } from "@/lib/error-text";
import { unavailableLabels } from "@/lib/unavailability";
import {
	fromLocalInput,
	NOTE_MAX_LENGTH,
	reviewByError,
	STATEMENT_MAX_LENGTH,
	toLocalInput,
} from "../merchants/[id]/measure";
import { hasPeriod } from "./buyer-measure";

export interface ActionState {
	visible: boolean;
	enabled: boolean;

	reasons: string[];
}

function hidden(): ActionState {
	return { visible: false, enabled: false, reasons: [] };
}

function shown(
	can: boolean,
	...lists: ReadonlyArray<readonly MeasureActionUnavailability[]>
): ActionState {
	return can
		? { visible: true, enabled: true, reasons: [] }
		: { visible: true, enabled: false, reasons: unavailableLabels(...lists) };
}

function visibleWhen(can: boolean): ActionState {
	return can ? { visible: true, enabled: true, reasons: [] } : hidden();
}

export interface ActionBar {
	edit: ActionState;
	end: ActionState;
	revoke: ActionState;
	scheduleReview: ActionState;
	decideAppeal: ActionState;
	decideRemediation: ActionState;
}

export function actionBar(measure: Measure): ActionBar {
	const canEdit =
		measure.canUpdateStatement || measure.canExtend || measure.canShorten;
	return {
		edit: shown(
			canEdit,
			measure.updateStatementUnavailabilities,
			measure.extendUnavailabilities,
			measure.shortenUnavailabilities,
		),
		end: visibleWhen(measure.canEnd),
		revoke: shown(measure.canRevoke, measure.revokeUnavailabilities),
		scheduleReview: visibleWhen(measure.canScheduleReview),
		decideAppeal: visibleWhen(measure.canDecideAppeal),
		decideRemediation: visibleWhen(measure.canDecideRemediation),
	};
}

export interface UpdateForm {
	statement: string;

	endTime: string;

	untilLifted?: boolean;
}

type PeriodSource = Pick<Measure, "endTime" | "buyerId" | "kind">;

export function canBeUntilLifted(
	measure: Pick<Measure, "buyerId" | "kind">,
): boolean {
	return measure.buyerId !== "" && hasPeriod(measure.kind);
}

function isUntilLifted(measure: PeriodSource): boolean {
	return canBeUntilLifted(measure) && !measure.endTime;
}

function currentEndInput(measure: Pick<Measure, "endTime">): string {
	return measure.endTime ? toLocalInput(timestampDate(measure.endTime)) : "";
}

export function initialUpdateForm(
	measure: PeriodSource & Pick<Measure, "statement">,
): UpdateForm {
	return {
		statement: measure.statement,
		endTime: currentEndInput(measure),
		...(canBeUntilLifted(measure) ? { untilLifted: !measure.endTime } : {}),
	};
}

export function statementLockReasons(measure: Measure): string[] {
	return measure.canUpdateStatement
		? []
		: unavailableLabels(measure.updateStatementUnavailabilities);
}

export function endTimeField(
	measure: Measure,
	now: Date,
): { disabled: boolean; min?: string; max?: string; reasons: string[] } {
	const current = measure.endTime
		? toLocalInput(timestampDate(measure.endTime))
		: undefined;
	const nowInput = toLocalInput(now);
	if (measure.canExtend && measure.canShorten) {
		return { disabled: false, min: nowInput, reasons: [] };
	}
	if (measure.canShorten) {
		return {
			disabled: false,
			min: nowInput,
			max: current,
			reasons: unavailableLabels(measure.extendUnavailabilities),
		};
	}
	if (measure.canExtend) {
		return {
			disabled: false,
			min: current ?? nowInput,
			reasons: unavailableLabels(measure.shortenUnavailabilities),
		};
	}
	return {
		disabled: true,
		reasons: unavailableLabels(
			measure.extendUnavailabilities,
			measure.shortenUnavailabilities,
		),
	};
}

export type UpdatePath = "statement" | "end_time";

export function editedFields(
	baseline: UpdateForm,
	form: UpdateForm,
): UpdatePath[] {
	const edited: UpdatePath[] = [];
	if (trimGoSpace(form.statement) !== trimGoSpace(baseline.statement)) {
		edited.push("statement");
	}
	if (
		form.endTime !== baseline.endTime ||
		form.untilLifted !== baseline.untilLifted
	) {
		edited.push("end_time");
	}
	return edited;
}

export function rebaseForm(
	measure: PeriodSource &
		Pick<
			Measure,
			"statement" | "canUpdateStatement" | "canExtend" | "canShorten"
		>,
	baseline: UpdateForm,
	form: UpdateForm,
): { baseline: UpdateForm; form: UpdateForm } {
	const fresh = initialUpdateForm(measure);
	const edited = editedFields(baseline, form);
	const next = { baseline: { ...baseline }, form: { ...form } };
	if (!edited.includes("statement") || !measure.canUpdateStatement) {
		next.baseline.statement = fresh.statement;
		next.form.statement = fresh.statement;
	}
	if (
		!edited.includes("end_time") ||
		!(measure.canExtend || measure.canShorten)
	) {
		next.baseline.endTime = fresh.endTime;
		next.form.endTime = fresh.endTime;
		if (fresh.untilLifted !== undefined) {
			next.baseline.untilLifted = fresh.untilLifted;
			next.form.untilLifted = fresh.untilLifted;
		}
	}
	return next;
}

export function updatePaths(
	measure: Measure,
	form: UpdateForm,
	baseline: UpdateForm,
): UpdatePath[] {
	const edited = editedFields(baseline, form);
	const paths: UpdatePath[] = [];
	if (
		edited.includes("statement") &&
		measure.canUpdateStatement &&
		trimGoSpace(form.statement) !== measure.statement
	) {
		paths.push("statement");
	}
	const periodChanged = form.untilLifted
		? !isUntilLifted(measure)
		: form.endTime !== "" && form.endTime !== currentEndInput(measure);
	if (
		edited.includes("end_time") &&
		(measure.canExtend || measure.canShorten) &&
		periodChanged
	) {
		paths.push("end_time");
	}
	return paths;
}

export function validateUpdate(
	measure: Measure,
	form: UpdateForm,
	baseline: UpdateForm,
	now: Date,
): string | undefined {
	const paths = updatePaths(measure, form, baseline);
	if (paths.includes("statement")) {
		const statement = trimGoSpace(form.statement);
		if (statement.length === 0) return "請填寫給賣家的理由。";
		if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
			return `給賣家的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
		}
	}
	if (paths.includes("end_time") && form.untilLifted) {
		if (!measure.canExtend) return "結束時間不能晚於目前的結束時間。";
	} else if (paths.includes("end_time")) {
		const end = fromLocalInput(form.endTime);
		if (!end) return "結束時間的格式不正確。";
		if (end.getTime() <= now.getTime()) return "結束時間必須晚於現在。";
		if (isUntilLifted(measure) && !measure.canShorten) {
			return "結束時間不能早於目前的結束時間。";
		}
		if (measure.endTime) {
			const current = toLocalInput(timestampDate(measure.endTime));
			const later = form.endTime > current;
			if (later && !measure.canExtend) {
				return "結束時間不能晚於目前的結束時間。";
			}
			if (!later && !measure.canShorten) {
				return "結束時間不能早於目前的結束時間。";
			}
		}
	}
	return undefined;
}

export function buildUpdateMeasure(
	measure: Measure,
	form: UpdateForm,
	baseline: UpdateForm,
): MessageInitShape<typeof UpdateMeasureRequestSchema> {
	const paths = updatePaths(measure, form, baseline);
	if (paths.length === 0) throw new AdminError("measure.nothingChanged");
	const next: MessageInitShape<typeof MeasureSchema> = {
		id: measure.id,
		etag: measure.etag,
	};
	if (paths.includes("statement")) next.statement = trimGoSpace(form.statement);
	if (paths.includes("end_time") && !form.untilLifted) {
		const end = fromLocalInput(form.endTime);
		if (!end) throw new Error("end time is not a valid time");
		next.endTime = timestampFromDate(end);
	}
	return { measure: next, updateMask: fieldMask(MeasureSchema, paths) };
}

export type DecideKind = "appeal" | "remediation";
export const DECISION_REASON_MAX_LENGTH = 2000;

export function decideTitle(kind: DecideKind): string {
	return kind === "appeal" ? "裁定申覆" : "裁定解除請求";
}

export function decideAcceptLabel(kind: DecideKind): string {
	return kind === "appeal" ? "接受（撤銷這個措施）" : "接受（結束這個措施）";
}

export const DECIDE_REJECT_LABEL = "駁回";
export type MeasureParty = "賣家" | "買家";
export function decideReasonLabel(party: MeasureParty): string {
	return `裁定理由（${party}看得到）`;
}
export const BUYER_TAKEDOWN_ACCEPT_LABEL = "接受（撤銷隱藏）";
export const DECIDE_REVOKE_FINDINGS_LABEL =
	"一併撤銷這個措施建立的認定（引用它們的其他措施也會撤銷）";
export const REMEDIATION_REJECT_HINT =
	"駁回會計入冷卻，賣家可能要等一段時間才能再請求";

export interface DecideForm {
	accept: boolean | null;
	reason: string;
	revokeFindings: boolean;
	correction?: MessageInitShape<typeof LiftCorrectionSchema>;
}

export function validateDecision(form: DecideForm): string | undefined {
	const reason = trimGoSpace(form.reason);
	if (reason.length === 0) return "請填寫裁定理由。";
	if (goTrimmedRuneCount(reason) > DECISION_REASON_MAX_LENGTH) {
		return `裁定理由最多 ${DECISION_REASON_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function canSubmitDecision(form: DecideForm): boolean {
	return form.accept !== null && validateDecision(form) === undefined;
}

function decisionOf(form: DecideForm): MeasureRequestState {
	if (form.accept === null) throw new Error("no decision selected");
	return form.accept
		? MeasureRequestState.ACCEPTED
		: MeasureRequestState.REJECTED;
}

export function buildDecideAppeal(
	measure: Measure,
	form: DecideForm,
): MessageInitShape<typeof DecideAppealRequestSchema> {
	const appeal = measure.requests.find(
		(request) =>
			request.kind === MeasureRequestKind.APPEAL &&
			request.state === MeasureRequestState.PENDING,
	);
	return {
		requestId: appeal?.id ?? "",
		decision: decisionOf(form),
		reason: trimGoSpace(form.reason),
		revokeFindings:
			form.accept === true && form.revokeFindings && measure.canRevokeFindings,
		...(form.accept === true && form.correction
			? { correction: form.correction }
			: {}),
		etag: measure.etag,
	};
}

export function buildDecideRemediation(
	measure: Measure,
	form: DecideForm,
): MessageInitShape<typeof DecideRemediationRequestSchema> {
	return {
		measureId: measure.id,
		decision: decisionOf(form),
		reason: trimGoSpace(form.reason),
		etag: measure.etag,
	};
}

export type AdminRevokeOption = Exclude<
	AdminRevokeReason,
	AdminRevokeReason.UNSPECIFIED
>;

export const REVOKE_REASON_OPTIONS: readonly AdminRevokeOption[] =
	Object.values(AdminRevokeReason).filter(
		(value): value is AdminRevokeOption =>
			typeof value === "number" && value !== AdminRevokeReason.UNSPECIFIED,
	);

export function isRevokeOption(
	reason: AdminRevokeReason,
): reason is AdminRevokeOption {
	return REVOKE_REASON_OPTIONS.some((option) => option === reason);
}

export function buildRevoke(
	measure: Measure,
	reason: AdminRevokeReason,
	revokeFindings: boolean,
	correction?: MessageInitShape<typeof LiftCorrectionSchema>,
): MessageInitShape<typeof RevokeMeasureRequestSchema> {
	if (!isRevokeOption(reason)) {
		throw new Error("revoke reason is not a selectable value");
	}
	return {
		id: measure.id,
		reason,
		revokeFindings: revokeFindings && measure.canRevokeFindings,
		...(correction ? { correction } : {}),
		etag: measure.etag,
	};
}

export interface ScheduleForm {
	reviewBy: string;

	note: string;
}

export function noteError(value: string): string | undefined {
	const note = trimGoSpace(value);
	if (note.length === 0) return "請填寫內部註記。";
	if (goTrimmedRuneCount(note) > NOTE_MAX_LENGTH) {
		return `內部註記最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function validateSchedule(
	form: ScheduleForm,
	now: Date,
): string | undefined {
	return reviewByError(form.reviewBy, now) ?? noteError(form.note);
}

export function buildScheduleReview(
	measure: Measure,
	form: ScheduleForm,
): MessageInitShape<typeof ScheduleMeasureReviewRequestSchema> {
	const review = fromLocalInput(form.reviewBy);
	if (!review) throw new Error("review deadline is not a valid time");
	return {
		id: measure.id,
		reviewBy: timestampFromDate(review),
		note: trimGoSpace(form.note),
		etag: measure.etag,
	};
}

export function buildCreateNote(
	measureId: string,
	body: string,
): MessageInitShape<typeof CreateMeasureNoteRequestSchema> {
	return { measureId, note: { body: trimGoSpace(body) } };
}

export function submittedVersionText(
	submittedRevision: number,
	currentRevision: number,
	party: MeasureParty = "賣家",
): string {
	return `${party}提出時是第 ${submittedRevision} 版，目前是第 ${currentRevision} 版`;
}

export function revisionComparison(
	measure: Pick<Measure, "revisions" | "currentRevision">,
	submittedRevision: number,
):
	| {
			submitted: { revision: number; statement: string; endTime?: Date };
			current: { revision: number; statement: string; endTime?: Date };
	  }
	| undefined {
	if (submittedRevision === measure.currentRevision) return undefined;
	const find = (n: number) => measure.revisions.find((r) => r.revision === n);
	const submitted = find(submittedRevision);
	const current = find(measure.currentRevision);
	if (!submitted || !current) return undefined;
	const view = (r: typeof submitted) => ({
		revision: r.revision,
		statement: r.statement,
		endTime: r.endTime ? timestampDate(r.endTime) : undefined,
	});
	return { submitted: view(submitted), current: view(current) };
}

export function evidenceLinks(
	evidence: readonly Pick<Evidence, "position" | "viewUri">[],
): { label: string; href?: string }[] {
	return evidence.map((e) => ({
		label: `佐證 ${e.position + 1}`,
		href: documentSrc(e.viewUri),
	}));
}
