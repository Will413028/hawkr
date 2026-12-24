package stripe

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func disputeEventBody(typ, id string) string {
	return `{"id":"evt_1","object":"event","type":"` + typ + `","data":{"object":{"id":"` + id + `","object":"dispute","payment_intent":"pi_1","status":"won"}}}`
}

func TestParsePaymentEventAcceptsDisputeEventsByTheDisputeID(t *testing.T) {
	for _, typ := range []string{"charge.dispute.created", "charge.dispute.updated", "charge.dispute.closed", "charge.dispute.funds_withdrawn", "charge.dispute.funds_reinstated"} {
		body := disputeEventBody(typ, "du_1")
		ev, err := webhookClient(t).ParsePaymentEvent(header(clock, sign(testSecret, clock, body)), []byte(body))
		if err != nil || ev.ID != "evt_1" || ev.ObjectType != PaymentObjectDispute || ev.ObjectID != "du_1" {
			t.Errorf("%s：%+v %v", typ, ev, err)
		}
	}
}

func TestParsePaymentEventRefusesABadlySignedDisputeEvent(t *testing.T) {
	body := disputeEventBody("charge.dispute.created", "du_1")
	for name, h := range map[string]http.Header{"wrong secret": header(clock, sign("whsec_other", clock, body)), "no header": {}} {
		if _, err := webhookClient(t).ParsePaymentEvent(h, []byte(body)); !errors.Is(err, ErrSignature) {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}

func TestParsePaymentEventRefusesADisputeWithoutAnID(t *testing.T) {
	body := disputeEventBody("charge.dispute.created", "")
	if _, err := webhookClient(t).ParsePaymentEvent(header(clock, sign(testSecret, clock, body)), []byte(body)); !errors.Is(err, ErrMalformed) {
		t.Errorf("err=%v", err)
	}
}

const disputeJSON = `{"id":"du_1","object":"dispute","amount":10000,"currency":"twd","reason":"fraudulent","status":"needs_response","created":1780000000,"payment_intent":"pi_1","evidence":{"customer_purchase_ip":"plain-ip-value"}}`

func TestGetDisputeReadsTheDisputeAndKeepsTheEvidenceOutOfTheLog(t *testing.T) {
	lg, buf := capture()
	s := &stub{resp: func(int) (int, string, http.Header) { return 200, disputeJSON, nil }}
	c := newTestClient(t, s, func(cfg *Config) { cfg.Logger = lg })
	d, err := c.GetDispute(context.Background(), "du_1")
	if err != nil {
		t.Fatal(err)
	}
	want := Dispute{ID: "du_1", PaymentIntentID: "pi_1", Status: "needs_response", Created: time.Unix(1780000000, 0).UTC(), Amount: 10000, Currency: "twd"}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("dispute=%+v", d)
	}
	if reqs := s.requests(); len(reqs) != 1 || reqs[0].URI != "/v1/disputes/du_1" {
		t.Fatalf("requests=%+v", reqs)
	}
	mustNotContain(t, buf.String(), "plain-ip-value")
}

func TestListDisputesPagesThroughAllOfThemWithTheCreatedBound(t *testing.T) {
	second := strings.Replace(disputeJSON, `"du_1"`, `"du_2"`, 1)
	s := &stub{resp: func(n int) (int, string, http.Header) {
		if n == 1 {
			return 200, `{"object":"list","has_more":true,"data":[` + disputeJSON + `]}`, nil
		}
		return 200, `{"object":"list","has_more":false,"data":[` + second + `]}`, nil
	}}
	got, err := newTestClient(t, s).ListDisputes(context.Background(), time.Unix(1770000000, 0))
	if err != nil || len(got) != 2 || got[0].ID != "du_1" || got[1].ID != "du_2" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	reqs := s.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests=%+v", reqs)
	}
	first, err := url.QueryUnescape(reqs[0].URI)
	if err != nil || !strings.Contains(first, "created[gte]=1770000000") || !strings.Contains(reqs[1].URI, "starting_after=du_1") {
		t.Fatalf("requests=%+v", reqs)
	}
}

func TestGetDisputeReadsTheBalanceTransactions(t *testing.T) {
	body := strings.Replace(disputeJSON, `"evidence"`, `"balance_transactions":[{"id":"txn_1","object":"balance_transaction","currency":"usd","amount":-1007,"fee":1500},{"id":"txn_2","object":"balance_transaction","currency":"usd","amount":1007,"fee":0}],"evidence"`, 1)
	s := &stub{resp: func(int) (int, string, http.Header) { return 200, body, nil }}
	d, err := newTestClient(t, s).GetDispute(context.Background(), "du_1")
	if err != nil {
		t.Fatal(err)
	}
	want := []BalanceTransaction{{ID: "txn_1", Currency: "usd", Amount: -1007, Fee: 1500}, {ID: "txn_2", Currency: "usd", Amount: 1007}}
	if !reflect.DeepEqual(d.Balance, want) {
		t.Fatalf("balance=%+v", d.Balance)
	}
}

func TestListDisputesNeedsALowerBound(t *testing.T) {
	s := &stub{resp: func(int) (int, string, http.Header) { return 200, `{}`, nil }}
	if _, err := newTestClient(t, s).ListDisputes(context.Background(), time.Time{}); !errors.Is(err, errNoLowerBound) {
		t.Fatalf("err=%v", err)
	}
}
