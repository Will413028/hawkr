import type { MessageInitShape } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import { factsFromError } from "@hawkr/api/connect/errors";
import {
	type LiftCorrectionSchema,
	LiftReason,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";

export const LIFT_REASON_LEGEND = "解除原因";
export const SAME_IMAGE_CONFIRM_LABEL = "我確認以上都是同一張沒有問題的圖";
export const SAMPLE_IMAGE_GONE_TEXT = "圖片已無法取得";
export const NO_SAMPLES_TEXT = "樣本已不存在，只會記住這張圖沒有問題。";
export const MANUAL_SOURCES_TEXT =
	"以下處分是由管理員直接下架，不會自動解除，請逐一檢查。";
export const CLEARED_MEASURE_TEXT =
	"選定的違規圖片都已判定沒有問題，請檢查這個處分是否要解除。";
export const SAMPLES_CHANGED_TEXT = "樣本清單已變更，請重新確認。";

export const LIFT_REASON_OPTIONS = [
	LiftReason.NO_VIOLATION,
	LiftReason.WRONG_SAMPLE,
] as const;

export interface LiftForm {
	reason: LiftReason;
	seenSampleIds: readonly string[] | null;
}

export const EMPTY_LIFT_FORM: LiftForm = {
	reason: LiftReason.UNSPECIFIED,
	seenSampleIds: null,
};

export function liftFormReady(form: LiftForm): boolean {
	if (form.reason === LiftReason.UNSPECIFIED) return false;
	return form.reason !== LiftReason.WRONG_SAMPLE || form.seenSampleIds !== null;
}

export function liftCorrection(
	form: LiftForm,
): MessageInitShape<typeof LiftCorrectionSchema> {
	return {
		reason: form.reason,
		seenSampleIds:
			form.reason === LiftReason.WRONG_SAMPLE
				? [...(form.seenSampleIds ?? [])]
				: [],
	};
}

export function isSamplesChanged(caught: unknown): boolean {
	return factsFromError(ConnectError.from(caught)).fieldErrors.some((error) =>
		error.field.endsWith("seen_sample_ids"),
	);
}
