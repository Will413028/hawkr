import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AdminRevokeReason,
	type CreateMeasureRequestSchema,
	LinkedIdentity,
	type Measure,
	MeasureKind,
	type TerminationInputSchema,
	type TerminationOption,
	TerminationViolationRequirement,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	MeasureBasis,
	MeasureState,
	RevokeReason,
	RiskGround,
	type TerminationGround,
	type ViolationSeverity,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { MeasureKind as SellerMeasureKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import {
	adminModerationMeasureKindLabel,
	moderationMeasureBasis,
	moderationMeasureState,
	moderationRevokeReason,
	moderationRiskGround,
	moderationTerminationGround,
	moderationViolationSeverity,
	sellerMeasureAppealDeadline,
} from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";
import { caseActionText } from "@/app/admin/moderation/moderation-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown, unknownText } from "@/lib/ui-text";

export const RISK_GROUND_OPTIONS: readonly RiskGround[] = [
	RiskGround.TRANSACTION,
	RiskGround.FOOD_SAFETY,
	RiskGround.FRAUD,
	RiskGround.PERSONAL_DATA,
	RiskGround.INFRINGEMENT,
	RiskGround.SECURITY,
	RiskGround.FULFILLMENT,
	RiskGround.EXTERNAL_ORDER,
];

export function riskGroundLabel(ground: RiskGround): string {
	return staffTextOrUnknown(moderationRiskGround(ground));
}

const STATE_VARIANT: Readonly<
	Partial<Record<MeasureState, "danger" | "warning" | "gray">>
> = {
	[MeasureState.ISSUED]: "warning",
	[MeasureState.SCHEDULED]: "warning",
	[MeasureState.ACTIVE]: "danger",
	[MeasureState.ENDED]: "gray",
	[MeasureState.REVOKED]: "gray",
};

const SELLER_KIND: Readonly<Partial<Record<MeasureKind, SellerMeasureKind>>> = {
	[MeasureKind.WARNING]: SellerMeasureKind.WARNING,
	[MeasureKind.SUSPENSION]: SellerMeasureKind.SUSPENSION,
	[MeasureKind.TERMINATION]: SellerMeasureKind.TERMINATION,
	[MeasureKind.CONTENT_TAKEDOWN]: SellerMeasureKind.CONTENT_TAKEDOWN,
	[MeasureKind.ACCOUNT_SUSPENSION]: SellerMeasureKind.SUSPENSION,
};

export function measureStateBadge(
	state: MeasureState,
	kind: MeasureKind,
): { label: string; variant: "danger" | "warning" | "gray" } {
	return {
		label: staffTextOrUnknown(
			moderationMeasureState(state, {
				kind: SELLER_KIND[kind] ?? SellerMeasureKind.UNSPECIFIED,
			}),
		),
		variant: STATE_VARIANT[state] ?? "gray",
	};
}

export function measureBasisLabel(basis: MeasureBasis): string {
	return staffTextOrUnknown(moderationMeasureBasis(basis));
}

export function measureBasisText(
	measure: Pick<
		Measure,
		"kind" | "basis" | "riskGround" | "terminationGround"
	> &
		Partial<Pick<Measure, "buyerId">>,
): string {
	const kindMessage = adminModerationMeasureKindLabel(measure.kind);
	const basisMessage = moderationMeasureBasis(measure.basis);
	if (kindMessage === undefined || basisMessage === undefined) {
		return unknownText();
	}
	const kind = isBuyerTakedown(measure)
		? caseActionText("hide")
		: formatStaff(kindMessage);
	const basis = formatStaff(basisMessage);
	if (measure.kind === MeasureKind.TERMINATION) {
		return `${kind}・${basis}：${terminationGroundLabel(measure.terminationGround)}`;
	}
	switch (measure.basis) {
		case MeasureBasis.RISK:
			return `${kind}・${basis}：${riskGroundLabel(measure.riskGround)}`;
		case MeasureBasis.VIOLATION:
			return `${kind}・${basis}`;
		case MeasureBasis.CONTRACT:
			return measure.kind === MeasureKind.CONTENT_TAKEDOWN
				? `${kind}・${basis}`
				: unknownText();
		default:
			return unknownText();
	}
}

export function violationSeverityText(severity: ViolationSeverity): string {
	return staffTextOrUnknown(moderationViolationSeverity(severity));
}

export function isBuyerTakedown(
	measure: Pick<Measure, "kind"> & Partial<Pick<Measure, "buyerId">>,
): boolean {
	return measure.kind === MeasureKind.CONTENT_TAKEDOWN && !!measure.buyerId;
}

export function measureKindLabel(kind: MeasureKind, buyerId = ""): string {
	if (isBuyerTakedown({ kind, buyerId })) return caseActionText("hide");
	return staffTextOrUnknown(adminModerationMeasureKindLabel(kind));
}

export function availableTerminationOptions(
	available: readonly TerminationOption[],
): TerminationOption[] {
	return available.filter(
		(option) => moderationTerminationGround(option.ground) !== undefined,
	);
}

export interface TerminationAvailability {
	canCreate: boolean;

	options: TerminationOption[];
}

export function terminationAvailability(
	detail:
		| {
				canCreateTermination: boolean;
				availableTerminations: readonly TerminationOption[];
		  }
		| undefined,
): TerminationAvailability {
	const options = detail
		? availableTerminationOptions(detail.availableTerminations)
		: [];
	return {
		canCreate: detail?.canCreateTermination === true && options.length > 0,
		options,
	};
}

export function terminationGroundLabel(ground: TerminationGround): string {
	return staffTextOrUnknown(moderationTerminationGround(ground));
}

export const LINKED_IDENTITY_LABEL: Record<
	Exclude<LinkedIdentity, LinkedIdentity.UNSPECIFIED>,
	string
> = {
	[LinkedIdentity.UBN]: "統編",
	[LinkedIdentity.BANK_ACCOUNT]: "銀行帳號",
};

export function linkedIdentityLabel(identity: LinkedIdentity): string {
	return (
		(LINKED_IDENTITY_LABEL as Partial<Record<LinkedIdentity, string>>)[
			identity
		] ?? unknownText()
	);
}

export function appealDeadlineText(
	measure: Pick<Measure, "appealDeadlineTime">,
): string | undefined {
	if (!measure.appealDeadlineTime) return undefined;
	return formatStaff(
		sellerMeasureAppealDeadline({
			deadline: formatDateTimeShort(timestampDate(measure.appealDeadlineTime)),
		}),
	);
}

export function endTimeText(
	measure: Pick<Measure, "endTime" | "reviewBy">,
): string | undefined {
	if (measure.endTime)
		return formatDateTimeShort(timestampDate(measure.endTime));
	return measure.reviewBy ? "未定（由平台定期複審）" : undefined;
}

export function revokeReasonLabel(reason: RevokeReason): string {
	return staffTextOrUnknown(moderationRevokeReason(reason));
}

const ADMIN_REVOKE_REASON_TO_REVOKE_REASON: Record<
	Exclude<AdminRevokeReason, AdminRevokeReason.UNSPECIFIED>,
	RevokeReason
> = {
	[AdminRevokeReason.ADMIN_CORRECTION]: RevokeReason.ADMIN_CORRECTION,
	[AdminRevokeReason.EXTERNAL_DECISION]: RevokeReason.EXTERNAL_DECISION,
	[AdminRevokeReason.OTHER]: RevokeReason.OTHER,
};

export function adminRevokeReasonLabel(reason: AdminRevokeReason): string {
	const mapped = (
		ADMIN_REVOKE_REASON_TO_REVOKE_REASON as Partial<
			Record<AdminRevokeReason, RevokeReason>
		>
	)[reason];
	return mapped === undefined ? unknownText() : revokeReasonLabel(mapped);
}

export function revokeDetailText(
	measure: Pick<Measure, "state" | "revokeTime" | "revokeReason">,
): string | undefined {
	if (measure.state !== MeasureState.REVOKED) return undefined;
	const time = measure.revokeTime
		? formatDateTimeShort(timestampDate(measure.revokeTime))
		: "-";
	return `${time}・${revokeReasonLabel(measure.revokeReason)}`;
}

export const STATEMENT_MAX_LENGTH = 2000;
export const NOTE_MAX_LENGTH = 2000;

export const REVIEW_DEFAULT_DAYS = 7;
export const REVIEW_MAX_DAYS = 30;

export const DAY_MS = 24 * 60 * 60 * 1000;

export function defaultReviewBy(now: Date): Date {
	return new Date(now.getTime() + REVIEW_DEFAULT_DAYS * DAY_MS);
}

export function toLocalInput(date: Date): string {
	return formatDateTimeShort(date).replace(/\//gu, "-").replace(" ", "T");
}

export function toLocalInputSeconds(date: Date): string {
	const seconds = Math.floor((date.getTime() % 60000) / 1000);
	return `${toLocalInput(date)}:${String(seconds).padStart(2, "0")}`;
}

export function fromLocalInput(value: string): Date | undefined {
	const match = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2})(:\d{2})?$/u.exec(value);
	if (!match) return undefined;
	const ms = Date.parse(`${match[1]}${match[2] ?? ":00"}+08:00`);
	return Number.isNaN(ms) ? undefined : new Date(ms);
}

