package profile

import (
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestRevealEntryRecordsTheGroundsAndNothingElse(t *testing.T) {
	actor := adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "reveal"}
	got := revealEntry(actor, idfixture.Store(42), reveal.ContactGrounds{Reason: reveal.ContactReasonReviewFollowUp})
	want := adminaudit.Entry{Actor: actor, TargetType: "store", TargetID: idfixture.Store(42).String(), Detail: map[string]any{"reason": "REVIEW_FOLLOW_UP"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entry = %+v, want %+v", got, want)
	}
}
