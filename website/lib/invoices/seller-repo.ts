import { apiClient } from "../api/client";
import type {
	InvoiceJobInfo,
	SelfIssueAttestation,
	SellerIntakeLimit,
	SellerInvoiceComplaint,
	SellerInvoiceComplaintResponse,
	SellerInvoiceDocumentDetail,
	SellerInvoiceDocumentItem,
	SellerInvoiceDocumentsResult,
	SellerInvoiceOverview,
	SellerPagedResult,
	SellerProviderAccount,
	SellerReceiptAuthorization,
	SellerReceivedInvoiceItem,
	SellerTaxDocument,
	SellerTaxExtensionRequest,
	SellerTaxIdentity,
	SellerTaxIdentityInput,
	SellerTaxProfile,
	SellerTaxReviewNote,
} from "./seller-types";
import type {
	InvoiceDocumentSummary,
	InvoiceLine,
	InvoiceTimelineItem,
} from "./types";

const BASE = "/app/seller/invoices";

export const SELLER_INVOICE_BIZ_CODE = {
	SUSPENDED: 9240,

	DOCUMENT_NOT_FOUND: 9301,
	CARRIER_NOT_WON: 9312,
	QUERY_WINDOW_EXPIRED: 9313,

	TAX_PROFILE_NOT_FOUND: 9320,
	TAX_STATE_NOT_ALLOWED: 9321,
	TAX_VERSION_CONFLICT: 9322,

	TAX_REAPPLY_COOLDOWN: 9324,

	TAX_SELF_ISSUE_TERMS_NOT_ACCEPTED: 9325,

	PROVIDER_ACCOUNT_NOT_FOUND: 9330,

	PROVIDER_VERIFICATION_FAILED: 9331,
	PROVIDER_UNAVAILABLE: 9332,

	PROVIDER_NOT_VERIFIED: 9333,

	PROVIDER_TAXID_MISMATCH: 9334,

	PROVIDER_CREDENTIAL_TAKEN: 9337,

	NOTIFICATION_RESEND_THROTTLED: 9352,
	JOB_NOT_FOUND: 9340,

	JOB_VERSION_CONFLICT: 9343,

	EXTERNAL_ISSUANCE_NOT_ALLOWED: 9349,

	IDEMPOTENCY_PAYLOAD_MISMATCH: 9350,

	OPERATION_IN_PROGRESS: 9351,

	COMPLAINT_NOT_FOUND: 9309,
} as const;

function str(value: unknown): string {
	return value == null ? "" : String(value);
}

function bool(value: unknown): boolean {
	return value === true;
}

function num(value: unknown): number {
	const parsed = Number(value);
	return Number.isFinite(parsed) ? parsed : 0;
}

function obj(value: unknown): Record<string, unknown> {
	return value && typeof value === "object"
		? (value as Record<string, unknown>)
		: {};
}