export function sortedIds(ids: readonly string[]): string[] {
	return [...ids].sort();
}

export function caseField(caseId: string | undefined): {
	caseId?: string;
} {
	return caseId ? { caseId } : {};
}

export function sourceAuthorityOrderField(
	sourceAuthorityOrderId: string | undefined,
): { sourceAuthorityOrderId?: string } {
	return sourceAuthorityOrderId ? { sourceAuthorityOrderId } : {};
}

export function sourceAuthorityOrderNote(documentNo: string): string {
	return `這個措施會記為主管機關來函 ${documentNo} 導出的措施。`;
}

export interface RiskMeasureForm {
	ground: RiskGround;

	statement: string;

	endTime: string;

	reviewBy: string;

	note: string;

	sourceAuthorityOrderId?: string;
}

export function reviewByError(
	value: string,
	now: Date,
	resend = false,
): string | undefined {
	if (value === "") return "請填寫複審期限。";
	const review = fromLocalInput(value);
	if (!review) return "複審期限的格式不正確。";
	if (!resend && review.getTime() <= now.getTime()) {
		return "複審期限必須晚於現在。";
	}
	if (!resend && review.getTime() > now.getTime() + REVIEW_MAX_DAYS * DAY_MS) {
		return `複審期限最多為現在起 ${REVIEW_MAX_DAYS} 天。`;
	}
	return undefined;
}

