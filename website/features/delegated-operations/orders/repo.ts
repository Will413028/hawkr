import { delegatedFetch, type RepoFetcher } from "@/lib/api/delegated";
import { taipeiDayEndUtc, taipeiDayStartUtc } from "@/lib/date/taipei";
import type {
	DelegatedOrderFilters,
	DelegatedOrderSearchFilters,
} from "./filters";

export interface DelegatedOrderBuyer {
	displayName: string;
}

export interface DelegatedOrderRecipient {
	name: string;
	maskedPhone: string;
	city: string;
	district: string;
}

export interface DelegatedOrderListRecipient {
	name: string;
	city: string;
	district: string;
}

export interface DelegatedOrderListItem {
	orderNo: string;
	createdAt: string;
	status: string;
	statusLabel: string;
	itemCount: string;
	firstProductName: string;
	totalAmount: string;
	shippingStatus: string;
	shippingStatusLabel: string;
	shippingMethod: string;
	buyer: DelegatedOrderBuyer;
	recipient: DelegatedOrderListRecipient;
}

export interface DelegatedOrderItem {
	productId: string;
	productName: string;
	skuId: string;
	skuName: string;
	quantity: string;
	unitPrice: string;
	listPrice: string;
	actualPayAmount: string;
	imageKey: string;
}

export interface DelegatedOrderTimelineEntry {
	status: string;
	statusLabel: string;
	occurredAt: string;
}

export interface DelegatedOrderDetail {
	orderNo: string;
	createdAt: string;
	status: string;
	statusLabel: string;
	shippingStatus: string;
	shippingStatusLabel: string;
	paymentMethod: string;
	shippingMethod: string;
	itemCount: string;

	itemsSubtotal: string;
	totalAmount: string;
	shippingFee: string;
	discountAmount: string;

	cancelReason: string;
	cancelRemark: string;
	cancelByRole: string;
	buyer: DelegatedOrderBuyer;
	recipient: DelegatedOrderRecipient;
	items: DelegatedOrderItem[];
	timeline: DelegatedOrderTimelineEntry[];
	orderRemark: string;
	shippingNote: string;
}

export interface DelegatedRecipientContact {
	name: string;
	phone: string;
	fullAddress: string;
	zipCode: string;
}

export interface DelegatedRecipientContactResult {
	auditLogId: string;
	recipient: DelegatedRecipientContact;
}

export interface DelegatedOrderListResult {
	records: DelegatedOrderListItem[];
	total: number;
	page: number;
	pageSize: number;
}

export interface DelegatedOrderListParams
	extends Partial<DelegatedOrderFilters> {
	page?: number;
	pageSize?: number;
	signal?: AbortSignal;
}

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function str(value: unknown): string {
	return typeof value === "string" ? value : "";
}

function num(value: unknown, fallback: number): number {
	const parsed = Number(value);
	return Number.isFinite(parsed) ? parsed : fallback;
}

function readBuyer(value: unknown): DelegatedOrderBuyer {
	const raw = isRecord(value) ? value : {};
	return { displayName: str(raw.displayName) };
}

function readRecipient(value: unknown): DelegatedOrderRecipient {
	const raw = isRecord(value) ? value : {};
	return {
		name: str(raw.name),
		maskedPhone: str(raw.maskedPhone),
		city: str(raw.city),
		district: str(raw.district),
	};
}

function readListRecipient(value: unknown): DelegatedOrderListRecipient {
	const raw = isRecord(value) ? value : {};
	return {
		name: str(raw.name),
		city: str(raw.city),
		district: str(raw.district),
	};
}

function readListItem(value: unknown): DelegatedOrderListItem {
	const raw = isRecord(value) ? value : {};
	return {
		orderNo: str(raw.orderNo),
		createdAt: str(raw.createdAt),
		status: str(raw.status),
		statusLabel: str(raw.statusLabel),
		itemCount: str(raw.itemCount),
		firstProductName: str(raw.firstProductName),
		totalAmount: str(raw.totalAmount),
		shippingStatus: str(raw.shippingStatus),
		shippingStatusLabel: str(raw.shippingStatusLabel),
		shippingMethod: str(raw.shippingMethod),
		buyer: readBuyer(raw.buyer),
		recipient: readListRecipient(raw.recipient),
	};
}

function readItem(value: unknown): DelegatedOrderItem {
	const raw = isRecord(value) ? value : {};
	return {
		productId: str(raw.productId),
		productName: str(raw.productName),
		skuId: str(raw.skuId),
		skuName: str(raw.skuName),
		quantity: str(raw.quantity),
		unitPrice: str(raw.unitPrice),
		listPrice: str(raw.listPrice),
		actualPayAmount: str(raw.actualPayAmount),
		imageKey: str(raw.imageKey),
	};
}