function arr(value: unknown): Record<string, unknown>[] {
	return Array.isArray(value) ? (value as Record<string, unknown>[]) : [];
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

function normalizeIntakeLimit(raw: unknown): SellerIntakeLimit {
	const it = obj(raw);
	return {
		orderCountUsed: str(it.orderCountUsed),
		orderCountLimit: str(it.orderCountLimit),
		amountUsed: str(it.amountUsed),
		amountLimit: str(it.amountLimit),
		blocked: bool(it.blocked),
	};
}

export async function fetchSellerInvoiceOverview(): Promise<SellerInvoiceOverview> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/overview`,
	);
	const raw = obj(env.data);
	return {
		taxReviewStatus: str(raw.taxReviewStatus),
		invoiceMode: str(raw.invoiceMode),
		providerStatus: str(raw.providerStatus),
		pendingDocumentCount: str(raw.pendingDocumentCount),
		openComplaintCount: str(raw.openComplaintCount),
		overdueComplaintCount: str(raw.overdueComplaintCount),
		deadlineAt: str(raw.deadlineAt),
		extensionCount: str(raw.extensionCount),
		canRequestExtension: bool(raw.canRequestExtension),
		selfIssueEffective: bool(raw.selfIssueEffective),
		intakeLimit: normalizeIntakeLimit(raw.intakeLimit),
		recentDocuments: arr(raw.recentDocuments).map(normalizeDocumentSummary),
	};
}

function normalizeTaxIdentity(raw: unknown): SellerTaxIdentity {
	const it = obj(raw);
	return {
		entityType: str(it.entityType),
		taxId: str(it.taxId),
		legalName: str(it.legalName),
		responsibleName: str(it.responsibleName),
		addressCity: str(it.addressCity),
		addressDistrict: str(it.addressDistrict),
		addressDetail: str(it.addressDetail),
		claimedStatus: str(it.claimedStatus),
	};
}

function normalizeTaxDocument(raw: Record<string, unknown>): SellerTaxDocument {
	return {
		documentId: str(raw.documentId),
		kind: str(raw.kind),
		fileName: str(raw.fileName),
		fileSize: str(raw.fileSize),
		fileKey: str(raw.fileKey),
		uploadedAt: str(raw.uploadedAt),
		fileAssetId: str(raw.fileAssetId),
	};
}

function normalizeReviewNote(
	raw: Record<string, unknown>,
): SellerTaxReviewNote {
	return {
		noteId: str(raw.noteId),
		content: str(raw.content),
		createdAt: str(raw.createdAt),
	};
}

function normalizeAttestation(raw: unknown): SelfIssueAttestation {
	const it = obj(raw);
	return {
		termsVersion: str(it.termsVersion),
		termsKey: str(it.termsKey),
		acceptedAt: str(it.acceptedAt),
		acceptedByAccountId: str(it.acceptedByAccountId),
		effective: bool(it.effective),
		currentTermsVersion: str(it.currentTermsVersion),
	};
}

export async function submitSellerTaxProfile(args: {
	expectedVersion: string;
	acceptedTerms: boolean;
}): Promise<SellerTaxProfile> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/tax_profile/submissions`,
		{
			json: {
				expectedVersion: args.expectedVersion,
				acceptedTerms: args.acceptedTerms,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("taxsubmit") },
		},
	);
	return normalizeTaxProfile(env.data);
}

function newInvoiceIdempotencyKey(scope: string): string {
	const random =
		typeof crypto !== "undefined" && "randomUUID" in crypto
			? crypto.randomUUID().replace(/-/g, "")
			: `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`;
	return `inv-${scope}-${random}`;
}

