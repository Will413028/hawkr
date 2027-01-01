import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	MeasureKind,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	type Case,
	CaseDecision,
	type CaseFinding,
	type CaseMeasure,
	CaseMeasureRelation,
	type DecideCaseRequestSchema,
	type ReportedContentSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import {
	MeasureState,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import {
	EMPTY_IMAGE_SELECTION,
	evidenceViolatingImages,
	hasImageChoice,
	IMAGE_CHOICE_REQUIRED_TEXT,
	type ImageSelection,
	type ViolatingImage,
	violatingImagesValue,
} from "@/app/admin/governance/violating-images";
import {
	fromLocalInput,
	STATEMENT_MAX_LENGTH,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { timeText } from "./case-snapshot";
import {
	actionsFor,
	categoriesFor,
	type DecideAction,
	reporterKindText,
	reporterParty,
	submissionName,
} from "./moderation-text";

export const NOTE_MAX_LENGTH = 2000;

export const DECIDE_FAILED_TEXT =
	"決定失敗，案件沒有變動；請確認網路狀態後再試一次。";
export const CASE_CONFLICT_TEXT =
	"案件剛被更新（有新的檢舉或已被處理），頁面已重新載入，請確認後再決定。";

export function canDecide(kase: Case): boolean {
	return kase.canDecide;
}

const BUYER_ACTION_KIND: Partial<Record<DecideAction, MeasureKind>> = {
	warn: MeasureKind.WARNING,
	restrict: MeasureKind.BUYER_RESTRICTION,
	ban: MeasureKind.ACCOUNT_SUSPENSION,
};

export function decideActions(
	kase: Case,
	creatableMeasureKinds: readonly MeasureKind[],
): DecideAction[] {
	return actionsFor(kase.target?.kind ?? 0).filter((action) => {
		if (action === "hide") return !!kase.buyerId;
		if (action === "takedown") return !!kase.storeId;
		const kind = BUYER_ACTION_KIND[action];
		return kind === undefined || creatableMeasureKinds.includes(kind);
	});
}

export function hasViolationRecord(
	findings: readonly CaseFinding[],
	measures: readonly CaseMeasure[],
): boolean {
	return (
		findings.some((f) => f.status === ViolationStatus.ENFORCED) ||
		measures.some(
			(m) =>
				(m.relation === CaseMeasureRelation.CREATED ||
					m.relation === CaseMeasureRelation.REUSED) &&
				m.state !== MeasureState.REVOKED &&
				m.state !== MeasureState.ENDED,
		)
	);
}

export const SUBMISSION_REQUIRED_TEXT = "請選擇下架依據的送出。";

export interface SubmissionChoice {
	key: string;
	reportId: string;
	seq: number;
	reporter: ReturnType<typeof reporterParty>;
	reporterKind: string;
	label: string;
	snapshotId: string;
	images: readonly ViolatingImage[];
}

function snapshotImages(snapshot: ReportedContentSnapshot): ViolatingImage[] {
	const { content } = snapshot;
	if (content.case === "social") {
		return evidenceViolatingImages(content.value.images);
	}
	if (content.case !== "product") return [];
	return evidenceViolatingImages([
		...content.value.gallery,
		...content.value.descriptionImages,
	]);
}

export function takedownSubmissions(
	snapshots: readonly ReportedContentSnapshot[],
): SubmissionChoice[] {
	return snapshots.flatMap((snapshot, index) => {
		const latest = snapshot.latestSubmission;
		const kind = snapshot.content.case;
		if ((kind !== "product" && kind !== "social") || !latest?.ref) return [];
		const { reportId, seq } = latest.ref;
		return [
			{
				key: `${reportId}:${seq}`,
				reportId,
				seq,
				reporter: reporterParty(latest),
				reporterKind: reporterKindText(latest),
				label: `${submissionName(seq)}・${timeText(latest.createTime)}・快照 ${index + 1}`,
				snapshotId: snapshot.id,
				images: snapshotImages(snapshot),
			},
		];
	});
}

export interface TakedownContext {
	submissions: readonly SubmissionChoice[];
	active: boolean;
}

export const NO_TAKEDOWN_CONTEXT: TakedownContext = {
	submissions: [],
	active: false,
};

export function needsSubmission(
	kase: Case,
	action: DecideForm["action"],
	takedown: TakedownContext = NO_TAKEDOWN_CONTEXT,
) {
	if (action !== "takedown") return false;
	if (kase.target?.kind === SubjectKind.PRODUCT) return true;
	return (
		kase.target?.kind === SubjectKind.POST &&
		!takedown.active &&
		takedown.submissions.some((s) => s.images.length > 0)
	);
}

export function selectableImages(
	submission: DecideForm["submission"],
	takedown: TakedownContext,
): readonly ViolatingImage[] {
	return takedown.active ? [] : (submission?.images ?? []);
}

export function needsPeriod(action: DecideAction | ""): boolean {
	return action === "restrict" || action === "ban";
}

export type PeriodKind = "" | "until" | "lifted";

export interface DecideForm {
	decision: CaseDecision;
	action: DecideAction | "";
	category: PolicyCategory;
	reason: string;
	severity: ViolationSeverity;
	period: PeriodKind;
	endTime: string;
	note: string;
	submission:
		| (Pick<SubmissionChoice, "reportId" | "seq"> &
				Partial<Pick<SubmissionChoice, "snapshotId" | "images">>)
		| null;
	images: ImageSelection;
}

export const EMPTY_DECIDE_FORM: DecideForm = {
	decision: CaseDecision.UNSPECIFIED,
	action: "",
	category: 0,
	reason: "",
	severity: ViolationSeverity.UNSPECIFIED,
	period: "",
	endTime: "",
	note: "",
	submission: null,
	images: EMPTY_IMAGE_SELECTION,
};

export function validateDecide(
	kase: Case,
	creatableMeasureKinds: readonly MeasureKind[],
	form: DecideForm,
	recorded: boolean,
	now: Date,
	takedown: TakedownContext = NO_TAKEDOWN_CONTEXT,
): string | undefined {
	if (goTrimmedRuneCount(form.note) > NOTE_MAX_LENGTH) {
		return `給檢舉人的結果說明最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	if (form.decision === CaseDecision.NO_VIOLATION) return undefined;
	if (form.decision !== CaseDecision.VIOLATION) return "請選擇決定。";
	const kind = kase.target?.kind ?? 0;
	if (form.action === "record" && recorded) return undefined;
	if (
		form.action === "" ||
		!decideActions(kase, creatableMeasureKinds).includes(form.action)
	) {
		return "請選擇處置。";
	}
	if (!categoriesFor(form.action, kind).includes(form.category)) {
		return "請選擇類別。";
	}
	const reason = trimGoSpace(form.reason);
	if (reason.length === 0) return "請填寫給作者的理由。";
	if (goTrimmedRuneCount(reason) > STATEMENT_MAX_LENGTH) {
		return `給作者的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
	}
	if (needsSubmission(kase, form.action, takedown) && !form.submission) {
		return SUBMISSION_REQUIRED_TEXT;
	}
	if (
		form.action === "takedown" &&
		!takedown.active &&
		(form.submission?.images?.length ?? 0) > 0 &&
		!hasImageChoice(form.images)
	) {
		return IMAGE_CHOICE_REQUIRED_TEXT;
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	if (!needsPeriod(form.action)) return undefined;
	if (form.period === "lifted") return undefined;
	if (form.period !== "until") return "請選擇期限。";
	if (form.endTime === "") return "請填寫到期時間。";
	const end = fromLocalInput(form.endTime);
	if (!end) return "到期時間的格式不正確。";
	if (end.getTime() <= now.getTime()) return "到期時間必須晚於現在。";
	return undefined;
}

function buyerPeriod(form: DecideForm) {
	if (form.period === "lifted") {
		return { period: { case: "untilLifted" as const, value: true } };
	}
	const end = fromLocalInput(form.endTime);
	if (!end) throw new Error("end time is not a valid time");
	return {
		period: { case: "endTime" as const, value: timestampFromDate(end) },
	};
}

export function buildDecide(
	kase: Case,
	form: DecideForm,
	takedown: TakedownContext = NO_TAKEDOWN_CONTEXT,
): MessageInitShape<typeof DecideCaseRequestSchema> {
	const note = trimGoSpace(form.note);
	const base = {
		id: kase.id,
		etag: kase.etag,
		decision: form.decision,
		...(note ? { note } : {}),
	};
	if (form.decision !== CaseDecision.VIOLATION) return base;
	const { action, category, severity } = form;
	const reason = trimGoSpace(form.reason);
	if (action === "" || action === "record") return base;
	if (action === "hide") {
		return {
			...base,
			measure: {
				reason,
				target: {
					case: "buyerContentTakedown",
					value: { category, severity },
				},
			},
		};
	}
	if (action === "takedown") {
		return {
			...base,
			measure: {
				reason,
				target: {
					case: "contentTakedown",
					value: {
						category,
						severity,
						...(form.submission
							? {
									submission: {
										reportId: form.submission.reportId,
										seq: form.submission.seq,
									},
									...(form.submission.snapshotId
										? { snapshotId: form.submission.snapshotId }
										: {}),
								}
							: {}),
						...(!takedown.active && (form.submission?.images?.length ?? 0) > 0
							? { violatingImages: violatingImagesValue(form.images) }
							: {}),
					},
				},
			},
		};
	}
	const kind =
		action === "warn"
			? { case: "warning" as const, value: {} }
			: action === "restrict"
				? { case: "restriction" as const, value: buyerPeriod(form) }
				: { case: "suspension" as const, value: buyerPeriod(form) };
	return {
		...base,
		measure: {
			reason,
			target: { case: "buyer", value: { category, severity, kind } },
		},
	};
}
