import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	CaseInquiryKind,
	CaseInquiryReplyChannel,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/case_inquiry_pb";
import type {
	CreateCaseInquiryRequestSchema,
	RecordCaseInquiryReplyRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { fromLocalInput } from "@/app/admin/merchants/[id]/measure";

export const INQUIRY_FAILED_TEXT =
	"記下失敗，沒有寫入；請確認網路狀態後再試一次。";

export function inquiryEvidenceOverText(max: number): string {
	return `附件最多 ${max} 份，請移除多的檔案。`;
}

export const INQUIRY_MESSAGE_REQUIRED_TEXT = "請填寫給賣家的說明。";

export const INQUIRY_ALREADY_REPLIED_TEXT =
	"這筆詢問先前已記下回覆，這次沒有再記一筆。";

export const INQUIRY_ALREADY_WITHDRAWN_TEXT = "這筆詢問先前已撤回。";

export const INQUIRY_LATE_REPLY_TEXT =
	"結案或撤回之後才收到的回覆，請寫在案件的內部註記。";

export const CLOSE_WITH_OPEN_INQUIRY_TEXT =
	"還有一筆詢問在等賣家回覆；結案會撤回它。";

export interface InquiryForm {
	kind: CaseInquiryKind;

	message: string;

	dueTime: string;
}

export const EMPTY_INQUIRY_FORM: InquiryForm = {
	kind: CaseInquiryKind.UNSPECIFIED,
	message: "",
	dueTime: "",
};

export function validateInquiry(form: InquiryForm): string | undefined {
	if (goTrimmedRuneCount(form.message) === 0) {
		return INQUIRY_MESSAGE_REQUIRED_TEXT;
	}
	return undefined;
}

export function inquiryRequestKey(caseId: string, form: InquiryForm): string {
	return JSON.stringify([
		caseId,
		form.kind,
		trimGoSpace(form.message),
		form.dueTime,
	]);
}

export function buildCreateInquiry(
	requestId: string,
	caseId: string,
	form: InquiryForm,
): MessageInitShape<typeof CreateCaseInquiryRequestSchema> {
	const due = fromLocalInput(form.dueTime);
	return {
		requestId,
		caseId,
		kind: form.kind,
		message: trimGoSpace(form.message),
		...(due ? { dueTime: timestampFromDate(due) } : {}),
	};
}

export interface InquiryReplyForm {
	channel: CaseInquiryReplyChannel;

	receiveTime: string;
	body: string;

	files: readonly File[];
}

export function emptyReplyForm(receiveTime: string): InquiryReplyForm {
	return {
		channel: CaseInquiryReplyChannel.UNSPECIFIED,
		receiveTime,
		body: "",
		files: [],
	};
}

export function buildInquiryReply(
	inquiryId: string,
	form: InquiryReplyForm,
	evidenceTokens: readonly string[],
): MessageInitShape<typeof RecordCaseInquiryReplyRequestSchema> {
	const receive = fromLocalInput(form.receiveTime);
	return {
		id: inquiryId,
		channel: form.channel,
		body: trimGoSpace(form.body),
		evidenceTokens: [...evidenceTokens],
		...(receive ? { receiveTime: timestampFromDate(receive) } : {}),
	};
}
