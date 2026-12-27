import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	type AuthorityOrderKind,
	AuthorityTargetNoticeKind,
	type CompleteAuthorityOrderRequestSchema,
	type CreateAuthorityOrderRequestSchema,
	type ExtendAuthorityOrderHoldRequestSchema,
	AuthorityOrderKind as Kind,
	type RecordAuthorityTargetNoticeRequestSchema,
	type RevokeAuthorityOrderRequestSchema,
	type TargetNoticeInputSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/authority_order_pb";

import { parseDate } from "@hawkr/api/proto/date";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { fromLocalInput } from "@/app/admin/merchants/[id]/measure";

export const AUTHORITY_CONFLICT_TEXT =
	"這筆來函剛被更新，頁面已重新載入；請確認最新狀態後再操作。";

export const AUTHORITY_FAILED_TEXT =
	"記下失敗，沒有寫入；請確認網路狀態後再試一次。";

export const TARGET_NOTICE_REQUIRED_TEXT = "請為每個指名的對象選擇告知的方式。";

export const ADD_TARGET_TEXT = "新增對象";
export const REMOVE_TARGET_TEXT = "移除";

export interface TargetRowForm {
	key: string;
	accountId: string;

	storeId: string;

	productIds: string;
}

export interface AuthorityOrderForm {
	agency: string;
	documentNo: string;

	receiveTime: string;
	kind: AuthorityOrderKind;
	summary: string;
	targets: readonly TargetRowForm[];

	dueTime: string;
}

export function parseProductIds(text: string): string[] {
	return text
		.split(/[,，]/u)
		.map((id) => trimGoSpace(id))
		.filter((id) => id !== "");
}

export function authorityOrderRequestKey(form: AuthorityOrderForm): string {
	return JSON.stringify([
		trimGoSpace(form.agency),
		trimGoSpace(form.documentNo),
		form.receiveTime,
		form.kind,
		trimGoSpace(form.summary),
		form.targets.map((t) => [
			trimGoSpace(t.accountId),
			t.storeId,
			parseProductIds(t.productIds),
		]),
		form.dueTime,
	]);
}

export function buildCreateAuthorityOrder(
	requestId: string,
	form: AuthorityOrderForm,
): MessageInitShape<typeof CreateAuthorityOrderRequestSchema> {
	const receive = fromLocalInput(form.receiveTime);
	const due = fromLocalInput(form.dueTime);
	return {
		requestId,
		agency: trimGoSpace(form.agency),
		documentNo: trimGoSpace(form.documentNo),
		kind: form.kind,
		summary: trimGoSpace(form.summary),
		targets: form.targets.map((t) => ({
			accountId: trimGoSpace(t.accountId),
			storeId: t.storeId,
			productIds: parseProductIds(t.productIds),
		})),
		...(receive ? { receiveTime: timestampFromDate(receive) } : {}),
		...(due ? { dueTime: timestampFromDate(due) } : {}),
	};
}

export interface NoticeForm {
	kind: AuthorityTargetNoticeKind;

	notifyTime: string;

	note: string;

	recheckDate: string;
}

export const EMPTY_NOTICE_FORM: NoticeForm = {
	kind: AuthorityTargetNoticeKind.UNSPECIFIED,
	notifyTime: "",
	note: "",
	recheckDate: "",
};

export function buildNotice(
	form: NoticeForm,
): MessageInitShape<typeof TargetNoticeInputSchema>["notice"] {
	switch (form.kind) {
		case AuthorityTargetNoticeKind.NOTIFIED: {
			const at = fromLocalInput(form.notifyTime);
			return {
				kind: form.kind,
				note: trimGoSpace(form.note),
				...(at ? { notifyTime: timestampFromDate(at) } : {}),
			};
		}
		case AuthorityTargetNoticeKind.WITHHELD: {
			const recheckDate = parseDate(form.recheckDate);
			return {
				kind: form.kind,
				note: trimGoSpace(form.note),
				...(recheckDate ? { recheckDate } : {}),
			};
		}
		default:
			return { kind: form.kind };
	}
}

export interface CompleteForm {
	resolutionSummary: string;

	provideTime: string;

	notices: readonly NoticeForm[];
}

export function emptyCompleteForm(targetCount: number): CompleteForm {
	return {
		resolutionSummary: "",
		provideTime: "",
		notices: Array.from({ length: targetCount }, () => EMPTY_NOTICE_FORM),
	};
}

export function validateComplete(form: CompleteForm): string | undefined {
	if (
		form.notices.some((n) => n.kind === AuthorityTargetNoticeKind.UNSPECIFIED)
	) {
		return TARGET_NOTICE_REQUIRED_TEXT;
	}
	return undefined;
}

export function buildComplete(
	order: { id: string; etag: string; kind: AuthorityOrderKind },
	form: CompleteForm,
): MessageInitShape<typeof CompleteAuthorityOrderRequestSchema> {
	const provide =
		order.kind === Kind.DATA_REQUEST
			? fromLocalInput(form.provideTime)
			: undefined;
	return {
		id: order.id,
		etag: order.etag,
		resolutionSummary: trimGoSpace(form.resolutionSummary),
		targetNotices: form.notices.map((notice, targetPosition) => ({
			targetPosition,
			notice: buildNotice(notice),
		})),
		...(provide ? { provideTime: timestampFromDate(provide) } : {}),
	};
}

export interface ExtendForm {
	holdUntil: string;
	reason: string;
}

export const EMPTY_EXTEND_FORM: ExtendForm = { holdUntil: "", reason: "" };

export function buildExtend(
	order: { id: string; etag: string },
	form: ExtendForm,
): MessageInitShape<typeof ExtendAuthorityOrderHoldRequestSchema> {
	const until = fromLocalInput(form.holdUntil);
	return {
		id: order.id,
		etag: order.etag,
		reason: trimGoSpace(form.reason),
		...(until ? { holdUntil: timestampFromDate(until) } : {}),
	};
}

export function buildRecordNotice(
	order: { id: string; etag: string },
	targetPosition: number,
	form: NoticeForm,
): MessageInitShape<typeof RecordAuthorityTargetNoticeRequestSchema> {
	return {
		id: order.id,
		etag: order.etag,
		targetPosition,
		notice: buildNotice(form),
	};
}

export function buildRevoke(
	order: { id: string; etag: string },
	reason: string,
): MessageInitShape<typeof RevokeAuthorityOrderRequestSchema> {
	return { id: order.id, etag: order.etag, reason: trimGoSpace(reason) };
}
