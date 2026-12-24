import {
	AddressSchema,
	type Address as BuyerAddress,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import {
	formatPostalAddress,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { buyerAppClient } from "../connect/buyer";

export interface Address {
	id: string;
	etag: string;
	receiverName: string;
	receiverPhone: string;

	regionCode: string;
	postalCode: string;
	administrativeArea: string;
	locality: string;
	addressLines: string[];
	isDefault: boolean;
}

export interface AddressBook {
	addresses: Address[];
	enabledRegionCodes: string[];
}

export function addressText(
	a: Pick<
		Address,
		| "regionCode"
		| "administrativeArea"
		| "locality"
		| "postalCode"
		| "addressLines"
	>,
	locale: string,
): string {
	return formatPostalAddress(a, locale);
}

export type AddressInput = Omit<Address, "id" | "etag" | "postalCode"> & {
	postalCode?: string;
};

export type AddressArea = Pick<
	AddressInput,
	| "regionCode"
	| "administrativeArea"
	| "locality"
	| "postalCode"
	| "addressLines"
>;

export type AddressUpdate = Omit<AddressInput, keyof AddressArea> & {
	address?: AddressArea;
};

export function changedAddressArea(
	current: Pick<
		Address,
		| "regionCode"
		| "administrativeArea"
		| "locality"
		| "postalCode"
		| "addressLines"
	>,
	next: {
		regionCode: string;
		administrativeArea: string;
		locality: string;
		postalCode?: string;
		detail: string;
	},
): AddressArea | undefined {
	const detail = next.detail.trim();
	const postalCode = hasRegionDataset(next.regionCode)
		? undefined
		: (next.postalCode ?? "").trim();
	if (
		next.regionCode === current.regionCode &&
		next.administrativeArea === current.administrativeArea &&
		next.locality === current.locality &&
		(postalCode === undefined || postalCode === current.postalCode) &&
		detail === current.addressLines.join(" ")
	) {
		return undefined;
	}
	return {
		regionCode: next.regionCode,
		administrativeArea: next.administrativeArea,
		locality: next.locality,
		...(postalCode === undefined ? {} : { postalCode }),
		addressLines: detail === "" ? [] : [detail],
	};
}

function toConnect(body: AddressArea) {
	return {
		regionCode: body.regionCode,
		administrativeArea: body.administrativeArea,
		locality: body.locality,
		...(body.postalCode && !hasRegionDataset(body.regionCode)
			? { postalCode: body.postalCode }
			: {}),
		addressLines: body.addressLines,
	};
}

function fromConnect(a: BuyerAddress): Address {
	return {
		id: a.id,
		etag: a.etag,
		receiverName: a.receiverName,
		receiverPhone: a.receiverPhone,
		regionCode: a.postalAddress?.regionCode ?? "",
		postalCode: a.postalAddress?.postalCode ?? "",
		administrativeArea: a.postalAddress?.administrativeArea ?? "",
		locality: a.postalAddress?.locality ?? "",
		addressLines: a.postalAddress?.addressLines ?? [],
		isDefault: a.defaultAddress,
	};
}

const ADDRESS_PAGE_SIZE = 20;

export async function fetchAddressBook(): Promise<AddressBook> {
	const client = buyerAppClient();
	const addresses: Address[] = [];
	let enabledRegionCodes: string[] = [];
	let pageToken = "";
	do {
		const page = await client.listAddresses(
			pageToken
				? { pageSize: ADDRESS_PAGE_SIZE, pageToken }
				: { pageSize: ADDRESS_PAGE_SIZE },
		);
		addresses.push(...page.addresses.map(fromConnect));
		enabledRegionCodes = page.enabledRegionCodes;
		pageToken = page.nextPageToken;
	} while (pageToken);
	return { addresses, enabledRegionCodes };
}

export async function fetchAddresses(): Promise<Address[]> {
	return (await fetchAddressBook()).addresses;
}

export async function fetchDefaultAddress(): Promise<Address | null> {
	const addresses = await fetchAddresses();
	return addresses.find((a) => a.isDefault) ?? addresses[0] ?? null;
}

export async function createAddress(
	body: AddressInput,
): Promise<Address | null> {
	const result = await buyerAppClient().createAddress({
		address: {
			receiverName: body.receiverName,
			receiverPhone: body.receiverPhone,
			postalAddress: toConnect(body),
			defaultAddress: body.isDefault,
		},
	});
	return result.address ? fromConnect(result.address) : null;
}

export async function updateAddress(
	id: string | number,
	etag: string,
	body: AddressUpdate,
): Promise<void> {
	await buyerAppClient().updateAddress({
		address: {
			id: String(id),
			etag,
			receiverName: body.receiverName,
			receiverPhone: body.receiverPhone,
			...(body.address ? { postalAddress: toConnect(body.address) } : {}),
			defaultAddress: body.isDefault,
		},
		updateMask: fieldMask(AddressSchema, [
			"receiver_name",
			"receiver_phone",
			...(body.address ? ["postal_address"] : []),
			"default_address",
		]),
	});
}

export async function deleteAddress(id: string | number): Promise<void> {
	await buyerAppClient().deleteAddress({ id: String(id) });
}

export async function setDefaultAddress(
	id: string | number,
	etag: string,
): Promise<void> {
	await buyerAppClient().updateAddress({
		address: { id: String(id), etag, defaultAddress: true },
		updateMask: fieldMask(AddressSchema, ["default_address"]),
	});
}