export function validateRiskMeasure(
	form: RiskMeasureForm,
	now: Date,
	resend = false,
): string | undefined {
	if (!RISK_GROUND_OPTIONS.includes(form.ground)) return "請選擇風險類型。";
	const statement = trimGoSpace(form.statement);
	if (statement.length === 0) return "請填寫給賣家的理由。";
	if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
		return `給賣家的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
	}
	if (form.endTime !== "") {
		const end = fromLocalInput(form.endTime);
		if (!end) return "結束時間的格式不正確。";
		if (!resend && end.getTime() <= now.getTime()) {
			return "結束時間必須晚於現在。";
		}
	}
	const reviewError = reviewByError(form.reviewBy, now, resend);
	if (reviewError) return reviewError;
	const note = trimGoSpace(form.note);
	if (note.length === 0) return "請填寫內部註記。";
	if (goTrimmedRuneCount(note) > NOTE_MAX_LENGTH) {
		return `內部註記最多 ${NOTE_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export function buildCreateRiskMeasure(
	requestId: string,
	storeId: string,
	form: RiskMeasureForm,
): MessageInitShape<typeof CreateMeasureRequestSchema> {
	const review = fromLocalInput(form.reviewBy);
	if (!review) throw new Error("review deadline is not a valid time");
	const end = form.endTime === "" ? undefined : fromLocalInput(form.endTime);
	if (form.endTime !== "" && !end)
		throw new Error("end time is not a valid time");
	return {
		requestId,
		subject: { case: "storeId" as const, value: storeId },
		statement: trimGoSpace(form.statement),
		note: trimGoSpace(form.note),
		...sourceAuthorityOrderField(form.sourceAuthorityOrderId),
		measure: {
			case: "suspension",
			value: {
				basis: { case: "risk", value: { ground: form.ground } },
				endTime: end ? timestampFromDate(end) : undefined,
				reviewBy: timestampFromDate(review),
			},
		},
	};
}

export type TerminationChoice =
	| {
			from: "available";
			option: TerminationOption;

			citedFindingIds: readonly string[];
	  }
	| { from: "linked"; option: TerminationOption; sourceMeasureId: string };

export interface TerminationForm {
	choice: TerminationChoice | undefined;

	statement: string;

	note: string;

	caseId?: string;

	sourceAuthorityOrderId?: string;

	cancelOverride?: boolean;
}

export const CANCEL_UNSHIPPED_LABEL = "取消未出貨的訂單並退款";

export const CANCEL_UNSHIPPED_NOTE =
	"不勾選時由賣家出貨，逾期未出貨會自動取消。";

export function cancelUnshippedChecked(
	choice: TerminationChoice | undefined,
	override: boolean | undefined,
	sourceCancels: boolean,
): boolean {
	if (override !== undefined) return override;
	if (!choice) return false;
	return choice.from === "linked"
		? sourceCancels
		: choice.option.cancelUnshippedOrdersDefault;
}

export type ReadyTerminationForm = Omit<TerminationForm, "choice"> & {
	choice: TerminationChoice;
};

function citedFindingIdsToSend(choice: TerminationChoice): readonly string[] {
	if (choice.from !== "available") return [];
	switch (choice.option.violationRequirement) {
		case TerminationViolationRequirement.REQUIRED:
		case TerminationViolationRequirement.OPTIONAL:
			return choice.citedFindingIds;
		default:
			return [];
	}
}

export function citedFindingsFieldFor(
	option: TerminationOption,
): { required: boolean; emptyText: string; noteText: string } | undefined {
	switch (option.violationRequirement) {
		case TerminationViolationRequirement.REQUIRED:
			return {
				required: true,
				emptyText: "這個帳號沒有生效中的認定，無法以這個事由終止。",
				noteText: "至少選一筆。",
			};
		case TerminationViolationRequirement.OPTIONAL:
			return {
				required: false,
				emptyText: "這個帳號沒有生效中的認定。",
				noteText: "選填。",
			};
		default:
			return undefined;
	}
}

export type TerminationValidation =
	| { error: string; form?: undefined }
	| { error?: undefined; form: ReadyTerminationForm };

export function validateTermination(
	form: TerminationForm,
): TerminationValidation {
	const { choice } = form;
	if (!choice) return { error: "請選擇終止事由。" };
	if (
		choice.option.violationRequirement ===
			TerminationViolationRequirement.REQUIRED &&
		citedFindingIdsToSend(choice).length === 0
	) {
		return { error: "請選擇依據的認定。" };
	}
	const statement = trimGoSpace(form.statement);
	if (statement.length === 0) return { error: "請填寫給賣家的理由。" };
	if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
		return { error: `給賣家的理由最多 ${STATEMENT_MAX_LENGTH} 字。` };
	}
	const note = trimGoSpace(form.note);
	if (note.length === 0) return { error: "請填寫內部註記。" };
	if (goTrimmedRuneCount(note) > NOTE_MAX_LENGTH) {
		return { error: `內部註記最多 ${NOTE_MAX_LENGTH} 字。` };
	}
	return { form: { ...form, choice } };
}

export function buildCreateTermination(
	requestId: string,
	storeId: string,
	form: ReadyTerminationForm,
): MessageInitShape<typeof CreateMeasureRequestSchema> {
	const { choice } = form;
	const termination: MessageInitShape<typeof TerminationInputSchema> = {
		ground: choice.option.ground,
	};
	const cited = citedFindingIdsToSend(choice);
	if (cited.length > 0) {
		termination.violation = { citedFindingIds: sortedIds(cited) };
	}
	if (choice.from === "linked") {
		termination.sourceMeasureId = choice.sourceMeasureId;
	}
	if (form.cancelOverride !== undefined) {
		termination.cancelUnshippedOrders = form.cancelOverride;
	}
	return {
		requestId,
		subject: { case: "storeId" as const, value: storeId },
		statement: trimGoSpace(form.statement),
		note: trimGoSpace(form.note),
		...(cited.length > 0 ? caseField(form.caseId) : {}),
		...sourceAuthorityOrderField(form.sourceAuthorityOrderId),
		measure: { case: "termination", value: termination },
	};
}

export function terminationRequestKey(
	storeId: string,
	form: ReadyTerminationForm,
): string {
	const { choice } = form;
	return JSON.stringify([
		storeId,
		choice.option.ground,
		trimGoSpace(form.statement),
		trimGoSpace(form.note),
		sortedIds(citedFindingIdsToSend(choice)),
		choice.from === "linked" ? choice.sourceMeasureId : "",
		form.caseId ?? "",
		form.sourceAuthorityOrderId ?? "",
		form.cancelOverride ?? null,
	]);
}

export const TERMINATION_COMMON_TEXT =
	"未結訂單完成後店家會關閉。終止生效後 6 個月內撤銷或申覆成立，可恢復同一家店；之後只能撤銷紀錄。";

export function terminationExplanation(
	option: TerminationOption | undefined,
): string[] {
	if (!option) return [];
	const lead = option.explanation?.message;
	return [...(lead ? [lead] : []), TERMINATION_COMMON_TEXT];
}

export function scheduledTerminationText(
	measures: readonly Pick<Measure, "kind" | "state" | "period">[],
): string | undefined {
	let earliest: Date | undefined;
	for (const m of measures) {
		if (
			m.kind !== MeasureKind.TERMINATION ||
			m.state !== MeasureState.SCHEDULED ||
			!m.period?.startTime
		) {
			continue;
		}
		const start = timestampDate(m.period.startTime);
		if (!earliest || start.getTime() < earliest.getTime()) earliest = start;
	}
	return earliest ? `預定終止：${formatDateTimeShort(earliest)}` : undefined;
}

export function requestKey(storeId: string, form: RiskMeasureForm): string {
	return JSON.stringify([
		storeId,
		form.ground,
		trimGoSpace(form.statement),
		form.endTime,
		form.reviewBy,
		trimGoSpace(form.note),
		form.sourceAuthorityOrderId ?? "",
	]);
}

export const MEASURE_CONFLICT_TEXT =
	"這個措施剛被更新，頁面已重新載入；請確認最新狀態後再操作。";

export function terminationCreatedText(
	measure: Pick<Measure, "period"> | undefined,
): string {
	const start = measure?.period?.startTime;
	return start
		? `已建立終止合作，生效時間：${formatDateTimeShort(timestampDate(start))}。`
		: "已建立終止合作。";
}
