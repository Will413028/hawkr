import { type ErrorRef, errorRef } from "@/lib/errors/coded";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export const SUPPORT_EMAIL_MAX_LENGTH = 254;

export const CONTACT_NAME_MAX_LENGTH = 50;

export function validateEmail(value: string): ErrorRef | null {
	const v = value.trim();
	if (!v) return errorRef("contact.supportEmailRequired");
	if (!EMAIL_RE.test(v)) return errorRef("contact.emailInvalid");
	if ([...v].length > SUPPORT_EMAIL_MAX_LENGTH) {
		return errorRef("contact.supportEmailTooLong", {
			max: SUPPORT_EMAIL_MAX_LENGTH,
		});
	}
	return null;
}

export function validatePhone(value: string): ErrorRef | null {
	const v = value.trim();
	if (!v) return errorRef("contact.phoneRequired");
	const digits = v.replace(/[\s\-()]/g, "");
	if (!/^\d{8,11}$/.test(digits)) return errorRef("contact.phoneInvalid");
	return null;
}

export function validateMobile(value: string): ErrorRef | null {
	const v = value.trim();
	if (!v) return null;
	const digits = v.replace(/[\s\-()]/g, "");
	if (!/^09\d{8}$/.test(digits)) return errorRef("contact.mobileInvalid");
	return null;
}

export function validateContactName(value: string): ErrorRef | null {
	const v = value.trim();
	if (!v) return null;
	if ([...v].length > CONTACT_NAME_MAX_LENGTH) {
		return errorRef("contact.nameTooLong", { max: CONTACT_NAME_MAX_LENGTH });
	}
	return null;
}
