import { ApiClientError, apiClient } from "../api/client";
import type {
	BuyerInvoiceDocumentItem,
	BuyerInvoiceDocumentListResult,
	CreateInvoiceComplaintInput,
	CreateInvoiceProfileInput,
	InvoiceComplaint,
	InvoiceComplaintResponseItem,
	InvoiceCorrection,
	InvoiceCorrectionInput,
	InvoiceDocumentDetail,
	InvoiceDocumentSummary,
	InvoiceLine,
	InvoiceProfile,
	InvoiceProfileListResult,
	InvoiceTimelineItem,
	OrderInvoice,
	UpdateInvoiceProfileInput,
} from "./types";

const BASE = "/app/buyers/me/invoice_profiles";

export const INVOICE_BIZ_CODE = {
	DOCUMENT_NOT_FOUND: 9301,
	PROFILE_NOT_FOUND: 9302,
	PROFILE_LIMIT_EXCEEDED: 9303,
	PROFILE_DEFAULT_REQUIRED: 9304,
	CARRIER_INVALID: 9305,
	TARGET_CONFLICT: 9306,

	COMPLAINT_NOT_FOUND: 9309,

	COMPLAINT_DUPLICATE: 9310,
	COMPLAINT_NOT_OPEN_YET: 9311,

	VERSION_CONFLICT: 9322,

	COMPLAINT_ACTION_NOT_ALLOWED: 9336,
	IDEMPOTENCY_PAYLOAD_MISMATCH: 9350,

	NOTIFICATION_RESEND_THROTTLED: 9352,
} as const;

export const INVOICE_COMPLAINT_REASON_NOT_RECEIVED = "NOT_RECEIVED";

const BIZ_CODE_PREFIX = /^\[(\d+)\]/;

export function invoiceBizCode(err: unknown): number {
	if (!(err instanceof Error)) return 0;
	const matched = err.message.match(BIZ_CODE_PREFIX);
	if (matched) {
		const parsed = Number.parseInt(matched[1] ?? "", 10);
		if (Number.isFinite(parsed)) return parsed;
	}
	if (err instanceof ApiClientError && typeof err.code === "number") {
		return err.code;
	}
	return 0;
}

export function invoiceErrorMessage(err: unknown): string {
	if (!(err instanceof Error)) return "";
	return err.message.replace(BIZ_CODE_PREFIX, "").trim();
}

export function newIdempotencyKey(): string {
	return crypto.randomUUID().replace(/-/g, "");
}

function idempotent(key: string): { headers: Record<string, string> } {
	return { headers: { "Idempotency-Key": key } };
}

function str(value: unknown): string {
	return value == null ? "" : String(value);
}

function num(value: unknown): number {
	const parsed = Number(value);
	return Number.isFinite(parsed) ? parsed : 0;
}

function normalizeProfile(raw: Record<string, unknown>): InvoiceProfile {
	return {
		profileId: str(raw.profileId),
		carrierType: str(raw.carrierType),
		displayValue: str(raw.displayValue),
		buyerTaxId: str(raw.buyerTaxId),
		buyerName: str(raw.buyerName),
		isDefault: raw.isDefault === true,
		label: str(raw.label),
		createdAt: str(raw.createdAt),
		updatedAt: str(raw.updatedAt),
	};
}

const PROFILE_PAGE_SIZE = "20";

