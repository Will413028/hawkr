import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import {
	type ContactEmail,
	ContactEmailSource,
	IdentityAppService,
} from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { authedTransport } from "@/lib/connect/transport";
import { type ErrorRef, errorRef } from "@/lib/errors/coded";

export interface AccountContactEmail {
	email: string;

	source: "verified" | "self-entered";
}

export const CONTACT_EMAIL_MAX_LENGTH = 254;
const CONTACT_EMAIL_RE = /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/;

export function normalizeContactEmail(value: string): string {
	return value.trim().toLowerCase();
}

export function validateContactEmail(value: string): ErrorRef | null {
	const v = normalizeContactEmail(value);
	if (!v) return errorRef("contact.paymentEmailRequired");
	if (!CONTACT_EMAIL_RE.test(v)) return errorRef("contact.emailInvalid");
	if ([...v].length > CONTACT_EMAIL_MAX_LENGTH) {
		return errorRef("contact.emailTooLong", {
			max: CONTACT_EMAIL_MAX_LENGTH,
		});
	}
	return null;
}

function identityApp() {
	return createClient(IdentityAppService, authedTransport());
}

function contactOf(
	contact: ContactEmail | undefined,
): AccountContactEmail | null {
	if (!contact?.email) return null;
	switch (contact.source) {
		case ContactEmailSource.VERIFIED:
			return { email: contact.email, source: "verified" };
		case ContactEmailSource.SELF_ENTERED:
			return { email: contact.email, source: "self-entered" };
		default:
			throw new Error("unknown contact email source");
	}
}

export async function fetchContactEmail(): Promise<AccountContactEmail | null> {
	const res = await identityApp().getContactEmail({});
	return contactOf(res.contactEmail);
}

export async function setContactEmail(
	email: string,
): Promise<AccountContactEmail> {
	const res = await identityApp().setContactEmail({
		email: normalizeContactEmail(email),
	});
	const contact = contactOf(res.contactEmail);
	if (!contact) throw new Error("contact email is empty");
	return contact;
}

export function isContactEmailRequired(error: unknown): boolean {
	const e = ConnectError.from(error);
	if (e.code !== Code.FailedPrecondition) return false;
	const d = classifyError(factsFromError(e));
	return (
		d.action === "reason" && d.reason === ErrorReason.CONTACT_EMAIL_REQUIRED
	);
}