export async function fetchSellerTaxProfile(): Promise<SellerTaxProfile> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/tax_profile`,
	);
	return normalizeTaxProfile(env.data);
}

function normalizeTaxProfile(data: unknown): SellerTaxProfile {
	const raw = obj(data);
	return {
		storeId: str(raw.storeId),
		reviewStatus: str(raw.reviewStatus),
		version: str(raw.version),
		submittedAt: str(raw.submittedAt),
		deadlineAt: str(raw.deadlineAt),
		extensionCount: str(raw.extensionCount),
		canRequestExtension: bool(raw.canRequestExtension),
		reapplyCooldownUntil: str(raw.reapplyCooldownUntil),
		taxIdentity: normalizeTaxIdentity(raw.taxIdentity),
		documents: arr(raw.documents).map(normalizeTaxDocument),
		admNotes: arr(raw.admNotes).map(normalizeReviewNote),
		selfIssueAttestation: normalizeAttestation(raw.selfIssueAttestation),
		intakeLimit: normalizeIntakeLimit(raw.intakeLimit),
		pendingExtensionRequest: normalizeExtensionRequest(
			raw.pendingExtensionRequest,
		),
	};
}

function normalizeExtensionRequest(
	data: unknown,
): SellerTaxExtensionRequest | null {
	if (!data || typeof data !== "object") return null;
	const raw = obj(data);
	const requestedAt = str(raw.requestedAt);
	if (!requestedAt) return null;
	return { requestedAt, reason: str(raw.reason) };
}

export interface SellerInvoiceDocumentsQuery {
	dateFrom?: string;
	dateTo?: string;
	mode?: string;
	status?: string;
	abnormalOnly?: boolean;
	orderNo?: string;
	page?: number;
	pageSize?: number;
}

function normalizeDocumentItem(
	raw: Record<string, unknown>,
): SellerInvoiceDocumentItem {
	return {
		summary: normalizeDocumentSummary(obj(raw.summary)),
		orderNo: str(raw.orderNo),
		paidAt: str(raw.paidAt),
		buyerKind: str(raw.buyerKind),
		invoiceMode: str(raw.invoiceMode),
		updatedAt: str(raw.updatedAt),
		latestJobId: str(raw.latestJobId),
	};
}

export async function listSellerInvoiceDocuments(
	query: SellerInvoiceDocumentsQuery,
): Promise<SellerInvoiceDocumentsResult> {
	const params: Record<string, string> = {};
	if (query.dateFrom) params.date_from = query.dateFrom;
	if (query.dateTo) params.date_to = query.dateTo;
	if (query.mode) params.mode = query.mode;
	if (query.status) params.status = query.status;
	if (query.abnormalOnly) params.abnormal_only = "true";
	if (query.orderNo) params.order_no = query.orderNo;
	params.page = String(query.page ?? 1);
	params.page_size = String(query.pageSize ?? 20);

	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/documents`,
		{ query: params },
	);
	const data = obj(env.data);
	return {
		records: arr(data.records).map(normalizeDocumentItem),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export async function fetchSellerInvoiceDocument(
	documentId: string,
): Promise<SellerInvoiceDocumentDetail> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/documents/${encodeURIComponent(documentId)}`,
	);
	const raw = obj(env.data);
	const detail = obj(raw.detail);
	return {
		summary: normalizeDocumentSummary(obj(detail.summary)),
		issuerName: str(detail.issuerName),
		issuerTaxId: str(detail.issuerTaxId),
		recipientName: str(detail.recipientName),
		recipientTaxId: str(detail.recipientTaxId),
		salesAmount: str(detail.salesAmount),
		taxAmount: str(detail.taxAmount),
		totalAmount: str(detail.totalAmount),
		taxCategory: str(detail.taxCategory),
		lines: arr(detail.lines).map(normalizeLine),
		timeline: arr(detail.timeline).map(normalizeTimelineItem),
		createdBy: str(raw.createdBy),
		fundedBy: str(raw.fundedBy),
		cutoverVersion: str(raw.cutoverVersion),
		providerRequestId: str(raw.providerRequestId),
		manualReasonCode: str(raw.manualReasonCode),
		nextResendAvailableAt: str(raw.nextResendAvailableAt),
		latestJobId: str(raw.latestJobId),
	};
}

function normalizeRetryPolicy(raw: unknown): InvoiceJobInfo["retryPolicy"] {
	const it = obj(raw);
	return {
		initialIntervalSeconds: str(it.initialIntervalSeconds),
		backoffMultiplier: str(it.backoffMultiplier),
		maxIntervalSeconds: str(it.maxIntervalSeconds),
		maxAttempts: str(it.maxAttempts),
	};
}

function normalizeJobInfo(raw: Record<string, unknown>): InvoiceJobInfo {
	return {
		jobId: str(raw.jobId),
		orderNo: str(raw.orderNo),
		storeId: str(raw.storeId),
		operationType: str(raw.operationType),
		status: str(raw.status),
		summary: str(raw.summary),
		attemptCount: str(raw.attemptCount),
		maxAttempts: str(raw.maxAttempts),
		lastAttemptAt: str(raw.lastAttemptAt),
		nextRetryAt: str(raw.nextRetryAt),
		retryPolicy: normalizeRetryPolicy(raw.retryPolicy),
		shipmentUnaffectedNotice: str(raw.shipmentUnaffectedNotice),
		providerRequestId: str(raw.providerRequestId),
		version: str(raw.version),
		manualReasonCode: str(raw.manualReasonCode),
		externalInvoiceNo: str(raw.externalInvoiceNo),
		externalInvoiceDate: str(raw.externalInvoiceDate),
		reportedAt: str(raw.reportedAt),
		canReportExternal: bool(raw.canReportExternal),
		documentKind: str(raw.documentKind),
	};
}

export async function listOrderExternalIssuances(
	orderNo: string,
): Promise<SellerPagedResult<InvoiceJobInfo>> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/orders/${encodeURIComponent(orderNo)}/external_issuances`,
		{ query: { page: "1", page_size: "20" } },
	);
	const data = obj(env.data);
	return {
		records: arr(data.records).map(normalizeJobInfo),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export async function reportExternalIssuance(args: {
	jobId: string;
	invoiceNumber: string;
	invoiceDate: string;
	note: string;
	expectedVersion: string;
}): Promise<InvoiceJobInfo> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/jobs/${encodeURIComponent(args.jobId)}/external_issuances`,
		{
			json: {
				invoiceNumber: args.invoiceNumber,
				invoiceDate: args.invoiceDate,
				evidenceAssetKeys: [],
				note: args.note,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("extissue") },
		},
	);
	return normalizeJobInfo(obj(env.data));
}

export const EXTERNAL_INVOICE_NO_PATTERN = /^[A-Z]{2}[0-9]{8}$/;

export const EXTERNAL_ISSUANCE_NOTE_MAX = 500;

export async function fetchSellerInvoiceJob(
	jobId: string,
): Promise<InvoiceJobInfo> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/jobs/${encodeURIComponent(jobId)}`,
	);
	return normalizeJobInfo(obj(env.data));
}

