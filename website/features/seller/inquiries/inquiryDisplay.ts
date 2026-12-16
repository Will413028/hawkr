import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import {
	InquiryReplyChannel,
	InquiryState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { ChipColor } from "@/components/ui/Chip";
import type { SellerInquiry } from "@/lib/seller/inquiries";

export const INQUIRIES_PATH = "/seller/inquiries";

export function inquiryHref(inquiry: Pick<SellerInquiry, "id">): string {
	return `${INQUIRIES_PATH}/${encodeURIComponent(inquiry.id)}`;
}

export function inquiryStateColor(state: InquiryState): ChipColor {
	switch (state) {
		case InquiryState.OPEN:
			return "warning";
		case InquiryState.REPLIED:
			return "success";
		default:
			return "default";
	}
}

export function replyIsOffSystem(inquiry: SellerInquiry): boolean {
	return (
		inquiry.reply !== undefined &&
		inquiry.reply.channel !== InquiryReplyChannel.SELLER_CENTER
	);
}

export type InquiryDeadline =
	| { kind: "none" }
	| { kind: "due"; due: Date }
	| { kind: "overdue"; due: Date };

export function inquiryDeadline(
	inquiry: Pick<SellerInquiry, "state" | "replyDeadline">,
	now: Date,
): InquiryDeadline {
	const dueTime: Timestamp | undefined = inquiry.replyDeadline?.dueTime;
	if (inquiry.state !== InquiryState.OPEN || dueTime === undefined) {
		return { kind: "none" };
	}
	const due = timestampDate(dueTime);
	return now.getTime() > due.getTime()
		? { kind: "overdue", due }
		: { kind: "due", due };
}

export type InquiryFilter = "all" | "open" | "replied" | "withdrawn";

export const INQUIRY_FILTERS: readonly InquiryFilter[] = [
	"all",
	"open",
	"replied",
	"withdrawn",
];

export function inquiryFilterState(filter: InquiryFilter): InquiryState {
	switch (filter) {
		case "open":
			return InquiryState.OPEN;
		case "replied":
			return InquiryState.REPLIED;
		case "withdrawn":
			return InquiryState.WITHDRAWN;
		default:
			return InquiryState.UNSPECIFIED;
	}
}

export type InquiryBody = "form" | "replied" | "withdrawn" | "readonly";

export function inquiryBody(inquiry: SellerInquiry): InquiryBody {
	if (inquiry.canReply) return "form";
	if (inquiry.state === InquiryState.REPLIED && inquiry.reply) return "replied";
	if (inquiry.state === InquiryState.WITHDRAWN) return "withdrawn";
	return "readonly";
}
