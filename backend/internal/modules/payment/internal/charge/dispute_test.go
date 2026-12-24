package charge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
)

func disputeObject() map[string]any {
	return map[string]any{"id": "du_x", "object": "dispute", "amount": 10000, "currency": "twd", "reason": "fraudulent", "status": "needs_response", "created": 1780000000, "payment_intent": "pi_x"}
}

func TestStripeDisputeSnapshotsCarryOnlyTheStateFacts(t *testing.T) {
	rig := newStripeRig(t, func(w http.ResponseWriter, _ recordedRequest) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(disputeObject())
	})
	got, err := rig.adapter.GetDispute(context.Background(), "du_x")
	if err != nil {
		t.Fatal(err)
	}
	want := DisputeSnapshot{ExternalID: "du_x", ExternalPaymentID: "pi_x", Status: DisputeNeedsResponse, OpenedAt: time.Unix(1780000000, 0).UTC()}
	if got != want {
		t.Fatalf("snapshot=%+v", got)
	}
}

func TestStripeAMissingDisputeIsAPermanentReadError(t *testing.T) {
	rig := newStripeRig(t, fixed(fixture{Status: 404, Body: json.RawMessage(`{"error":{"type":"invalid_request_error","code":"resource_missing","message":"no"}}`)}))
	if _, err := rig.adapter.GetDispute(context.Background(), "du_x"); !errors.Is(err, ErrPermanent) {
		t.Fatalf("err=%v", err)
	}
}

func TestOnlyTheFourFinishedDisputeStatusesAreClosed(t *testing.T) {
	for status, closed := range map[DisputeStatus]bool{
		"won": true, "lost": true, "warning_closed": true, "prevented": true,
		"warning_needs_response": false, "warning_under_review": false, "needs_response": false, "under_review": false,
		"appeal_needs_response": false, "appeal_under_review": false, "something_new": false,
	} {
		if status.Closed() != closed || status.Known() != (status != "something_new") {
			t.Errorf("%s：Closed=%v Known=%v", status, status.Closed(), status.Known())
		}
	}
}

func TestStripeRecordsADisputeInAnyCurrencyWhateverThePaymentWas(t *testing.T) {
	for _, currency := range []string{"usd", "jpy", "xyz"} {
		rig := newStripeRig(t, func(w http.ResponseWriter, _ recordedRequest) {
			w.Header().Set("Content-Type", "application/json")
			obj := disputeObject()
			obj["currency"], obj["amount"] = currency, 10001
			_ = json.NewEncoder(w).Encode(obj)
		})
		got, err := rig.adapter.GetDispute(context.Background(), "du_x")
		if err != nil || got.ExternalID != "du_x" || got.ExternalPaymentID != "pi_x" || got.Status != DisputeNeedsResponse {
			t.Errorf("%s：%+v %v", currency, got, err)
		}
	}
}

func TestOnlyADisputeRouteKeyNamesADispute(t *testing.T) {
	if id, ok := disputeOfRoute(disputeRouteKey("pdp_1")); !ok || id != "pdp_1" {
		t.Fatalf("id=%q ok=%v", id, ok)
	}
	for _, key := range []string{"du_1", "pi_1", "re_1", ""} {
		if _, ok := disputeOfRoute(key); ok {
			t.Errorf("%q 不是爭議的路由鍵", key)
		}
	}
}
