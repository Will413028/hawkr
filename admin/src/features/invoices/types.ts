export interface InvoicePagedData<T> {
	records: T[];
	total: string;
	page: string;
	pageSize: string;
}

export interface InvoiceEnvelope<T> {
	code: number;
	message: string;
	data: T;
}

export interface InvoiceKpiItem {
	key: string;
	value: string;
	windowLabel: string;
	definition: string;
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
	canRetry: boolean;
	canCancel: boolean;
	manualReasonCode: string;
	needsFundingDecision: boolean;
	externalInvoiceNo: string;
	externalInvoiceDate: string;
	reportedAt: string;
	canReportExternal: boolean;
}

export interface InvoiceOverviewData {
	kpis: InvoiceKpiItem[];
	priorityJobs: InvoiceJobInfo[];
}

export interface TaxReviewItem {
	storeId: string;
	storeName: string;
	entityType: string;
	claimedStatus: string;
	reviewStatus: string;
	submittedAt: string;
	deadlineAt: string;
	remainingDays: string;
	extensionCount: string;
	selfIssueAccepted: boolean;

	receiptAuthorized: boolean;
	riskFlags: string[];
}

export interface TaxDocumentInfo {
	documentId: string;
	kind: string;
	fileName: string;
	fileSize: string;
	fileKey: string;
	uploadedAt: string;
	fileAssetId: string;
	fileDownloadPath?: string;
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

export interface SelfIssueAttestationInfo {
	termsVersion: string;
	termsKey: string;
	acceptedAt: string;
	acceptedByAccountId: string;
	effective: boolean;
}

export interface SellerIntakeLimit {
	orderCountUsed: string;
	orderCountLimit: string;
	amountUsed: string;
	amountLimit: string;
	blocked: boolean;
}

export interface TaxReviewNote {
	noteId: string;
	content: string;
	createdAt: string;
}

export interface SellerTaxProfileData {
	storeId: string;
	reviewStatus: string;
	version: string;
	submittedAt: string;
	deadlineAt: string;
	extensionCount: string;
	canRequestExtension: boolean;
	reapplyCooldownUntil: string;
	taxIdentity: SellerTaxIdentity;
	documents: TaxDocumentInfo[];
	admNotes: TaxReviewNote[];
	selfIssueAttestation: SelfIssueAttestationInfo;
	intakeLimit: SellerIntakeLimit;

	receiptAuthorized: boolean;

	receiptAuthorizedAt: string;

	pendingExtensionRequest: TaxExtensionRequestInfo | null;
}

export interface TaxExtensionRequestInfo {
	requestedAt: string;

	reason: string;
}

export interface ProviderAccountItem {
	storeId: string;
	storeName: string;
	sellerTaxId: string;
	status: string;
	credentialLast4: string;
	lastVerifiedAt: string;
	automationCutoverAt: string;
}

export interface SellerProviderAccountData {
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

export interface DeactivateProviderAccountResultData {
	storeId: string;
	status: string;
	deactivatedAt: string;
	affectedScopeNotice: string;
	pendingOrderCount: string;
	auditLogId: string;
}

export interface RevokeProviderAccountResultData {
	storeId: string;
	status: string;
	revokedAt: string;
	affectedScopeNotice: string;
	pendingOrderCount: string;
	auditLogId: string;
}

export interface InvoiceAmountBreakdown {
	productAmount: string;
	shippingAmount: string;
	discountAmount: string;
	invoiceAmount: string;
	taxCategory: string;
}

export interface ProviderExchangeItem {
	exchangeId: string;
	occurredAt: string;
	endpoint: string;
	providerCode: string;
	providerMessage: string;
	requestId: string;
	maskedRequestBody: string;
	maskedResponseBody: string;
}

export interface InvoiceAuditLogItem {
	auditLogId: string;
	occurredAt: string;
	actorAccountId: string;
	actorDisplayName: string;
	operationType: string;
	targetKind: string;
	targetId: string;
	beforeJson: string;
	afterJson: string;
	reason: string;
	requestId: string;
	termsVersion: string;
	result: string;
}

export interface ManualUnlockInfo {
	unlockId: string;
	status: string;
	requestedByAccountId: string;
	approvedByAccountId: string;
	providerCheckEvidence: string;
	providerCheckedAt: string;
	requestedAt: string;
	expiresAt: string;

