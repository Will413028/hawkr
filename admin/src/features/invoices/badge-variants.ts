import type { BadgeVariant } from "@/components/UI/StatusBadge";
import {
	InvoiceComplaintStatus,
	InvoiceDocumentStatus,
	InvoiceFulfillmentMode,
	InvoiceOperationStatus,
	InvoiceProviderAccountStatus,
	SellerTaxReviewStatus,
} from "@/lib/codemeta";

export const INVOICE_OPERATION_STATUS_BADGE_VARIANT: Record<
	string,
	BadgeVariant
> = {
	[InvoiceOperationStatus.CREATED]: "gray",
	[InvoiceOperationStatus.AWAITING_TRIGGER]: "gray",
	[InvoiceOperationStatus.READY]: "gray",
	[InvoiceOperationStatus.HELD]: "warning",
	[InvoiceOperationStatus.SENDING]: "info",
	[InvoiceOperationStatus.RETRY_SCHEDULED]: "warning",
	[InvoiceOperationStatus.WAITING_CONFIRMATION]: "warning",
	[InvoiceOperationStatus.PROVIDER_STATUS_RECHECK]: "info",
	[InvoiceOperationStatus.SUCCEEDED]: "success",
	[InvoiceOperationStatus.FAILED_PERMANENT]: "danger",
	[InvoiceOperationStatus.FAILED_RETRY_EXHAUSTED]: "danger",
	[InvoiceOperationStatus.FAILED_UNKNOWN]: "danger",
	[InvoiceOperationStatus.SELLER_ACTION_REQUIRED]: "warning",
	[InvoiceOperationStatus.CANCEL_REQUESTED]: "warning",
	[InvoiceOperationStatus.CANCEL_BLOCKED_UNKNOWN]: "danger",
	[InvoiceOperationStatus.CANCELLED_BY_ADMIN]: "gray",
	[InvoiceOperationStatus.MANUAL_PROCESS_ALLOWED]: "warning",
	[InvoiceOperationStatus.RESOLVED_EXTERNALLY]: "success",
	[InvoiceOperationStatus.NOT_APPLICABLE]: "gray",
	[InvoiceOperationStatus.CANCELLED_BEFORE_ISSUE]: "gray",
};

export const TAX_REVIEW_STATUS_NOT_STARTED = "NOT_STARTED";

export const TAX_REVIEW_STATUS_BADGE_VARIANT: Record<string, BadgeVariant> = {
	[TAX_REVIEW_STATUS_NOT_STARTED]: "gray",
	[SellerTaxReviewStatus.DRAFT]: "gray",
	[SellerTaxReviewStatus.SUBMITTED]: "info",
	[SellerTaxReviewStatus.UNDER_REVIEW]: "info",
	[SellerTaxReviewStatus.SUPPLEMENT_REQUIRED]: "warning",
	[SellerTaxReviewStatus.SELF_ISSUE_PENDING]: "warning",
	[SellerTaxReviewStatus.APPROVED_INVOICE_REQUIRED]: "success",
	[SellerTaxReviewStatus.APPROVED_INVOICE_EXEMPT]: "success",
	[SellerTaxReviewStatus.REJECTED]: "danger",
	[SellerTaxReviewStatus.EXPIRED]: "danger",
	[SellerTaxReviewStatus.REVOKED]: "danger",
};

export const PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT: Record<
	string,
	BadgeVariant
> = {
	[InvoiceProviderAccountStatus.NOT_STARTED]: "gray",
	[InvoiceProviderAccountStatus.NOT_CONFIGURED]: "warning",
	[InvoiceProviderAccountStatus.CONFIG_ERROR]: "danger",
	[InvoiceProviderAccountStatus.CREDENTIAL_SUBMITTED]: "warning",
	[InvoiceProviderAccountStatus.CREDENTIAL_VERIFYING]: "info",
	[InvoiceProviderAccountStatus.ACTIVE]: "success",
	[InvoiceProviderAccountStatus.ROTATION_PENDING]: "info",
	[InvoiceProviderAccountStatus.INVALID_CREDENTIAL]: "danger",
	[InvoiceProviderAccountStatus.PROVIDER_REJECTED]: "danger",
	[InvoiceProviderAccountStatus.PROVIDER_UNAVAILABLE]: "warning",
	[InvoiceProviderAccountStatus.DEGRADED]: "warning",
	[InvoiceProviderAccountStatus.SUSPENDED]: "gray",
	[InvoiceProviderAccountStatus.REVOKED]: "gray",
};

export const COMPLAINT_STATUS_BADGE_VARIANT: Record<string, BadgeVariant> = {
	[InvoiceComplaintStatus.OPEN]: "info",
	[InvoiceComplaintStatus.SELLER_RESPONDED]: "info",
	[InvoiceComplaintStatus.OVERDUE]: "danger",
	[InvoiceComplaintStatus.ESCALATED_TO_ADM]: "warning",
	[InvoiceComplaintStatus.RESOLVED]: "success",
	[InvoiceComplaintStatus.VIOLATION_CONFIRMED]: "danger",
	[InvoiceComplaintStatus.WITHDRAWN]: "gray",
};

export const DOCUMENT_STATUS_BADGE_VARIANT: Record<string, BadgeVariant> = {
	[InvoiceDocumentStatus.PENDING]: "info",
	[InvoiceDocumentStatus.ISSUING]: "info",
	[InvoiceDocumentStatus.ISSUED]: "success",
	[InvoiceDocumentStatus.ISSUE_FAILED]: "danger",
	[InvoiceDocumentStatus.AWAITING_MANUAL]: "warning",
	[InvoiceDocumentStatus.VOIDING]: "info",
	[InvoiceDocumentStatus.VOIDED]: "gray",
	[InvoiceDocumentStatus.SUPERSEDED]: "gray",
	[InvoiceDocumentStatus.CANCELLED_BEFORE_ISSUE]: "gray",
	[InvoiceDocumentStatus.NOT_APPLICABLE]: "gray",
	[InvoiceDocumentStatus.RESOLVED_EXTERNALLY]: "success",
};

export const FULFILLMENT_MODE_BADGE_VARIANT: Record<string, BadgeVariant> = {
	[InvoiceFulfillmentMode.AMEGO_AUTO]: "success",
	[InvoiceFulfillmentMode.SELLER_SELF_ISSUE]: "gray",
	[InvoiceFulfillmentMode.PLATFORM_RECEIPT]: "info",
	[InvoiceFulfillmentMode.LEGACY_MANUAL]: "gray",
};
