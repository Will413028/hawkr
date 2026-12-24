package model

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

type RevealReason string

const (
	RevealReasonBuyerComplaint    RevealReason = "BUYER_COMPLAINT"
	RevealReasonDeliveryDispute   RevealReason = "DELIVERY_DISPUTE"
	RevealReasonLegalRequest      RevealReason = "LEGAL_REQUEST"
	RevealReasonRiskInvestigation RevealReason = "RISK_INVESTIGATION"
)

func RevealReasons() []RevealReason {
	return []RevealReason{RevealReasonBuyerComplaint, RevealReasonDeliveryDispute, RevealReasonLegalRequest, RevealReasonRiskInvestigation}
}

type RevealGrounds struct {
	Reason        RevealReason
	CaseReference string
}

func (g RevealGrounds) Validate() error {
	if !slices.Contains(RevealReasons(), g.Reason) {
		return apperr.InvalidInputOn([]string{"reason"}, "必須選擇揭露理由")
	}
	return reveal.CheckCaseReference(g.CaseReference)
}

var ErrPersonalDataCleared = apperr.FailedPrecondition("the recipient details were removed after the retention period").WithReason(apperr.ReasonOrderPersonalDataCleared)

type RevealedContact struct {
	Recipient Recipient
	BuyerNote string
}

type RevealedReturn struct {
	ReturnAddress *ShippingRecipient
	Evidence      []AfterSaleEvidence
	Label         *AfterSaleEvidence
}
