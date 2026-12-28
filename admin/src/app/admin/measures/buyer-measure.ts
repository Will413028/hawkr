import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	type CreateMeasureRequestSchema,
	MeasureKind,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import {
	caseField,
	fromLocalInput,
	STATEMENT_MAX_LENGTH,
} from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { COMMUNITY_ASSESSABLE_CATEGORIES } from "@/lib/policy-category";

export const BUYER_MEASURE_KINDS: readonly MeasureKind[] = [
	MeasureKind.WARNING,
	MeasureKind.BUYER_RESTRICTION,
	MeasureKind.ACCOUNT_SUSPENSION,
];

export const BUYER_MEASURE_CREATED_TEXT = "已建立處分。";

export type BuyerPeriodChoice = "" | "until" | "lifted";

export interface BuyerMeasureForm {
	kind: MeasureKind;
	category: PolicyCategory;
	severity: ViolationSeverity;
	period: BuyerPeriodChoice;
	endTime: string;
	statement: string;
}

export function buyerKindOptions(
	creatable: readonly MeasureKind[],
): MeasureKind[] {
	return BUYER_MEASURE_KINDS.filter((kind) => creatable.includes(kind));
}

export function hasPeriod(kind: MeasureKind): boolean {
	return (
		kind === MeasureKind.BUYER_RESTRICTION ||
		kind === MeasureKind.ACCOUNT_SUSPENSION
	);
}

export function buyerMeasureRequestKey(
	buyerId: string,
	caseId: string | undefined,
	form: BuyerMeasureForm,
): string {
	return JSON.stringify([buyerId, caseId ?? "", form]);
}

export function validateBuyerMeasure(
	form: BuyerMeasureForm,
	creatable: readonly MeasureKind[],
	now: Date,
	resend = false,
): string | undefined {
	if (!buyerKindOptions(creatable).includes(form.kind)) return "請選擇種類。";
	if (!COMMUNITY_ASSESSABLE_CATEGORIES.includes(form.category)) {
		return "請選擇類別。";
	}
	if (!VIOLATION_SEVERITY_OPTIONS.includes(form.severity)) {
		return "請選擇嚴重度。";
	}
	const statement = trimGoSpace(form.statement);
	if (statement.length === 0) return "請填寫給買家的理由。";
	if (goTrimmedRuneCount(statement) > STATEMENT_MAX_LENGTH) {
		return `給買家的理由最多 ${STATEMENT_MAX_LENGTH} 字。`;
	}
	if (!hasPeriod(form.kind) || form.period === "lifted") return undefined;
	if (form.period !== "until") return "請選擇期限。";
	if (form.endTime === "") return "請填寫到期時間。";
	const end = fromLocalInput(form.endTime);
	if (!end) return "到期時間的格式不正確。";
	if (!resend && end.getTime() <= now.getTime()) {
		return "到期時間必須晚於現在。";
	}
	return undefined;
}

function periodOf(form: BuyerMeasureForm) {
	if (form.period === "lifted") {
		return { period: { case: "untilLifted" as const, value: true } };
	}
	const end = form.period === "until" && fromLocalInput(form.endTime);
	if (!end) throw new Error("no period selected");
	return {
		period: { case: "endTime" as const, value: timestampFromDate(end) },
	};
}

function kindOf(form: BuyerMeasureForm) {
	switch (form.kind) {
		case MeasureKind.WARNING:
			return { case: "warning" as const, value: {} };
		case MeasureKind.BUYER_RESTRICTION:
			return { case: "restriction" as const, value: periodOf(form) };
		case MeasureKind.ACCOUNT_SUSPENSION:
			return { case: "suspension" as const, value: periodOf(form) };
		default:
			throw new Error("not a buyer measure kind");
	}
}

export function buildCreateBuyerMeasure(
	requestId: string,
	buyerId: string,
	caseId: string | undefined,
	form: BuyerMeasureForm,
): MessageInitShape<typeof CreateMeasureRequestSchema> {
	return {
		requestId,
		subject: { case: "buyerId", value: buyerId },
		statement: trimGoSpace(form.statement),
		...caseField(caseId),
		measure: {
			case: "buyer",
			value: {
				category: form.category,
				severity: form.severity,
				kind: kindOf(form),
			},
		},
	};
}
