import type { InvoiceCarrierTypeValue } from "@/lib/codemeta/generated";

export interface InvoiceProfile {
	profileId: string;

	carrierType: string;
	displayValue: string;
	buyerTaxId: string;
	buyerName: string;
	isDefault: boolean;
	label: string;
	createdAt: string;
	updatedAt: string;
}

export interface InvoiceProfileListResult {
	records: InvoiceProfile[];
	total: number;
	page: number;
	pageSize: number;
}

export interface CreateInvoiceProfileInput {
	carrierType: InvoiceCarrierTypeValue;

	value: string;
	buyerTaxId: string;
	buyerName: string;
	label: string;
	setDefault: boolean;
}

export type UpdateInvoiceProfileInput = Omit<
	CreateInvoiceProfileInput,
	"carrierType" | "setDefault"
>;

export interface InvoiceDocumentSummary {
	documentId: string;

	documentKind: string;

	status: string;
	invoiceNumber: string;
	issuedAt: string;
	totalAmount: string;
	carrierSummary: string;

	carrierType: string;
	relatedDocumentId: string;
	fileAvailable: boolean;
	fileUnavailableReason: string;
}

export interface BuyerInvoiceDocumentItem {
	summary: InvoiceDocumentSummary;
	issuerName: string;
}

export interface BuyerInvoiceDocumentListResult {
	records: BuyerInvoiceDocumentItem[];
	total: number;
	page: number;
	pageSize: number;
}

export interface OrderInvoice {
	orderNo: string;

	invoiceMode: string;

	state: string;
	stateNotice: string;

	documents: InvoiceDocumentSummary[];
	canRequestCorrection: boolean;
	canFileComplaint: boolean;
	complaintOpensAt: string;
	existingComplaintId: string;

	latestCorrectionId: string;

	notifiedEmailMasked: string;
	shippingFeeNotice: string;
	snapshotVersion: string;
}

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
}

export interface InvoiceComplaintResponseItem {
	responseId: string;

	actor: string;

	action: string;
	note: string;
	occurredAt: string;
}

export interface InvoiceComplaint {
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
	responses: InvoiceComplaintResponseItem[];

	version: string;
	createdAt: string;
	reopenCount: string;

	buyerReviewDueAt: string;

	reopenAllowedAfter: string;
}

export interface CreateInvoiceComplaintInput {
	reasonCode: string;
	description: string;
}

export interface InvoiceCorrection {
	correctionId: string;

	handlingMode: string;
	status: string;

	statusNotice: string;
	createdAt: string;
	rejectReasonCode: string;
}

export interface InvoiceCorrectionInput {
	profileId?: string;

	carrierType?: string;
	buyerTaxId?: string;
	buyerName?: string;
	email?: string;
}