export interface SellerInvoiceComplaintsQuery {
	view: string;
	page?: number;
	pageSize?: number;
}

export const SELLER_COMPLAINT_SORT_DUE_ASC = "due_at_asc";

function normalizeComplaintResponse(
	raw: Record<string, unknown>,
): SellerInvoiceComplaintResponse {
	return {
		responseId: str(raw.responseId),
		actor: str(raw.actor),
		action: str(raw.action),
		note: str(raw.note),
		occurredAt: str(raw.occurredAt),
	};
}

function normalizeComplaint(
	raw: Record<string, unknown>,
): SellerInvoiceComplaint {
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
		responses: arr(raw.responses).map(normalizeComplaintResponse),
		version: str(raw.version),
		createdAt: str(raw.createdAt),
		reopenCount: str(raw.reopenCount),
		buyerReviewDueAt: str(raw.buyerReviewDueAt),
		reopenAllowedAfter: str(raw.reopenAllowedAfter),
	};
}

export async function listSellerInvoiceComplaints(
	query: SellerInvoiceComplaintsQuery,
): Promise<SellerPagedResult<SellerInvoiceComplaint>> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/complaints`,
		{
			query: {
				status: query.view,
				sort: SELLER_COMPLAINT_SORT_DUE_ASC,
				page: String(query.page ?? 1),
				page_size: String(query.pageSize ?? 20),
			},
		},
	);
	const data = obj(env.data);
	return {
		records: arr(data.records).map(normalizeComplaint),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export async function fetchSellerInvoiceComplaint(
	complaintId: string,
): Promise<SellerInvoiceComplaint> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/complaints/${encodeURIComponent(complaintId)}`,
	);
	return normalizeComplaint(obj(env.data));
}

export interface SellerReceivedInvoicesQuery {
	dateFrom?: string;
	dateTo?: string;
	status?: string;
	page?: number;
	pageSize?: number;
}

function normalizeReceivedItem(
	raw: Record<string, unknown>,
): SellerReceivedInvoiceItem {
	return {
		summary: normalizeDocumentSummary(obj(raw.summary)),
		issuerName: str(raw.issuerName),
		recipientNote: str(raw.recipientNote),
	};
}

