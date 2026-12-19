import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type Customer,
	CustomerSchema,
	CustomerSort,
	CustomerType,
	type Tag,
	TagSchema,
} from "@hawkr/api/gen/hawkr/crm/v1alpha1/crm_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import {
	commonUnknown,
	crmCustomerSort,
	crmCustomerType,
} from "@hawkr/ui-text/keys";
import { crmAppClient } from "../connect/crm";
import { optionalText, type UiText } from "../i18n/ui-text";
import { imageUri } from "../media/image";
import { minorNumber } from "../money/minor-units";

type CrmClient = ReturnType<typeof crmAppClient>;

export const CUSTOMERS_PAGE_SIZE = 50;

export interface CustomerTag {
	id: string;
	name: string;
}

export interface SellerCustomer {
	id: string;

	name: string;
	avatar?: string;

	deleted: boolean;
	customerType: CustomerType;

	totalSpent: number;
	orderCount: number;

	firstOrderAt?: number;
	tags: CustomerTag[];
}

export function customerTagFrom(tag: Tag): CustomerTag {
	return { id: tag.id, name: tag.name };
}

export function sellerCustomerFrom(customer: Customer): SellerCustomer {
	return {
		id: customer.buyerId,
		name: customer.display?.nickname ?? "",
		avatar: imageUri(customer.display?.avatar, "avatar"),
		deleted: customer.display?.deleted ?? false,
		customerType: customer.type,
		totalSpent: minorNumber(customer.totalSpent),
		orderCount: customer.orderCount,
		firstOrderAt: customer.firstOrderTime
			? timestampMs(customer.firstOrderTime)
			: undefined,
		tags: customer.tags.map(customerTagFrom),
	};
}

export interface ListCustomersParams {
	type?: CustomerType;

	tagId?: string;
	sort?: CustomerSort;

	descending?: boolean;
	pageSize?: number;
	pageToken?: string;
}

export interface SellerCustomersPage {
	customers: SellerCustomer[];

	nextPageToken: string;
}

export async function listCustomers(
	storeId: string,
	params: ListCustomersParams = {},
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomersPage> {
	const res = await client().listCustomers({
		storeId,
		type:
			params.type === undefined || params.type === CustomerType.UNSPECIFIED
				? undefined
				: params.type,
		tagId: params.tagId || undefined,
		sort: params.sort ?? CustomerSort.UNSPECIFIED,
		descending: params.descending ?? false,
		pageSize: params.pageSize ?? CUSTOMERS_PAGE_SIZE,
		pageToken: params.pageToken ?? "",
	});
	return {
		customers: res.customers.map(sellerCustomerFrom),
		nextPageToken: res.nextPageToken,
	};
}

export async function listAllCustomers(
	storeId: string,
	params: Omit<ListCustomersParams, "pageToken"> = {},
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomer[]> {
	const all: SellerCustomer[] = [];
	let pageToken = "";
	do {
		const page = await listCustomers(
			storeId,
			{ ...params, pageSize: 100, pageToken },
			client,
		);
		all.push(...page.customers);
		pageToken = page.nextPageToken;
	} while (pageToken);
	return all;
}

function required(customer: Customer | undefined, rpc: string): Customer {
	if (!customer) throw new Error(`${rpc} response has no customer`);
	return customer;
}

export async function getCustomer(
	storeId: string,
	buyerId: string,
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomer> {
	const res = await client().getCustomer({ storeId, buyerId });
	return sellerCustomerFrom(required(res.customer, "GetCustomer"));
}

export async function updateCustomerType(
	storeId: string,
	buyerId: string,
	type: CustomerType,
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomer> {
	const res = await client().updateCustomer({
		storeId,
		customer: { buyerId, type },
		updateMask: fieldMask(CustomerSchema, ["type"]),
	});
	return sellerCustomerFrom(required(res.customer, "UpdateCustomer"));
}

export async function listTags(
	storeId: string,
	client: () => CrmClient = crmAppClient,
): Promise<CustomerTag[]> {
	const res = await client().listTags({ storeId });
	return res.tags.map(customerTagFrom);
}

export async function createTag(
	storeId: string,
	name: string,
	client: () => CrmClient = crmAppClient,
): Promise<CustomerTag> {
	const res = await client().createTag({ storeId, name });
	if (!res.tag) throw new Error("CreateTag response has no tag");
	return customerTagFrom(res.tag);
}

export async function renameTag(
	storeId: string,
	tagId: string,
	name: string,
	client: () => CrmClient = crmAppClient,
): Promise<CustomerTag> {
	const res = await client().updateTag({
		storeId,
		tag: { id: tagId, name },
		updateMask: fieldMask(TagSchema, ["name"]),
	});
	if (!res.tag) throw new Error("UpdateTag response has no tag");
	return customerTagFrom(res.tag);
}

export async function deleteTag(
	storeId: string,
	tagId: string,
	client: () => CrmClient = crmAppClient,
): Promise<void> {
	await client().deleteTag({ storeId, tagId });
}

export async function addCustomerTags(
	storeId: string,
	buyerId: string,
	tagNames: string[],
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomer> {
	const res = await client().addCustomerTags({ storeId, buyerId, tagNames });
	return sellerCustomerFrom(required(res.customer, "AddCustomerTags"));
}

export async function removeCustomerTag(
	storeId: string,
	buyerId: string,
	tagId: string,
	client: () => CrmClient = crmAppClient,
): Promise<SellerCustomer> {
	const res = await client().removeCustomerTag({ storeId, buyerId, tagId });
	return sellerCustomerFrom(required(res.customer, "RemoveCustomerTag"));
}

export function customerTypeText(ut: UiText, type: CustomerType): string {
	return optionalText(ut, crmCustomerType(type)) ?? ut(commonUnknown());
}

export function normalizeCustomerSort(sort: CustomerSort): CustomerSort {
	return sort === CustomerSort.UNSPECIFIED
		? CustomerSort.FIRST_ORDER_TIME
		: sort;
}

export function customerSortText(ut: UiText, sort: CustomerSort): string {
	return (
		optionalText(ut, crmCustomerSort(normalizeCustomerSort(sort))) ??
		ut(commonUnknown())
	);
}

export function customerTypeClass(type: CustomerType): string {
	return type === CustomerType.VIP ? "is-vip" : "is-normal";
}
