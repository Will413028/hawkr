import { Code, ConnectError } from "@connectrpc/connect";
import { type DefaultErrorText, errorText } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import {
	type Inquiry,
	InquiryState,
	SellerAppService,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "@/lib/connect/seller";

export type SellerInquiry = Inquiry;

type SellerClient = ReturnType<typeof sellerAppClient>;

const INQUIRIES_PAGE_SIZE = 100;

export const INQUIRY_REPLY_MAX_LENGTH = 4000;

export interface SellerInquiryList {
	inquiries: SellerInquiry[];

	pendingReplyCount: number;
}

export async function fetchMyInquiries(
	state: InquiryState = InquiryState.UNSPECIFIED,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerInquiryList> {
	const inquiries: SellerInquiry[] = [];
	let pendingReplyCount = 0;
	let pageToken = "";
	do {
		const res = await client().listMyInquiries({
			pageSize: INQUIRIES_PAGE_SIZE,
			pageToken,
			state,
		});
		inquiries.push(...res.inquiries);
		pendingReplyCount = res.pendingReplyCount;
		if (res.nextPageToken !== "" && res.nextPageToken === pageToken) {
			throw new Error("ListMyInquiries next_page_token did not advance");
		}
		pageToken = res.nextPageToken;
	} while (pageToken !== "");
	return { inquiries, pendingReplyCount };
}

export async function fetchPendingInquiryCount(
	client: () => SellerClient = sellerAppClient,
): Promise<number> {
	const res = await client().listMyInquiries({
		pageSize: 1,
		state: InquiryState.OPEN,
	});
	return res.pendingReplyCount;
}

export async function fetchMyInquiry(
	inquiryId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerInquiry> {
	const res = await client().getMyInquiry({ inquiryId });
	if (!res.inquiry) throw new Error("GetMyInquiry response has no inquiry");
	return res.inquiry;
}

export interface ReplyInput {
	body: string;

	evidenceStagedTokens: string[];
}

export async function submitInquiryReply(
	inquiryId: string,
	input: ReplyInput,
	client: () => SellerClient = sellerAppClient,
): Promise<SellerInquiry> {
	const res = await client().replyToInquiry({
		inquiryId,
		body: input.body,
		evidenceStagedTokens: input.evidenceStagedTokens,
	});
	if (!res.inquiry) throw new Error("ReplyToInquiry response has no inquiry");
	return res.inquiry;
}

export interface ReplyFieldErrors {
	body?: string;

	evidence?: string;

	evidenceByIndex: Record<number, string>;

	other?: string;
}

const EVIDENCE_ITEM_FIELD = /^evidence_staged_tokens\[(\d+)\]/;

export function replyFieldErrors(
	fields: Record<string, string>,
	message?: string,
): ReplyFieldErrors {
	const result: ReplyFieldErrors = { evidenceByIndex: {} };
	let matched = false;
	for (const [field, text] of Object.entries(fields)) {
		const item = EVIDENCE_ITEM_FIELD.exec(field);
		if (field === "body") {
			result.body = text;
			matched = true;
		} else if (field === "evidence_staged_tokens") {
			result.evidence = text;
			matched = true;
		} else if (item) {
			result.evidenceByIndex[Number(item[1])] = text;
			matched = true;
		}
	}
	if (!matched) result.other = message ?? Object.values(fields)[0];
	return result;
}

export type ReplyFailureOutcome =
	| { kind: "closed"; latest: SellerInquiry }
	| { kind: "fields"; fields: ReplyFieldErrors }
	| { kind: "message"; text: string };

export async function settleReplyFailure(
	e: unknown,
	defaults: DefaultErrorText,
	inquiryId: string,
	reload: (inquiryId: string) => Promise<SellerInquiry> = fetchMyInquiry,
): Promise<ReplyFailureOutcome> {
	const failure = submitError(
		e,
		defaults,
		SellerAppService.method.replyToInquiry,
	);
	if (ConnectError.from(e).code === Code.FailedPrecondition) {
		try {
			const latest = await reload(inquiryId);
			if (!latest.canReply) return { kind: "closed", latest };
		} catch {}
	}
	if (failure.kind === "fields") {
		return {
			kind: "fields",
			fields: replyFieldErrors(failure.fields, failure.message),
		};
	}
	return { kind: "message", text: errorText(e, defaults) };
}