export async function listSellerReceivedInvoiceDocuments(
	query: SellerReceivedInvoicesQuery,
): Promise<SellerPagedResult<SellerReceivedInvoiceItem>> {
	const params: Record<string, string> = {};
	if (query.dateFrom) params.date_from = query.dateFrom;
	if (query.dateTo) params.date_to = query.dateTo;
	if (query.status) params.status = query.status;
	params.page = String(query.page ?? 1);
	params.page_size = String(query.pageSize ?? 20);

	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/received_documents`,
		{ query: params },
	);
	const data = obj(env.data);
	return {
		records: arr(data.records).map(normalizeReceivedItem),
		total: num(data.total),
		page: num(data.page),
		pageSize: num(data.pageSize),
	};
}

export function sellerInvoiceFileUrl(documentId: string): string {
	return apiClient.buildUrl(
		"authed",
		`${BASE}/documents/${encodeURIComponent(documentId)}/file/content`,
	);
}

export const AMEGO_CONSENT_VERSION = "amego-connect-v1";

export const AMEGO_PROVIDER = "AMEGO";

export async function fetchSellerProviderAccount(): Promise<SellerProviderAccount> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/provider_account`,
	);
	return normalizeProviderAccount(env.data);
}

export async function putSellerProviderCredentials(args: {
	sellerTaxId: string;
	appKey: string;
	expectedVersion: string;
}): Promise<SellerProviderAccount> {
	const env = await apiClient.authed.put<Record<string, unknown>>(
		`${BASE}/provider_account/credentials`,
		{
			json: {
				provider: AMEGO_PROVIDER,
				sellerTaxId: args.sellerTaxId,
				appKey: args.appKey,
				consentVersion: AMEGO_CONSENT_VERSION,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("cred") },
		},
	);
	return normalizeProviderAccount(env.data);
}

export async function verifySellerProviderAccount(args: {
	expectedVersion: string;
	idempotencyKey: string;
}): Promise<SellerProviderAccount> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/provider_account/verifications`,
		{
			json: { expectedVersion: args.expectedVersion },
			headers: { "Idempotency-Key": args.idempotencyKey },
		},
	);
	return normalizeProviderAccount(env.data);
}

export async function activateSellerProviderAccount(args: {
	cutoverAt: string;
	expectedVersion: string;
}): Promise<SellerProviderAccount> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/provider_account/activations`,
		{
			json: {
				cutoverAt: args.cutoverAt,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("activate") },
		},
	);
	return normalizeProviderAccount(env.data);
}

export async function rotateSellerProviderCredentials(args: {
	appKey: string;
	expectedVersion: string;
}): Promise<SellerProviderAccount> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/provider_account/rotations`,
		{
			json: { appKey: args.appKey, expectedVersion: args.expectedVersion },
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("rotate") },
		},
	);
	return normalizeProviderAccount(env.data);
}

function normalizeProviderAccount(data: unknown): SellerProviderAccount {
	const raw = obj(data);
	return {
		provider: str(raw.provider),
		status: str(raw.status),
		statusNotice: str(raw.statusNotice),
		version: str(raw.version),
		sellerTaxId: str(raw.sellerTaxId),
		credentialLast4: str(raw.credentialLast4),
		credentialUpdatedAt: str(raw.credentialUpdatedAt),
		lastVerifiedAt: str(raw.lastVerifiedAt),
		automationCutoverAt: str(raw.automationCutoverAt),
		consentVersion: str(raw.consentVersion),
		lastRequestId: str(raw.lastRequestId),
		pendingOrderCount: str(raw.pendingOrderCount),
	};
}

export async function fetchSelfIssueAttestation(): Promise<SelfIssueAttestation> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/self_issue_attestations`,
	);
	return normalizeAttestation(env.data);
}