export async function fetchInvoiceProfiles(): Promise<InvoiceProfileListResult> {
	const env = await apiClient.authed.get<{
		records?: Record<string, unknown>[];
		total?: unknown;
		page?: unknown;
		pageSize?: unknown;
	}>(BASE, { query: { page: "1", page_size: PROFILE_PAGE_SIZE } });
	const data = env.data ?? {};
	return {
		records: (data.records ?? []).map(normalizeProfile),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export async function createInvoiceProfile(
	input: CreateInvoiceProfileInput,
	idempotencyKey: string,
): Promise<InvoiceProfile> {
	const env = await apiClient.authed.post<Record<string, unknown>>(BASE, {
		...idempotent(idempotencyKey),
		json: {
			carrierType: input.carrierType,
			value: input.value,
			buyerTaxId: input.buyerTaxId,
			buyerName: input.buyerName,
			label: input.label,
			setDefault: input.setDefault,
		},
	});
	return normalizeProfile(env.data ?? {});
}

export async function updateInvoiceProfile(
	profileId: string,
	input: UpdateInvoiceProfileInput,
	idempotencyKey: string,
): Promise<InvoiceProfile> {
	const env = await apiClient.authed.put<Record<string, unknown>>(
		`${BASE}/${encodeURIComponent(profileId)}`,
		{
			...idempotent(idempotencyKey),
			json: {
				value: input.value,
				buyerTaxId: input.buyerTaxId,
				buyerName: input.buyerName,
				label: input.label,
			},
		},
	);
	return normalizeProfile(env.data ?? {});
}

export async function deleteInvoiceProfile(
	profileId: string,
	idempotencyKey: string,
): Promise<boolean> {
	const env = await apiClient.authed.delete<{ deleted?: boolean }>(
		`${BASE}/${encodeURIComponent(profileId)}`,
		idempotent(idempotencyKey),
	);
	return env.data?.deleted === true;
}

export async function setDefaultInvoiceProfile(
	profileId: string,
	idempotencyKey: string,
): Promise<InvoiceProfile> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/${encodeURIComponent(profileId)}/default`,
		idempotent(idempotencyKey),
	);
	return normalizeProfile(env.data ?? {});
}

function bool(value: unknown): boolean {
	return value === true;
}

function normalizeDocumentSummary(
	raw: Record<string, unknown>,
): InvoiceDocumentSummary {
	return {
		documentId: str(raw.documentId),
		documentKind: str(raw.documentKind),
		status: str(raw.status),
		invoiceNumber: str(raw.invoiceNumber),
		issuedAt: str(raw.issuedAt),
		totalAmount: str(raw.totalAmount),
		carrierSummary: str(raw.carrierSummary),
		carrierType: str(raw.carrierType),
		relatedDocumentId: str(raw.relatedDocumentId),
		fileAvailable: bool(raw.fileAvailable),
		fileUnavailableReason: str(raw.fileUnavailableReason),
	};
}

function normalizeLine(raw: Record<string, unknown>): InvoiceLine {
	return {
		lineType: str(raw.lineType),
		name: str(raw.name),
		quantity: str(raw.quantity),
		unitPrice: str(raw.unitPrice),
		netAmount: str(raw.netAmount),
		taxCategory: str(raw.taxCategory),
	};
}

function normalizeTimelineItem(
	raw: Record<string, unknown>,
): InvoiceTimelineItem {
	return {
		occurredAt: str(raw.occurredAt),
		event: str(raw.event),
		note: str(raw.note),
	};
}

export async function fetchOrderInvoice(
	orderNo: string,
): Promise<OrderInvoice> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/orders/${encodeURIComponent(orderNo)}/invoice`,
	);
	const data = env.data ?? {};
	const documents = Array.isArray(data.documents)
		? (data.documents as Record<string, unknown>[])
		: [];
	return {
		orderNo: str(data.orderNo) || orderNo,
		invoiceMode: str(data.invoiceMode),
		state: str(data.state),
		stateNotice: str(data.stateNotice),
		documents: documents.map(normalizeDocumentSummary),
		canRequestCorrection: bool(data.canRequestCorrection),
		canFileComplaint: bool(data.canFileComplaint),
		complaintOpensAt: str(data.complaintOpensAt),
		existingComplaintId: str(data.existingComplaintId),
		latestCorrectionId: str(data.latestCorrectionId),
		notifiedEmailMasked: str(data.notifiedEmailMasked),
		shippingFeeNotice: str(data.shippingFeeNotice),
		snapshotVersion: str(data.snapshotVersion),
	};
}

export async function fetchInvoiceDocument(
	documentId: string,
): Promise<InvoiceDocumentDetail> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`/app/invoices/documents/${encodeURIComponent(documentId)}`,
	);
	const data = env.data ?? {};
	const lines = Array.isArray(data.lines)
		? (data.lines as Record<string, unknown>[])
		: [];
	const timeline = Array.isArray(data.timeline)
		? (data.timeline as Record<string, unknown>[])
		: [];
	return {
		summary: normalizeDocumentSummary(
			(data.summary as Record<string, unknown>) ?? {},
		),
		issuerName: str(data.issuerName),
		issuerTaxId: str(data.issuerTaxId),
		recipientName: str(data.recipientName),
		recipientTaxId: str(data.recipientTaxId),
		salesAmount: str(data.salesAmount),
		taxAmount: str(data.taxAmount),
		totalAmount: str(data.totalAmount),
		taxCategory: str(data.taxCategory),
		lines: lines.map(normalizeLine),
		timeline: timeline.map(normalizeTimelineItem),
	};
}

