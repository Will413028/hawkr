package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestRevealGroundsRequireAKnownReason(t *testing.T) {
	for _, reason := range RevealReasons() {
		if err := (RevealGrounds{Reason: reason}).Validate(); err != nil {
			t.Errorf("%s without a case reference: %v", reason, err)
		}
	}
	for _, reason := range []RevealReason{"", "9", "buyer_complaint"} {
		if err := (RevealGrounds{Reason: reason}).Validate(); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("reason %q: %v", reason, err)
		}
	}
}

func TestRevealGroundsCheckAGivenCaseReference(t *testing.T) {
	if err := (RevealGrounds{Reason: RevealReasonLegalRequest, CaseReference: "HK-1"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{" ", "HK-", " HK-1", "HK-1 "} {
		err := (RevealGrounds{Reason: RevealReasonLegalRequest, CaseReference: ref}).Validate()
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("case reference %q: %v", ref, err)
		}
	}
}
