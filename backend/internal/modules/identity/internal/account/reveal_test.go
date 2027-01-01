package account

import (
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestRevealEntryRecordsTheGroundsAndNothingElse(t *testing.T) {
	actor := adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "reveal"}
	got := revealEntry(actor, idfixture.Account(42), reveal.ContactGrounds{Reason: reveal.ContactReasonUserSupport, CaseReference: "HK-7"})
	want := adminaudit.Entry{Actor: actor, TargetType: "account", TargetID: idfixture.Account(42).String(), Detail: map[string]any{"reason": "USER_SUPPORT", "case_reference": "HK-7"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entry = %+v, want %+v", got, want)
	}
}