export function invoiceFileUrl(orderNo: string, documentId: string): string {
	return apiClient.buildUrl(
		"authed",
		`/app/orders/${encodeURIComponent(orderNo)}/invoice_documents/${encodeURIComponent(documentId)}/file/content`,
	);
}

export interface InvoiceNotificationResendResult {
	resent: boolean;
	sentAt: string;

	toMasked: string;
}

export async function resendBuyerInvoiceNotification(
	documentId: string,
	idempotencyKey: string,
): Promise<InvoiceNotificationResendResult> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`/app/invoices/documents/${encodeURIComponent(documentId)}/notification_resends`,
		idempotent(idempotencyKey),
	);
	const data = env.data ?? {};
	return {
		resent: bool(data.resent),
		sentAt: str(data.sentAt),
		toMasked: str(data.toMasked),
	};
}

export interface BuyerInvoiceDocumentsQuery {
	dateFrom?: string;
	dateTo?: string;
	status?: string;
	documentKind?: string;
	page?: number;
	pageSize?: number;
}

function normalizeBuyerDocumentItem(
	raw: Record<string, unknown>,
): BuyerInvoiceDocumentItem {
	return {
		summary: normalizeDocumentSummary(
			(raw.summary as Record<string, unknown>) ?? {},
		),
		issuerName: str(raw.issuerName),
	};
}

export async function listBuyerInvoiceDocuments(
	query: BuyerInvoiceDocumentsQuery,
): Promise<BuyerInvoiceDocumentListResult> {
	const params: Record<string, string> = {};
	if (query.dateFrom) params.date_from = query.dateFrom;
	if (query.dateTo) params.date_to = query.dateTo;
	if (query.status) params.status = query.status;
	if (query.documentKind) params.document_kind = query.documentKind;
	params.page = String(query.page ?? 1);
	params.page_size = String(query.pageSize ?? BUYER_DOCUMENTS_PAGE_SIZE);

	const env = await apiClient.authed.get<{
		records?: Record<string, unknown>[];
		total?: unknown;
		page?: unknown;
		pageSize?: unknown;
	}>("/app/invoices/documents", { query: params });
	const data = env.data ?? {};
	return {
		records: (data.records ?? []).map(normalizeBuyerDocumentItem),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export const BUYER_DOCUMENTS_PAGE_SIZE = 20;

const COMPLAINT_BASE = (orderNo: string) =>
	`/app/orders/${encodeURIComponent(orderNo)}/invoice_complaints`;

function normalizeComplaintResponse(
	raw: Record<string, unknown>,
): InvoiceComplaintResponseItem {
	return {
		responseId: str(raw.responseId),
		actor: str(raw.actor),
		action: str(raw.action),
		note: str(raw.note),
		occurredAt: str(raw.occurredAt),
	};
}

function normalizeComplaint(raw: Record<string, unknown>): InvoiceComplaint {
	const responses = Array.isArray(raw.responses)
		? (raw.responses as Record<string, unknown>[])
		: [];
	return {
		complaintId: str(raw.complaintId),
		caseNo: str(raw.caseNo),
		orderNo: str(raw.orderNo),
		storeId: str(raw.storeId),
		status: str(raw.status),
		expectedDocKind: str(raw.expectedDocKind),
		dueAt: str(raw.dueAt),
		remainingBusinessDays: str(raw.remainingBusinessDays),
		overdueBusinessDays: str(raw.overdueBusinessDays),
		buyerMaskedName: str(raw.buyerMaskedName),
		description: str(raw.description),
		responses: responses.map(normalizeComplaintResponse),
		version: str(raw.version),
		createdAt: str(raw.createdAt),
		reopenCount: str(raw.reopenCount),
		buyerReviewDueAt: str(raw.buyerReviewDueAt),
		reopenAllowedAfter: str(raw.reopenAllowedAfter),
	};
}

export function complaintIdFromError(err: unknown): string {
	if (!(err instanceof ApiClientError)) return "";
	const payload = err.payload as { data?: { complaintId?: unknown } } | null;
	return str(payload?.data?.complaintId);
}

export async function createInvoiceComplaint(
	orderNo: string,
	input: CreateInvoiceComplaintInput,
	idempotencyKey: string,
): Promise<InvoiceComplaint> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		COMPLAINT_BASE(orderNo),
		{
			...idempotent(idempotencyKey),
			json: { reasonCode: input.reasonCode, description: input.description },
		},
	);
	return normalizeComplaint(env.data ?? {});
}