function readTimelineEntry(value: unknown): DelegatedOrderTimelineEntry {
	const raw = isRecord(value) ? value : {};
	return {
		status: str(raw.status),
		statusLabel: str(raw.statusLabel),
		occurredAt: str(raw.occurredAt),
	};
}

function readDetail(value: unknown): DelegatedOrderDetail {
	const raw = isRecord(value) ? value : {};
	return {
		orderNo: str(raw.orderNo),
		createdAt: str(raw.createdAt),
		status: str(raw.status),
		statusLabel: str(raw.statusLabel),
		shippingStatus: str(raw.shippingStatus),
		shippingStatusLabel: str(raw.shippingStatusLabel),
		paymentMethod: str(raw.paymentMethod),
		shippingMethod: str(raw.shippingMethod),
		itemCount: str(raw.itemCount),
		itemsSubtotal: str(raw.itemsSubtotal),
		totalAmount: str(raw.totalAmount),
		shippingFee: str(raw.shippingFee),
		discountAmount: str(raw.discountAmount),
		cancelReason: str(raw.cancelReason),
		cancelRemark: str(raw.cancelRemark),
		cancelByRole: str(raw.cancelByRole),
		buyer: readBuyer(raw.buyer),
		recipient: readRecipient(raw.recipient),
		items: Array.isArray(raw.items) ? raw.items.map(readItem) : [],
		timeline: Array.isArray(raw.timeline)
			? raw.timeline.map(readTimelineEntry)
			: [],
		orderRemark: str(raw.orderRemark),
		shippingNote: str(raw.shippingNote),
	};
}

function readContact(value: unknown): DelegatedRecipientContactResult {
	const raw = isRecord(value) ? value : {};
	const recipient = isRecord(raw.recipient) ? raw.recipient : {};
	return {
		auditLogId: str(raw.auditLogId),
		recipient: {
			name: str(recipient.name),
			phone: str(recipient.phone),
			fullAddress: str(recipient.fullAddress),
			zipCode: str(recipient.zipCode),
		},
	};
}

export interface DelegatedOrderRepo {
	list(params?: DelegatedOrderListParams): Promise<DelegatedOrderListResult>;
	detail(
		orderNo: string,
		opts?: { signal?: AbortSignal },
	): Promise<DelegatedOrderDetail>;
	revealRecipientContact(
		orderNo: string,
		operationReason: string,
		opts?: { signal?: AbortSignal },
	): Promise<DelegatedRecipientContactResult>;
}

export function createDelegatedOrderRepo(
	storeId: string,
	fetcher: RepoFetcher = delegatedFetch,
): DelegatedOrderRepo {
	const root = `/orders/${encodeURIComponent(storeId)}`;
	return {
		async list({
			page = 1,
			pageSize = 10,
			status,
			keyword,
			dateFrom,
			dateTo,
			signal,
		}: DelegatedOrderListParams = {}) {
			const query: Record<string, string> = {
				page: String(page),
				page_size: String(pageSize),
			};
			if (status) query.status = status;
			const trimmed = (keyword ?? "").trim();
			if (trimmed) query.keyword = trimmed;
			const from = dateFrom ? taipeiDayStartUtc(dateFrom) : "";
			const to = dateTo ? taipeiDayEndUtc(dateTo) : "";
			if (from) query.date_from = from;
			if (to) query.date_to = to;
			const env = await fetcher<unknown>(root, { query, signal });
			const data = isRecord(env.data) ? env.data : {};
			const records = Array.isArray(data.records)
				? data.records.map(readListItem)
				: [];
			return {
				records,
				total: num(data.total, records.length),
				page: num(data.page, page),
				pageSize: num(data.pageSize, pageSize),
			};
		},

		async detail(orderNo, opts = {}) {
			const env = await fetcher<unknown>(
				`${root}/${encodeURIComponent(orderNo)}`,
				{ signal: opts.signal },
			);
			return readDetail(env.data);
		},

		async revealRecipientContact(orderNo, operationReason, opts = {}) {
			const env = await fetcher<unknown>(
				`${root}/${encodeURIComponent(orderNo)}/recipient-contact`,
				{ query: { operation_reason: operationReason }, signal: opts.signal },
			);
			return readContact(env.data);
		},
	};
}

export async function fetchDelegatedOrderStatusTotals(
	repo: DelegatedOrderRepo,
	statuses: readonly string[],
	filters: DelegatedOrderSearchFilters,
	signal?: AbortSignal,
): Promise<Record<string, number>> {
	const entries = await Promise.all(
		statuses.map(async (status) => {
			const page = await repo.list({
				page: 1,
				pageSize: 1,
				status,
				keyword: filters.keyword,
				dateFrom: filters.dateFrom,
				dateTo: filters.dateTo,
				signal,
			});
			return [status, page.total] as const;
		}),
	);
	return Object.fromEntries(entries);
}
