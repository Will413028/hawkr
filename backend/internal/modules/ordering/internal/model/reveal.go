package model

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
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
	if g.CaseReference != "" {
		if problem := auditreason.CaseReferenceProblem(g.CaseReference); problem != "" {
			return apperr.InvalidInputOn([]string{"case_reference"}, "案件編號%s", problem)
		}
	}
	return nil
}

type RevealedContact struct {
	Recipient Recipient
	BuyerNote string
}
