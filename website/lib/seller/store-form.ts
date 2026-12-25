import type { Store } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { areaNames, formatPostalAddress } from "@hawkr/twaddr/postal-address";
import { addressLineOf } from "../addresses/postal";
import { type ErrorRef, errorRef } from "../errors/coded";
import type { StoreUpdate } from "./repo";
import { SELLER_COUNTRY_REGION_CODE } from "./seller-region";
import {
	type StoreContact,
	type StoreContactErrors,
	storeContactErrors,
} from "./store-contact";

export interface StoreForm {
	storeName: string;
	description: string;
	contactPhone: string;
	contactName: string;
	contactMobile: string;
	supportEmail: string;

	countyCode: string;
	locality: string;
	addressLine: string;
	prize: string;
	websiteUrl: string;
}

export type StoreChanges = Omit<StoreUpdate, "etag">;

export function storeFormOf(store: Store | undefined): StoreForm {
	const locality = store?.address?.locality ?? "";
	return {
		storeName: store?.storeName ?? "",
		description: store?.description ?? "",
		contactPhone: store?.contactPhone ?? "",
		contactName: store?.contactName ?? "",
		contactMobile: store?.contactMobile ?? "",
		supportEmail: store?.supportEmail ?? "",
		countyCode: store?.address?.administrativeArea ?? "",
		locality,
		addressLine: addressLineOf(store?.address),
		prize: store?.prize ?? "",
		websiteUrl: store?.websiteUrl ?? "",
	};
}

export function storeFormChanges(
	form: StoreForm,
	baseline: StoreForm,
): StoreChanges {
	const changes: StoreChanges = {};
	if (form.storeName !== baseline.storeName) changes.storeName = form.storeName;
	if (form.description !== baseline.description) {
		changes.description = form.description;
	}
	if (form.contactPhone !== baseline.contactPhone) {
		changes.contactPhone = form.contactPhone;
	}
	if (form.contactName !== baseline.contactName) {
		changes.contactName = form.contactName;
	}
	if (form.contactMobile !== baseline.contactMobile) {
		changes.contactMobile = form.contactMobile;
	}
	if (form.supportEmail !== baseline.supportEmail) {
		changes.supportEmail = form.supportEmail;
	}
	if (form.prize !== baseline.prize) changes.prize = form.prize;
	if (form.websiteUrl !== baseline.websiteUrl) {
		changes.websiteUrl = form.websiteUrl;
	}
	if (
		form.locality !== baseline.locality ||
		form.addressLine !== baseline.addressLine
	) {
		if (form.locality) {
			changes.address = {
				administrativeArea: form.countyCode,
				locality: form.locality,
				addressLine: form.addressLine,
			};
		} else if (form.addressLine === "") {
			changes.address = null;
		}
	}
	return changes;
}

export function storeChangesFromKyc(
	store: Store | undefined,
	draft: {
		contact: StoreContact;
		address: { countyCode: string; locality: string; detail: string };
	},
): StoreChanges {
	const baseline = storeFormOf(store);
	return storeFormChanges(
		{
			...baseline,
			contactName: draft.contact.contactName.trim(),
			contactMobile: draft.contact.contactMobile.trim(),
			supportEmail: draft.contact.supportEmail.trim(),
			countyCode: draft.address.countyCode,
			locality: draft.address.locality,
			addressLine: draft.address.detail.trim(),
		},
		baseline,
	);
}

const ADDRESS_INCOMPLETE_MESSAGE: ErrorRef = errorRef(
	"store.addressIncomplete",
);

export function storeFormAddressError(form: StoreForm): ErrorRef | undefined {
	if (form.addressLine.trim() !== "" && form.locality === "") {
		return ADDRESS_INCOMPLETE_MESSAGE;
	}
	return undefined;
}

export function storeAddressInputError(address: {
	countyCode: string;
	locality: string;
	detail: string;
}): ErrorRef | undefined {
	if (
		address.locality === "" &&
		(address.countyCode !== "" || address.detail.trim() !== "")
	) {
		return ADDRESS_INCOMPLETE_MESSAGE;
	}
	return undefined;
}

export function storeFormContactErrors(form: StoreForm): StoreContactErrors {
	return storeContactErrors(form);
}

export const STORE_CHANGE_LABELS = {
	storeName: "商店名稱",
	description: "商店介紹",
	contactPhone: "商店電話",
	contactName: "聯絡人姓名",
	contactMobile: "聯絡人手機",
	supportEmail: "客服電子信箱",
	address: "店家地址",
	prize: "得獎紀錄 / 店鋪亮點",
	websiteUrl: "官方網站",
} as const;

export type StoreChangeField = keyof typeof STORE_CHANGE_LABELS;

export function storeFormDisplay(
	form: StoreForm,
	field: StoreChangeField,
): string {
	if (field === "address") {
		return formatPostalAddress(
			{
				regionCode: SELLER_COUNTRY_REGION_CODE,
				locality: form.locality,
				addressLines: [form.addressLine],
			},
			"zh-TW",
		);
	}
	return form[field];
}

export function townLocation(locality: string): {
	county: string;
	town: string;
} {
	const names = areaNames({
		regionCode: SELLER_COUNTRY_REGION_CODE,
		locality,
	});
	return { county: names.administrativeArea, town: names.locality };
}
