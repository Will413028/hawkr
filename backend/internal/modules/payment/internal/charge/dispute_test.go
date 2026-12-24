package charge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func disputeObject() map[string]any {
	return map[string]any{"id": "du_x", "object": "dispute", "amount": 10000, "currency": "twd", "reason": "fraudulent", "status": "needs_response", "created": 1780000000, "payment_intent": "pi_x"}
}

func TestStripeDisputeSnapshotsCarryTheStateAndTheDisputedAmount(t *testing.T) {
	rig := newStripeRig(t, func(w http.ResponseWriter, _ recordedRequest) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(disputeObject())
	})
	got, err := rig.adapter.GetDispute(context.Background(), "du_x")
	if err != nil {
		t.Fatal(err)
	}
	want := DisputeSnapshot{ExternalID: "du_x", ExternalPaymentID: "pi_x", Status: DisputeNeedsResponse, OpenedAt: time.Unix(1780000000, 0).UTC(), Amount: 100, Currency: "TWD"}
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

func TestStripeTheDisputeDebitIsTheNetOfTheBalanceTransactionsWithoutTheFees(t *testing.T) {
	bt := func(id, currency string, amount, fee int) map[string]any {
		return map[string]any{"id": id, "object": "balance_transaction", "currency": currency, "amount": amount, "fee": fee}
	}
	for _, c := range []struct {
		name  string
		list  []any
		want  *DisputeDebit
		fails bool
	}{
		{name: "no records yet", list: []any{}},
		{name: "withdrawn", list: []any{bt("t1", "usd", -1007, 1500)}, want: &DisputeDebit{Amount: 1007, Currency: "USD"}},
		{name: "partly reinstated", list: []any{bt("t1", "usd", -1007, 1500), bt("t2", "usd", 400, 0)}, want: &DisputeDebit{Amount: 607, Currency: "USD"}},
		{name: "reinstated beyond the withdrawal", list: []any{bt("t1", "usd", -1007, 0), bt("t2", "usd", 1010, 0)}, want: &DisputeDebit{Currency: "USD"}},
		{name: "mixed currencies", list: []any{bt("t1", "usd", -1007, 0), bt("t2", "twd", 100, 0)}, fails: true},
	} {
		rig := newStripeRig(t, func(w http.ResponseWriter, _ recordedRequest) {
			w.Header().Set("Content-Type", "application/json")
			obj := disputeObject()
			obj["balance_transactions"] = c.list
			_ = json.NewEncoder(w).Encode(obj)
		})
		got, err := rig.adapter.GetDispute(context.Background(), "du_x")
		if err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		if (got.DebitErr != nil) != c.fails || !reflect.DeepEqual(got.Debit, c.want) {
			t.Errorf("%s：debit=%+v err=%v", c.name, got.Debit, got.DebitErr)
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
