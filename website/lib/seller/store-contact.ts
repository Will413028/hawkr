import type { StoreField } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerStoreField } from "@hawkr/ui-text/keys";
import { type ErrorRef, errorRef } from "../errors/coded";
import { optionalText, type UiText } from "../i18n/ui-text";
import type { CertificationSectionId, MissingItem } from "./kyc";
import {
	validateContactName,
	validateEmail,
	validateMobile,
} from "./validators";

export interface StoreContact {
	contactName: string;
	contactMobile: string;
	supportEmail: string;
}

export const EMPTY_STORE_CONTACT: StoreContact = {
	contactName: "",
	contactMobile: "",
	supportEmail: "",
};

export type StoreContactError = ErrorRef | string | null;

export interface StoreContactErrors {
	nameErr: StoreContactError;
	mobileErr: StoreContactError;
	emailErr: StoreContactError;
}

export function storeContactErrorText(
	refText: (ref: ErrorRef) => string,
	error: StoreContactError,
): string | null {
	return error === null || typeof error === "string" ? error : refText(error);
}

export function storeContactErrors(contact: StoreContact): StoreContactErrors {
	return {
		nameErr: contact.contactName
			? validateContactName(contact.contactName)
			: null,
		mobileErr: contact.contactMobile
			? validateMobile(contact.contactMobile)
			: null,
		emailErr: contact.supportEmail ? validateEmail(contact.supportEmail) : null,
	};
}

export function hasStoreContactErrors(errors: StoreContactErrors): boolean {
	return (
		errors.nameErr !== null ||
		errors.mobileErr !== null ||
		errors.emailErr !== null
	);
}

export function storeFieldLabel(
	ut: UiText,
	field: StoreField,
): string | undefined {
	return optionalText(ut, sellerStoreField(field));
}

export function isKnownStoreField(field: StoreField): boolean {
	return sellerStoreField(field) !== undefined;
}

const CONTACT_FIELD_OF_PATH: Record<string, keyof StoreContactErrors> = {
	"store.contact_name": "nameErr",
	"store.contact_mobile": "mobileErr",
	"store.support_email": "emailErr",
};

export function storeContactServerErrors(
	fields: Record<string, string>,
): StoreContactErrors {
	const out: StoreContactErrors = {
		nameErr: null,
		mobileErr: null,
		emailErr: null,
	};
	for (const [path, message] of Object.entries(fields)) {
		const key = CONTACT_FIELD_OF_PATH[path];
		if (key) out[key] = message;
	}
	return out;
}

export function storeMissingItemsOf(
	ut: UiText,
	missing: readonly StoreField[],
	sectionId: CertificationSectionId = "other",
): MissingItem[] {
	const out: MissingItem[] = [];
	for (const field of missing) {
		const label = storeFieldLabel(ut, field);
		if (label) out.push({ sectionId, label });
	}
	return out;
}

export function submitPreconditionMessage(
	ut: UiText,
	refText: (ref: ErrorRef) => string,
	missing: readonly StoreField[],
	serverMessage: string,
): string {
	const items = storeMissingItemsOf(ut, missing);
	return items.length > 0
		? refText(
				errorRef("certification.missingFields", {
					fields: items
						.map((item) => item.label)
						.join(refText(errorRef("certification.listSeparator"))),
				}),
			)
		: serverMessage;
}
