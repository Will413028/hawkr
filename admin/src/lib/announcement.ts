import type { MessageInitShape } from "@bufbuild/protobuf";
import type { CreateAnnouncementRequestSchema } from "@hawkr/api/gen/hawkr/admin/notification/v1alpha1/notification_pb";
import { NotificationAudience } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { trimGoSpace } from "@hawkr/api/text/server-text";
import { unknownText } from "./ui-text";

const AUDIENCE_TEXT: Partial<Record<NotificationAudience, string>> = {
	[NotificationAudience.BUYER]: "買家",
	[NotificationAudience.STORE]: "賣家",
};

export function audienceText(audience: NotificationAudience): string {
	return AUDIENCE_TEXT[audience] ?? unknownText();
}

export const AUDIENCE_OPTIONS: readonly NotificationAudience[] = [
	NotificationAudience.BUYER,
	NotificationAudience.STORE,
];

export interface AnnouncementForm {
	title: string;
	body: string;
	audiences: readonly NotificationAudience[];
}

export function emptyAnnouncementForm(): AnnouncementForm {
	return { title: "", body: "", audiences: AUDIENCE_OPTIONS };
}

export function announcementFormError(form: AnnouncementForm): string | null {
	if (trimGoSpace(form.title) === "" || trimGoSpace(form.body) === "") {
		return "請填入標題和內容";
	}
	if (form.audiences.length === 0) return "請至少選一個發送對象";
	return null;
}

export function toggleAudience(
	audiences: readonly NotificationAudience[],
	audience: NotificationAudience,
): NotificationAudience[] {
	return audiences.includes(audience)
		? audiences.filter((a) => a !== audience)
		: AUDIENCE_OPTIONS.filter((a) => a === audience || audiences.includes(a));
}

export interface AnnouncementAttempt {
	fingerprint: string;
	requestId: string;
}

export function announcementAttempt(
	form: AnnouncementForm,
	previous: AnnouncementAttempt | null,
	newRequestId: () => string,
): AnnouncementAttempt {
	const fingerprint = JSON.stringify([
		trimGoSpace(form.title),
		trimGoSpace(form.body),
		[...form.audiences],
	]);
	if (previous && previous.fingerprint === fingerprint) return previous;
	return { fingerprint, requestId: newRequestId() };
}

export function createAnnouncementRequest(
	form: AnnouncementForm,
	requestId: string,
): MessageInitShape<typeof CreateAnnouncementRequestSchema> {
	return {
		audiences: [...form.audiences],
		title: trimGoSpace(form.title),
		body: trimGoSpace(form.body),
		requestId,
	};
}