export async function acceptSelfIssueAttestation(args: {
	currentTermsVersion: string;
}): Promise<SelfIssueAttestation> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/self_issue_attestations`,
		{
			json: { termsVersion: args.currentTermsVersion, accepted: true },
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("attest") },
		},
	);
	return normalizeAttestation(env.data);
}

export const RECEIPT_AUTH_CONSENT_VERSION = "receipt-auth-v1";

export async function fetchSellerReceiptAuthorization(): Promise<SellerReceiptAuthorization> {
	const env = await apiClient.authed.get<Record<string, unknown>>(
		`${BASE}/receipt_authorization`,
	);
	return normalizeReceiptAuthorization(env.data);
}

export async function confirmSellerReceiptAuthorization(args: {
	expectedVersion: string;
}): Promise<SellerReceiptAuthorization> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/receipt_authorization/confirmations`,
		{
			json: {
				consentVersion: RECEIPT_AUTH_CONSENT_VERSION,
				authorized: true,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("receiptauth") },
		},
	);
	return normalizeReceiptAuthorization(env.data);
}

function normalizeReceiptAuthorization(
	data: unknown,
): SellerReceiptAuthorization {
	const raw = obj(data);
	return {
		eligible: bool(raw.eligible),
		ineligibleReason: str(raw.ineligibleReason),
		approvalBasisKey: str(raw.approvalBasisKey),
		approvedAt: str(raw.approvedAt),
		approvalValidUntil: str(raw.approvalValidUntil),
		authorizedAt: str(raw.authorizedAt),
		consentVersion: str(raw.consentVersion),
		receiptTemplateKey: str(raw.receiptTemplateKey),
		version: str(raw.version),
		approvalBasisAssetId: str(raw.approvalBasisAssetId),
		approvalBasisAvailable: bool(raw.approvalBasisAvailable),
		approvalBasisUnavailableReason: str(raw.approvalBasisUnavailableReason),
	};
}

export const SELLER_COMPLAINT_ACTIONS = [
	"RESENT",
	"REISSUED",
	"NEED_PLATFORM_HELP",
] as const;

export type SellerComplaintAction = (typeof SELLER_COMPLAINT_ACTIONS)[number];

export async function respondSellerInvoiceComplaint(args: {
	complaintId: string;
	action: SellerComplaintAction;
	note: string;
	expectedVersion: string;
}): Promise<SellerInvoiceComplaint> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/complaints/${encodeURIComponent(args.complaintId)}/responses`,
		{
			json: {
				action: args.action,
				note: args.note,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("cmplresp") },
		},
	);
	return normalizeComplaint(obj(env.data));
}

export async function saveSellerTaxProfileDraft(args: {
	taxIdentity: SellerTaxIdentityInput;
	evidenceObjectKeys: string[];
	evidenceStagedTokens: string[];
	expectedVersion: string;
}): Promise<SellerTaxProfile> {
	const env = await apiClient.authed.put<Record<string, unknown>>(
		`${BASE}/tax_profile/draft`,
		{
			json: {
				taxIdentity: args.taxIdentity,
				evidenceObjectKeys: args.evidenceObjectKeys,
				evidenceStagedTokens: args.evidenceStagedTokens,
				expectedVersion: args.expectedVersion,
			},
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("taxdraft") },
		},
	);
	return normalizeTaxProfile(env.data);
}

export async function requestSellerTaxExtension(args: {
	reason: string;
	expectedVersion: string;
}): Promise<SellerTaxProfile> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/tax_profile/extension_requests`,
		{
			json: { reason: args.reason, expectedVersion: args.expectedVersion },
			headers: { "Idempotency-Key": newInvoiceIdempotencyKey("taxext") },
		},
	);
	return normalizeTaxProfile(env.data);
}

export async function resendSellerInvoiceNotification(
	documentId: string,
): Promise<{ resent: boolean; sentAt: string; toMasked: string }> {
	const env = await apiClient.authed.post<Record<string, unknown>>(
		`${BASE}/documents/${encodeURIComponent(documentId)}/notification_resends`,
		{ headers: { "Idempotency-Key": newInvoiceIdempotencyKey("resend") } },
	);
	const raw = obj(env.data);
	return {
		resent: bool(raw.resent),
		sentAt: str(raw.sentAt),
		toMasked: str(raw.toMasked),
	};
}
