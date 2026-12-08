package usecase

import (
	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

type CorrectionRoute int

const (
	RouteReject CorrectionRoute = iota

	RouteUpdateBeforeIssue

	RouteVoidAndReissue

	RouteOperationInProgress
)

type CorrectionFacts struct {
	DocumentStatus string

	OperationOpen bool

	TrackSufficient bool

	CarrierValid bool

	WithinVoidDeadline bool

	NoExistingAllowance bool

	ProviderAvailable bool

	AlreadyReported bool
}

type CorrectionDecision struct {
	Route CorrectionRoute

	RejectReason string
}

func decideCorrectionRoute(f CorrectionFacts) CorrectionDecision {
	issued := f.DocumentStatus == codemeta.InvoiceDocumentStatusIssued.Value

	if !issued {
		if f.OperationOpen {
			return CorrectionDecision{Route: RouteUpdateBeforeIssue}
		}
		if isDocumentInProgress(f.DocumentStatus) {
			return CorrectionDecision{Route: RouteOperationInProgress}
		}
		return CorrectionDecision{
			Route:        RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value,
		}
	}

	switch {
	case f.AlreadyReported:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonAlreadyReported.Value}
	case !f.WithinVoidDeadline:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value}
	case !f.NoExistingAllowance:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonAllowanceExists.Value}
	case !f.TrackSufficient:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonTrackInsufficient.Value}
	case !f.CarrierValid:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonCarrierInvalid.Value}
	case !f.ProviderAvailable:
		return CorrectionDecision{Route: RouteReject,
			RejectReason: codemeta.InvoiceCorrectionRejectReasonProviderUnavailable.Value}
	}

	return CorrectionDecision{Route: RouteVoidAndReissue}
}

func isDocumentInProgress(status string) bool {
	switch status {
	case codemeta.InvoiceDocumentStatusIssuing.Value,
		codemeta.InvoiceDocumentStatusVoiding.Value:
		return true
	default:
		return false
	}
}
