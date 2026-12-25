package reveal

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
)

type Error struct {
	CaseReference auditreason.CaseReferenceIssue
	err           *apperr.Error
}

func (e *Error) Error() string { return e.err.Error() }
func (e *Error) Unwrap() error { return e.err }

func CheckCaseReference(ref string) error {
	if ref == "" {
		return nil
	}
	if issue := auditreason.CheckCaseReferenceIssue(ref); issue != auditreason.CaseReferenceOK {
		return &Error{CaseReference: issue, err: apperr.DeveloperOnly(apperr.KindInvalidInput, "case_reference is not valid").On("case_reference")}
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
		return &Error{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "a reveal reason is required").On("reason")}
	}
	return CheckCaseReference(g.CaseReference)
}

func (g ContactGrounds) AuditDetail() map[string]any {
	return AuditDetail(string(g.Reason), g.CaseReference)
}