	cancelEvidenceKind: string;
	cancelEvidenceObjectKey: string;
}

export interface AdminInvoiceJobDetail {
	job: InvoiceJobInfo;
	orderSnapshotJson: string;
	amountBreakdown: InvoiceAmountBreakdown;
	providerExchanges: ProviderExchangeItem[];
	idempotencyKey: string;
	auditLogs: InvoiceAuditLogItem[];
	manualUnlock: ManualUnlockInfo;
}

export interface ComplaintResponseItem {
	responseId: string;
	actor: string;
	action: string;
	note: string;
	occurredAt: string;
}

export interface InvoiceComplaintInfo {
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
	responses: ComplaintResponseItem[];
	version: string;
	createdAt: string;
	reopenCount: string;
	buyerReviewDueAt: string;
	reopenAllowedAfter: string;
}

export interface InvoiceDocumentSummary {
	documentId: string;
	documentKind: string;
	status: string;
	invoiceNumber: string;
	issuedAt: string;
	totalAmount: string;
	carrierSummary: string;
	relatedDocumentId: string;
	fileAvailable: boolean;
	fileUnavailableReason: string;
}

export interface AdminInvoiceDocumentItem {
	summary: InvoiceDocumentSummary;
	orderNo: string;
	paidAt: string;
	buyerKind: string;
	invoiceMode: string;
	updatedAt: string;
	latestJobId: string;
}

export type InvoiceDocumentsPagedData =
	InvoicePagedData<AdminInvoiceDocumentItem>;

export interface InvoiceLine {
	lineType: string;
	name: string;
	quantity: string;
	unitPrice: string;
	netAmount: string;
	taxCategory: string;
}

export interface InvoiceTimelineItem {
	occurredAt: string;
	event: string;
	note: string;
}

export interface InvoiceDocumentDetail {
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
	invoiceFileKey: string;
}

export interface SellerInvoiceDocumentDetail {
	detail: InvoiceDocumentDetail;
	fundedBy: string;
	createdBy: string;
	cutoverVersion: string;
	providerRequestId: string;
	manualReasonCode: string;
	nextResendAvailableAt: string;
	latestJobId: string;
}

export interface AdminInvoiceDocumentDetail {
	sellerView: SellerInvoiceDocumentDetail;
	providerExchanges: ProviderExchangeItem[];
	idempotencyKey: string;
	relatedJobs: InvoiceJobInfo[];

	documentVersion: string;

	canResumeFromManual: boolean;
}

export interface ProviderCutoverItem {
	version: string;
	cutoverAt: string;
	deactivatedAt: string;
	mode: string;
	createdByAccountId: string;
	createdAt: string;
	reason: string;
}

export interface IssuanceIssuer {
	kind: string;
	storeId: string;
}

export interface IssuanceRecipient {
	kind: string;
	buyerId: string;
	storeId: string;
	name: string;
	taxId: string;
	email: string;
	carrierType: string;
	carrierValue: string;
}

export interface IssuanceSource {
	kind: string;
	orderNo: string;
	lines: InvoiceLine[];
}

export interface ManualIssuanceRequest {
	issuer: IssuanceIssuer;
	recipient: IssuanceRecipient;
	source: IssuanceSource;
	documentKind: string;
	reason: string;
	confirmed: boolean;
}

export interface ManualIssuanceResultData {
	jobId: string;
	documentId: string;
	status: string;
	auditLogId: string;
}

export interface DecideTaxReviewForAdminData {
	storeId: string;
	reviewStatus: string;
	version: string;
	auditLogId: string;
	revokedEffectiveAt: string;
}

export interface InvoiceJobMutationData {
	jobId: string;
	status: string;
	version: string;
	auditLogId: string;
	lastProviderCheckAt: string;
	providerRequestId: string;
	nextStep: string;
}

export interface SuspensionRecommendation {
	shouldSuspend: boolean;
	storeId: string;
	violationCountIn90Days: string;
	thresholdReached: boolean;
	suggestedSuspendDays: string;
	suggestedReason: string;
}

export interface ActOnInvoiceComplaintForAdminData {
	complaintId: string;
	status: string;
	version: string;
	recommendation: SuspensionRecommendation;
	auditLogId: string;
}

export interface ResendInvoiceNotificationData {
	resent: boolean;
	sentAt: string;
	toMasked: string;
}
