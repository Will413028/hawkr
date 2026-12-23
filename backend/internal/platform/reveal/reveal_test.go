package reveal

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestContactGroundsNeedAKnownReason(t *testing.T) {
	for _, reason := range ContactReasons() {
		if err := (ContactGrounds{Reason: reason}).Validate(); err != nil {
			t.Errorf("Validate(%q) = %v", reason, err)
		}
	}
	for _, reason := range []ContactReason{"", "9", "user_support", "DELIVERY_DISPUTE"} {
		var invalid *apperr.Error
		if err := (ContactGrounds{Reason: reason}).Validate(); !errors.As(err, &invalid) || len(invalid.FieldViolations()) != 1 || invalid.FieldViolations()[0].Field != "reason" {
			t.Errorf("Validate(%q) = %v", reason, err)
		}
	}
}

func TestContactGroundsCheckTheCaseReference(t *testing.T) {
	if err := (ContactGrounds{Reason: ContactReasonLegalRequest, CaseReference: "HK-1"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"HK", " HK-1", "HKHK"} {
		if err := (ContactGrounds{Reason: ContactReasonLegalRequest, CaseReference: ref}).Validate(); err == nil {
			t.Errorf("case reference %q was accepted", ref)
		}
	}
}

func TestContactGroundsAuditDetail(t *testing.T) {
	got := ContactGrounds{Reason: ContactReasonUserSupport}.AuditDetail()
	if want := map[string]any{"reason": "USER_SUPPORT"}; !reflect.DeepEqual(got, want) {
		t.Errorf("detail = %v, want %v", got, want)
	}
	got = ContactGrounds{Reason: ContactReasonRiskInvestigation, CaseReference: "HK-7"}.AuditDetail()
	if want := map[string]any{"reason": "RISK_INVESTIGATION", "case_reference": "HK-7"}; !reflect.DeepEqual(got, want) {
		t.Errorf("detail = %v, want %v", got, want)
	}
}
