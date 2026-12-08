package domain

import (
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

type FulfillmentInput struct {
	TotalActualAmount int64

	SellerReviewStatus string

	ProviderStatus string

	AutomationCutoverAt *time.Time

	InvoiceDate time.Time

	HasPlatformFundedDiscount bool
	IsConsolidatedOrder       bool
	HasMixedTaxCategory       bool

	BuyerHasTaxID bool

	SellerReceiptAuthorized bool
}

type FulfillmentDecision struct {
	FulfillmentMode     string
	DocumentKind        string
	DocumentStatus      string
	NotApplicableReason string
	ManualReasonCode    string
}

func ResolveFulfillmentMode(in FulfillmentInput) FulfillmentDecision {
	kind := documentKindOf(in.BuyerHasTaxID)

	if in.TotalActualAmount <= 0 {
		return FulfillmentDecision{
			FulfillmentMode:     codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			DocumentKind:        kind,
			DocumentStatus:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
			NotApplicableReason: codemeta.InvoiceNotApplicableReasonZeroAmount.Value,
		}
	}

	switch in.SellerReviewStatus {
	case codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value:
		if !in.SellerReceiptAuthorized {
			return FulfillmentDecision{
				FulfillmentMode:  codemeta.InvoiceFulfillmentModePlatformReceipt.Value,
				DocumentKind:     codemeta.InvoiceDocumentKindReceipt.Value,
				DocumentStatus:   codemeta.InvoiceDocumentStatusAwaitingManual.Value,
				ManualReasonCode: codemeta.InvoiceManualReasonReceiptAuthMissing.Value,
			}
		}
		return FulfillmentDecision{
			FulfillmentMode: codemeta.InvoiceFulfillmentModePlatformReceipt.Value,
			DocumentKind:    codemeta.InvoiceDocumentKindReceipt.Value,
			DocumentStatus:  codemeta.InvoiceDocumentStatusPending.Value,
		}
	case codemeta.SellerTaxReviewStatusSelfIssuePending.Value:
		return FulfillmentDecision{
			FulfillmentMode:     codemeta.InvoiceFulfillmentModeSellerSelfIssue.Value,
			DocumentKind:        kind,
			DocumentStatus:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
			NotApplicableReason: codemeta.InvoiceNotApplicableReasonSelfIssue.Value,
		}
	case codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value:
	default:
		return FulfillmentDecision{
			FulfillmentMode:     codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			DocumentKind:        kind,
			DocumentStatus:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
			NotApplicableReason: codemeta.InvoiceNotApplicableReasonTaxProfileNotApproved.Value,
		}
	}

	if !providerUsable(in.ProviderStatus) {
		return FulfillmentDecision{
			FulfillmentMode:     codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			DocumentKind:        kind,
			DocumentStatus:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
			NotApplicableReason: codemeta.InvoiceNotApplicableReasonProviderNotActive.Value,
		}
	}

	if in.AutomationCutoverAt == nil || in.InvoiceDate.Before(*in.AutomationCutoverAt) {
		return FulfillmentDecision{
			FulfillmentMode:     codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			DocumentKind:        kind,
			DocumentStatus:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
			NotApplicableReason: codemeta.InvoiceNotApplicableReasonCutoverNotReached.Value,
		}
	}

	if reason := failClosedReason(in); reason != "" {
		return FulfillmentDecision{
			FulfillmentMode:  codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			DocumentKind:     kind,
			DocumentStatus:   codemeta.InvoiceDocumentStatusAwaitingManual.Value,
			ManualReasonCode: reason,
		}
	}

	return FulfillmentDecision{
		FulfillmentMode: codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
		DocumentKind:    kind,
		DocumentStatus:  codemeta.InvoiceDocumentStatusPending.Value,
	}
}

func (p SellerTaxProfile) SelfIssueEffective() bool {
	return p.ReviewStatus == codemeta.SellerTaxReviewStatusSelfIssuePending.Value
}

func documentKindOf(buyerHasTaxID bool) string {
	if buyerHasTaxID {
		return codemeta.InvoiceDocumentKindB2b.Value
	}
	return codemeta.InvoiceDocumentKindB2c.Value
}

func providerUsable(status string) bool {
	switch status {
	case codemeta.InvoiceProviderAccountStatusActive.Value,
		codemeta.InvoiceProviderAccountStatusDegraded.Value:
		return true
	default:
		return false
	}
}

func failClosedReason(in FulfillmentInput) string {
	switch {
	case in.HasPlatformFundedDiscount:
		return codemeta.InvoiceManualReasonPlatformFundedDiscount.Value
	case in.IsConsolidatedOrder:
		return codemeta.InvoiceManualReasonConsolidatedOrder.Value
	case in.HasMixedTaxCategory:
		return codemeta.InvoiceManualReasonMixedTaxCategory.Value
	default:
		return ""
	}
}