export async function listOrderInvoiceComplaints(
	orderNo: string,
): Promise<InvoiceComplaint[]> {
	const env = await apiClient.authed.get<{
		records?: Record<string, unknown>[];
	}>(COMPLAINT_BASE(orderNo), { query: { page: "1", page_size: "50" } });
	return (env.data?.records ?? []).map(normalizeComplaint);
}

export async function fetchInvoiceComplaint(
	orderNo: string,
	complaintId: string,
): Promise<InvoiceComplaint> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${COMPLAINT_BASE(orderNo)}/${encodeURIComponent(complaintId)}`,
	);
	return normalizeComplaint(env.data ?? {});
}

export async function rejectInvoiceComplaintResponse(
	orderNo: string,
	complaintId: string,
	reason: string,
	expectedVersion: string,
	idempotencyKey: string,
): Promise<InvoiceComplaint> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${COMPLAINT_BASE(orderNo)}/${encodeURIComponent(complaintId)}/rejections`,
		{ ...idempotent(idempotencyKey), json: { reason, expectedVersion } },
	);
	return normalizeComplaint(env.data ?? {});
}

export async function withdrawInvoiceComplaint(
	orderNo: string,
	complaintId: string,
	expectedVersion: string,
	idempotencyKey: string,
): Promise<InvoiceComplaint> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${COMPLAINT_BASE(orderNo)}/${encodeURIComponent(complaintId)}/withdrawals`,
		{ ...idempotent(idempotencyKey), json: { expectedVersion } },
	);
	return normalizeComplaint(env.data ?? {});
}

export async function reopenInvoiceComplaint(
	orderNo: string,
	complaintId: string,
	reason: string,
	expectedVersion: string,
	idempotencyKey: string,
): Promise<InvoiceComplaint> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${COMPLAINT_BASE(orderNo)}/${encodeURIComponent(complaintId)}/reopenings`,
		{ ...idempotent(idempotencyKey), json: { reason, expectedVersion } },
	);
	return normalizeComplaint(env.data ?? {});
}

const CORRECTION_BASE = (orderNo: string) =>
	`/app/orders/${encodeURIComponent(orderNo)}/invoice_corrections`;

export async function createInvoiceCorrection(
	orderNo: string,
	input: InvoiceCorrectionInput,
	expectedSnapshotVersion: string,
	reason: string,
	idempotencyKey: string,
): Promise<InvoiceCorrection> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		CORRECTION_BASE(orderNo),
		{
			...idempotent(idempotencyKey),
			json: {
				expectedSnapshotVersion,
				newInvoice: {
					profileId: input.profileId ?? "",
					carrierType: input.carrierType ?? "",
					buyerTaxId: input.buyerTaxId ?? "",
					buyerName: input.buyerName ?? "",
					email: input.email ?? "",
				},
				reason,
			},
		},
	);
	return normalizeCorrection(env.data ?? {});
}

export async function fetchInvoiceCorrection(
	orderNo: string,
	correctionId: string,
): Promise<InvoiceCorrection> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${CORRECTION_BASE(orderNo)}/${encodeURIComponent(correctionId)}`,
	);
	return normalizeCorrection(env.data ?? {});
}

function normalizeCorrection(data: unknown): InvoiceCorrection {
	const raw = (data ?? {}) as Record<string, unknown>;
	const s = (v: unknown) => (v == null ? "" : String(v));
	return {
		correctionId: s(raw.correctionId),
		handlingMode: s(raw.handlingMode),
		status: s(raw.status),
		statusNotice: s(raw.statusNotice),
		createdAt: s(raw.createdAt),
		rejectReasonCode: s(raw.rejectReasonCode),
	};
}
