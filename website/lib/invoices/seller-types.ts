import type {
	InvoiceDocumentSummary,
	InvoiceLine,
	InvoiceTimelineItem,
} from "./types";

export interface SellerPagedResult<T> {
	records: T[];

	total: number;
	page: number;
	pageSize: number;
}

export type SellerInvoiceDocumentsResult =
	SellerPagedResult<SellerInvoiceDocumentItem>;

export interface SellerIntakeLimit {
	orderCountUsed: string;
	orderCountLimit: string;
	amountUsed: string;
	amountLimit: string;
	blocked: boolean;
}

export function hasIntakeLimit(limit: SellerIntakeLimit): boolean {
	return limit.orderCountLimit !== "" || limit.amountLimit !== "";
}

export interface SellerInvoiceOverview {
	taxReviewStatus: string;

	invoiceMode: string;

	providerStatus: string;
	pendingDocumentCount: string;
	openComplaintCount: string;
	overdueComplaintCount: string;

	deadlineAt: string;
	extensionCount: string;
	canRequestExtension: boolean;
	selfIssueEffective: boolean;
	intakeLimit: SellerIntakeLimit;

	recentDocuments: InvoiceDocumentSummary[];
}

export interface SellerTaxIdentity {
	entityType: string;
	taxId: string;
	legalName: string;
	responsibleName: string;
	addressCity: string;
	addressDistrict: string;
	addressDetail: string;

	claimedStatus: string;
}

export interface SellerTaxDocument {
	documentId: string;
	kind: string;
	fileName: string;

	fileSize: string;
	fileKey: string;
	uploadedAt: string;
	fileAssetId: string;
}

export interface SellerTaxReviewNote {
	noteId: string;
	content: string;
	createdAt: string;
}

export interface SelfIssueAttestation {
	termsVersion: string;
	termsKey: string;
	acceptedAt: string;
	acceptedByAccountId: string;
	effective: boolean;

	currentTermsVersion: string;
}

export function isSelfIssueAccepted(
	attestation: SelfIssueAttestation,
): boolean {
	return attestation.acceptedAt !== "";
}

export interface SellerTaxProfile {
	storeId: string;

	reviewStatus: string;

	version: string;
	submittedAt: string;
	deadlineAt: string;
	extensionCount: string;
	canRequestExtension: boolean;

	reapplyCooldownUntil: string;
	taxIdentity: SellerTaxIdentity;
	documents: SellerTaxDocument[];
	admNotes: SellerTaxReviewNote[];
	selfIssueAttestation: SelfIssueAttestation;
	intakeLimit: SellerIntakeLimit;

	pendingExtensionRequest: SellerTaxExtensionRequest | null;
}

export interface SellerTaxExtensionRequest {
	requestedAt: string;

	reason: string;
}

export interface SellerInvoiceDocumentItem {
	summary: InvoiceDocumentSummary;
	orderNo: string;
	paidAt: string;

	buyerKind: string;

	invoiceMode: string;
	updatedAt: string;

	latestJobId: string;
}

export interface SellerInvoiceDocumentDetail {
	summary: InvoiceDocumentSummary;
	issuerName: string;
	issuerTaxId: string;
	recipientName: string;
	recipientTaxId: string;
	salesAmount: string;
	taxAmount: string;
	totalAmount: string;

	taxCategory: string;

	lines: InvoiceLine[];
	timeline: InvoiceTimelineItem[];

	createdBy: string;

	fundedBy: string;
	cutoverVersion: string;
	providerRequestId: string;

	manualReasonCode: string;

	nextResendAvailableAt: string;
	latestJobId: string;
}

export interface InvoiceRetryPolicy {
	initialIntervalSeconds: string;
	backoffMultiplier: string;
	maxIntervalSeconds: string;
	maxAttempts: string;
}

export interface InvoiceJobInfo {
	jobId: string;
	orderNo: string;
	storeId: string;

	operationType: string;

	status: string;
	summary: string;
	attemptCount: string;
	maxAttempts: string;
	lastAttemptAt: string;
	nextRetryAt: string;

	retryPolicy: InvoiceRetryPolicy;
	shipmentUnaffectedNotice: string;
	providerRequestId: string;
	version: string;

	manualReasonCode: string;
	externalInvoiceNo: string;
	externalInvoiceDate: string;
	reportedAt: string;

	canReportExternal: boolean;

	documentKind: string;
}

export interface SellerInvoiceComplaintResponse {
	responseId: string;

	actor: string;

	action: string;
	note: string;
	occurredAt: string;
}

export interface SellerInvoiceComplaint {
	complaintId: string;

	caseNo: string;
	orderNo: string;

	storeId: string;

	status: string;

	expectedDocKind: string;
	dueAt: string;

	remainingBusinessDays: string;
	overdueBusinessDays: string;

	buyerMaskedName: string;

	description: string;
	responses: SellerInvoiceComplaintResponse[];

	version: string;
	createdAt: string;

	reopenCount: string;

	buyerReviewDueAt: string;

	reopenAllowedAfter: string;
}

export interface SellerReceivedInvoiceItem {
	summary: InvoiceDocumentSummary;

	issuerName: string;

	recipientNote: string;
}

export interface SellerProviderAccount {
	provider: string;

	status: string;

	statusNotice: string;

	version: string;

	sellerTaxId: string;
	credentialLast4: string;
	credentialUpdatedAt: string;
	lastVerifiedAt: string;

	automationCutoverAt: string;
	consentVersion: string;

	lastRequestId: string;
	pendingOrderCount: string;
}

export interface SellerReceiptAuthorization {
	eligible: boolean;

	ineligibleReason: string;

	approvalBasisKey: string;
	approvedAt: string;
	approvalValidUntil: string;

	authorizedAt: string;
	consentVersion: string;

	receiptTemplateKey: string;

	version: string;
	approvalBasisAssetId: string;

	approvalBasisAvailable: boolean;

	approvalBasisUnavailableReason: string;
}

export interface SellerTaxIdentityInput {
	entityType: string;

	taxId: string;
	legalName: string;
	responsibleName: string;
	addressCity: string;
	addressDistrict: string;
	addressDetail: string;

	claimedStatus: string;
}
