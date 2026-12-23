package reveal

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
)

func CheckCaseReference(ref string) error {
	if ref == "" {
		return nil
	}
	if problem := auditreason.CaseReferenceProblem(ref); problem != "" {
		return apperr.InvalidInputOn([]string{"case_reference"}, "案件編號%s", problem)
	}
	return nil
}

func AuditDetail(reason, caseReference string) map[string]any {
	detail := map[string]any{"reason": reason}
	if caseReference != "" {
		detail["case_reference"] = caseReference
	}
	return detail
}

type ContactReason string

const (
	ContactReasonUserSupport       ContactReason = "USER_SUPPORT"
	ContactReasonReviewFollowUp    ContactReason = "REVIEW_FOLLOW_UP"
	ContactReasonBuyerComplaint    ContactReason = "BUYER_COMPLAINT"
	ContactReasonLegalRequest      ContactReason = "LEGAL_REQUEST"
	ContactReasonRiskInvestigation ContactReason = "RISK_INVESTIGATION"
)

func ContactReasons() []ContactReason {
	return []ContactReason{ContactReasonUserSupport, ContactReasonReviewFollowUp, ContactReasonBuyerComplaint, ContactReasonLegalRequest, ContactReasonRiskInvestigation}
}

type ContactGrounds struct {
	Reason        ContactReason
	CaseReference string
}

func (g ContactGrounds) Validate() error {
	if !slices.Contains(ContactReasons(), g.Reason) {
		return apperr.InvalidInputOn([]string{"reason"}, "必須選擇揭露理由")
	}
	return CheckCaseReference(g.CaseReference)
}

func (g ContactGrounds) AuditDetail() map[string]any {
	return AuditDetail(string(g.Reason), g.CaseReference)
}
