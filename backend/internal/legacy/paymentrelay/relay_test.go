package paymentrelay

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type recordingJobs struct {
	args []river.JobArgs
	opts []*river.InsertOpts
}

func (q *recordingJobs) Enqueue(_ context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	q.args = append(q.args, args)
	q.opts = append(q.opts, opts)
	return nil
}

var (
	occurred = time.Date(2026, 11, 24, 17, 30, 15, 123456000, time.FixedZone("TST", 8*3600))
	wireTime = "2026-11-24T09:30:15.123456"
	paidAt   = time.Date(2026, 11, 24, 17, 29, 0, 0, time.FixedZone("TST", 8*3600))
)

func run[E any](t *testing.T, on func(*recordingJobs) func(context.Context, E) error, event E) (rabbitmq.PublishArgs, map[string]any) {
	t.Helper()
	q := &recordingJobs{}
	if err := on(q)(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if len(q.args) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(q.args))
	}
	a, ok := q.args[0].(rabbitmq.PublishArgs)
	if !ok {
		t.Fatalf("job type = %T", q.args[0])
	}
	if q.opts[0] == nil || q.opts[0].MaxAttempts != rabbitmq.InsertOpts().MaxAttempts {
		t.Fatalf("publish opts = %+v", q.opts[0])
	}
	var payload map[string]any
	if err := json.Unmarshal(a.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(a.EventID); err != nil || a.EventID != payload["event_id"] {
		t.Fatalf("PublishArgs.EventID = %q, body event_id = %v: want the same UUID", a.EventID, payload["event_id"])
	}
	return a, payload
}

type stubOwner struct {
	owned map[string]bool
	err   error
	calls int
}

func (s *stubOwner) OwnsOrder(_ context.Context, orderNo string) (bool, error) {
	s.calls++
	if s.err != nil {
		return false, s.err
	}
	return s.owned[orderNo], nil
}

func onPayment(q *recordingJobs) func(context.Context, payment.PaymentChanged) error {
	return OnPaymentChanged(q, &stubOwner{})
}

func onRefund(q *recordingJobs) func(context.Context, payment.RefundChanged) error {
	return OnRefundChanged(q, &stubOwner{})
}

func check(t *testing.T, a rabbitmq.PublishArgs, payload map[string]any, key string, want map[string]any) {
	t.Helper()
	if a.Exchange != "payment.events" || a.RoutingKey != key {
		t.Errorf("published to %s/%s, want payment.events/%s", a.Exchange, a.RoutingKey, key)
	}
	want["event_id"] = a.EventID
	if !reflect.DeepEqual(payload, want) {
		t.Errorf("%s payload\n got  %#v\n want %#v", key, payload, want)
	}
}

func changed(status payment.PaymentStatus) payment.PaymentChanged {
	return payment.PaymentChanged{
		OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 7, Amount: 350, Provider: "stripe",
		Orders: []payment.PaymentOrderReceivable{{ID: uuid.NewV7(), OrderNo: "O20261124001", StoreID: 91, Amount: 350, Currency: "TWD"}},
		Status: status, Previous: payment.PaymentAwaitingPayment,
	}
}

func TestAPaymentOfTwoOrdersRelaysOneMessagePerOrderWithItsOwnAmount(t *testing.T) {
	t.Parallel()
	e := changed(payment.PaymentSucceeded)
	e.PaidAt = &paidAt
	e.Amount = 350
	e.Orders = []payment.PaymentOrderReceivable{{OrderNo: "OA", StoreID: 91, Amount: 100, Currency: "TWD"}, {OrderNo: "OB", StoreID: 92, Amount: 250, Currency: "TWD"}}
	q := &recordingJobs{}
	if err := OnPaymentChanged(q, &stubOwner{})(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if len(q.args) != 2 {
		t.Fatalf("enqueued %d jobs, want one per order", len(q.args))
	}
	seen := map[string]float64{}
	ids := map[string]bool{}
	for _, a := range q.args {
		pa, ok := a.(rabbitmq.PublishArgs)
		if !ok {
			t.Fatalf("job type = %T", a)
		}
		var payload map[string]any
		if err := json.Unmarshal(pa.Body, &payload); err != nil {
			t.Fatal(err)
		}
		seen[payload["order_id"].(string)] = payload["amount"].(float64)
		ids[pa.EventID] = true
	}
	if seen["OA"] != 100 || seen["OB"] != 250 || len(ids) != 2 {
		t.Fatalf("per-order amounts = %v, distinct event ids = %d", seen, len(ids))
	}
}

func TestAPaymentWithoutOrdersIsRefusedInsteadOfRelayingNothing(t *testing.T) {
	t.Parallel()
	e := changed(payment.PaymentSucceeded)
	e.Orders = nil
	if err := OnPaymentChanged(&recordingJobs{}, &stubOwner{})(context.Background(), e); err == nil {
		t.Fatal("a payment without order receivables must not be silently dropped")
	}
}

func TestPaymentSuccessWire(t *testing.T) {
	t.Parallel()
	e := changed(payment.PaymentSucceeded)
	e.PaidAt = &paidAt
	a, got := run(t, onPayment, e)
	check(t, a, got, "payment.success", map[string]any{
		"event_type": "payment.success", "aggregate_type": "payment", "aggregate_id": "O20261124001", "occurred_at": wireTime,
		"trade_no": "O20261124001", "order_id": "O20261124001", "buyer_id": "7", "amount": float64(350),
		"provider_trade_no": "", "payment_type": "", "pay_time": "2026-11-24T09:29:00",
	})
}

func TestPaymentFailedWire(t *testing.T) {
	t.Parallel()
	e := changed(payment.PaymentCreateFailed)
	e.LastError = "amount_too_small"
	a, got := run(t, onPayment, e)
	check(t, a, got, "payment.failed", map[string]any{
		"event_type": "payment.failed", "aggregate_type": "payment", "aggregate_id": "O20261124001", "occurred_at": wireTime,
		"trade_no": "O20261124001", "order_id": "O20261124001", "buyer_id": "7", "amount": float64(350), "provider_message": "amount_too_small",
	})
}

func TestPaymentClosedWire(t *testing.T) {
	t.Parallel()
	a, got := run(t, onPayment, changed(payment.PaymentCanceled))
	check(t, a, got, "payment.closed", map[string]any{
		"event_type": "payment.closed", "aggregate_type": "payment", "aggregate_id": "O20261124001", "occurred_at": wireTime,
		"trade_no": "O20261124001", "order_id": "O20261124001", "buyer_id": "7", "amount": float64(350), "closed_at": wireTime,
	})
}

func refundChanged(status payment.PaymentRefundStatus) payment.RefundChanged {
	return payment.RefundChanged{
		OccurredAt: occurred, RefundID: uuid.NewV7(), PaymentID: uuid.NewV7(), OrderNo: "O20261124001", StoreID: 91, BuyerID: 7, Amount: 120, Currency: "TWD",
		RequestKey: "C77-0", Status: status, Previous: payment.RefundRefunding,
	}
}

func TestRefundSucceededWire(t *testing.T) {
	t.Parallel()
	a, got := run(t, onRefund, refundChanged(payment.RefundSucceeded))
	check(t, a, got, "refund.succeeded", map[string]any{
		"event_type": "refund.succeeded", "aggregate_type": "refund", "aggregate_id": "C77-0", "occurred_at": wireTime,
		"refundNo": "C77-0", "tradeNo": "O20261124001", "orderId": "O20261124001", "amount": float64(120),
		"providerRefundNo": "", "payuniStatus": "", "payuniMessage": "",
		"completedAt": wireTime, "occurredAt": wireTime,
	})
}

func TestRefundFailedWire(t *testing.T) {
	t.Parallel()
	e := refundChanged(payment.RefundFailed)
	e.FailureReason = "provider:expired_or_canceled_card"
	a, got := run(t, onRefund, e)
	check(t, a, got, "refund.failed", map[string]any{
		"event_type": "refund.failed", "aggregate_type": "refund", "aggregate_id": "C77-0", "occurred_at": wireTime,
		"refundNo": "C77-0", "tradeNo": "O20261124001", "orderId": "O20261124001", "amount": float64(120),
		"payuniStatus": "", "payuniMessage": "provider:expired_or_canceled_card", "occurredAt": wireTime,
	})
}

func TestNonTerminalAndUnknownStatuses(t *testing.T) {
	t.Parallel()
	for _, s := range []payment.PaymentStatus{payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentAnomaly} {
		q := &recordingJobs{}
		if err := OnPaymentChanged(q, &stubOwner{})(context.Background(), changed(s)); err != nil || len(q.args) != 0 {
			t.Errorf("%s: err=%v jobs=%d, want none", s, err, len(q.args))
		}
	}
	for _, s := range []payment.PaymentRefundStatus{payment.RefundPending, payment.RefundRefunding, payment.RefundAnomaly} {
		q := &recordingJobs{}
		if err := OnRefundChanged(q, &stubOwner{})(context.Background(), refundChanged(s)); err != nil || len(q.args) != 0 {
			t.Errorf("%s: err=%v jobs=%d, want none", s, err, len(q.args))
		}
	}
	if err := OnPaymentChanged(&recordingJobs{}, &stubOwner{})(context.Background(), changed("")); err == nil {
		t.Error("an empty payment status must be an error")
	}
	if err := OnRefundChanged(&recordingJobs{}, &stubOwner{})(context.Background(), refundChanged("MYSTERY")); err == nil {
		t.Error("an unknown refund status must be an error")
	}
}

func TestEveryEventGetsItsOwnID(t *testing.T) {
	t.Parallel()
	q := &recordingJobs{}
	for range 2 {
		if err := OnPaymentChanged(q, &stubOwner{})(context.Background(), changed(payment.PaymentCanceled)); err != nil {
			t.Fatal(err)
		}
	}
	if q.args[0].(rabbitmq.PublishArgs).EventID == q.args[1].(rabbitmq.PublishArgs).EventID {
		t.Fatal("two events share an event id")
	}
}

func TestRoutingKeysMatchEventsCSV(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../../../docs/plans/2026-09-24-go-modular-monolith/events.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{}
	for _, r := range rows[1:] {
		if r[1] == "payment.events" && r[2] == "payment-service" && !strings.HasPrefix(r[8], "removed") {
			live[r[0]] = true
		}
	}
	paid := paidAt
	sent := map[string]string{}
	for _, tc := range []struct {
		a rabbitmq.PublishArgs
	}{
		{func() rabbitmq.PublishArgs {
			e := changed(payment.PaymentSucceeded)
			e.PaidAt = &paid
			a, _ := run(t, onPayment, e)
			return a
		}()},
		{func() rabbitmq.PublishArgs { a, _ := run(t, onPayment, changed(payment.PaymentCreateFailed)); return a }()},
		{func() rabbitmq.PublishArgs { a, _ := run(t, onPayment, changed(payment.PaymentCanceled)); return a }()},
		{func() rabbitmq.PublishArgs {
			a, _ := run(t, onRefund, refundChanged(payment.RefundSucceeded))
			return a
		}()},
		{func() rabbitmq.PublishArgs { a, _ := run(t, onRefund, refundChanged(payment.RefundFailed)); return a }()},
	} {
		sent[tc.a.RoutingKey] = tc.a.Exchange
	}
	for key, exchange := range sent {
		if !live[key] || exchange != "payment.events" {
			t.Errorf("%s on %s is not a live payment-service event in events.csv", key, exchange)
		}
	}
	if len(sent) != 5 {
		t.Errorf("relay sent %d distinct routing keys, want 5: %v", len(sent), sent)
	}
}

func TestAnOrderWhoseBookingUnitIsNotWholeIsNeverRelayedAndFailsTheJob(t *testing.T) {
	t.Parallel()
	q := &recordingJobs{}
	e := changed(payment.PaymentSucceeded)
	e.PaidAt = &paidAt
	e.Orders = []payment.PaymentOrderReceivable{{OrderNo: "OA", StoreID: 91, Amount: 100, Currency: "TWD"}, {OrderNo: "OB", StoreID: 92, Amount: 250, Currency: "USD"}}
	if err := OnPaymentChanged(q, &stubOwner{})(context.Background(), e); err == nil {
		t.Fatal("a USD order must fail the relay instead of publishing a whole-unit amount")
	}
	if len(q.args) != 0 {
		t.Fatalf("nothing may be published when any order is refused, got %d", len(q.args))
	}
	for _, status := range []payment.PaymentRefundStatus{payment.RefundSucceeded, payment.RefundFailed} {
		r := refundChanged(status)
		r.Currency = "USD"
		if err := OnRefundChanged(q, &stubOwner{})(context.Background(), r); err == nil || len(q.args) != 0 {
			t.Fatalf("%s: err=%v published=%d", status, err, len(q.args))
		}
		r.Currency = ""
		if err := OnRefundChanged(q, &stubOwner{})(context.Background(), r); err == nil || len(q.args) != 0 {
			t.Fatalf("%s without a currency: err=%v published=%d", status, err, len(q.args))
		}
	}
}

func TestOwnedOrdersAreNotRelayed(t *testing.T) {
	t.Parallel()
	owner := &stubOwner{owned: map[string]bool{"O_NEW_1": true, "O_NEW_2": true}}

	for _, status := range []payment.PaymentStatus{payment.PaymentSucceeded, payment.PaymentCreateFailed, payment.PaymentCanceled} {
		for _, currency := range []string{"TWD", "USD"} {
			q := &recordingJobs{}
			e := changed(status)
			e.PaidAt = &paidAt
			e.Orders = []payment.PaymentOrderReceivable{{OrderNo: "O_NEW_1", StoreID: 91, Amount: 100, Currency: currency}}
			if err := OnPaymentChanged(q, owner)(context.Background(), e); err != nil {
				t.Fatalf("%s (%s) owned order error = %v", status, currency, err)
			}
			if len(q.args) != 0 {
				t.Fatalf("%s (%s) owned order relayed %d jobs, want 0", status, currency, len(q.args))
			}
		}
	}

	q := &recordingJobs{}
	mixed := changed(payment.PaymentSucceeded)
	mixed.PaidAt = &paidAt
	mixed.Orders = []payment.PaymentOrderReceivable{
		{OrderNo: "O_NEW_1", StoreID: 91, Amount: 100, Currency: "USD"},
		{OrderNo: "O_OLD_1", StoreID: 92, Amount: 250, Currency: "TWD"},
	}
	if err := OnPaymentChanged(q, owner)(context.Background(), mixed); err != nil {
		t.Fatalf("mixed orders error = %v", err)
	}
	if len(q.args) != 1 {
		t.Fatalf("mixed orders relayed %d jobs, want 1", len(q.args))
	}
	var payload map[string]any
	if err := json.Unmarshal(q.args[0].(rabbitmq.PublishArgs).Body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["order_id"] != "O_OLD_1" {
		t.Fatalf("relayed order_id = %v, want O_OLD_1", payload["order_id"])
	}

	for _, status := range []payment.PaymentRefundStatus{payment.RefundSucceeded, payment.RefundFailed} {
		for _, currency := range []string{"TWD", "USD"} {
			q := &recordingJobs{}
			r := refundChanged(status)
			r.OrderNo = "O_NEW_2"
			r.Currency = currency
			if err := OnRefundChanged(q, owner)(context.Background(), r); err != nil {
				t.Fatalf("%s (%s) owned refund error = %v", status, currency, err)
			}
			if len(q.args) != 0 {
				t.Fatalf("%s (%s) owned refund relayed %d jobs, want 0", status, currency, len(q.args))
			}
		}
	}

	noCallOwner := &stubOwner{owned: map[string]bool{"O_NEW_1": true}}
	if err := OnPaymentChanged(&recordingJobs{}, noCallOwner)(context.Background(), changed(payment.PaymentAwaitingPayment)); err != nil {
		t.Fatal(err)
	}
	if err := OnRefundChanged(&recordingJobs{}, noCallOwner)(context.Background(), refundChanged(payment.RefundPending)); err != nil {
		t.Fatal(err)
	}
	if noCallOwner.calls != 0 {
		t.Fatalf("non-terminal statuses called OwnsOrder %d times, want 0", noCallOwner.calls)
	}
}

func TestOrderOwnerLookupErrorFailsClosedWithoutRelaying(t *testing.T) {
	t.Parallel()
	lookupErr := os.ErrClosed
	owner := &stubOwner{err: lookupErr}

	q := &recordingJobs{}
	e := changed(payment.PaymentSucceeded)
	e.PaidAt = &paidAt
	e.Orders = []payment.PaymentOrderReceivable{
		{OrderNo: "O_OLD_1", StoreID: 91, Amount: 100, Currency: "TWD"},
		{OrderNo: "O_OLD_2", StoreID: 92, Amount: 200, Currency: "TWD"},
	}
	if err := OnPaymentChanged(q, owner)(context.Background(), e); !errors.Is(err, lookupErr) {
		t.Fatalf("payment err = %v, want %v", err, lookupErr)
	}
	if len(q.args) != 0 {
		t.Fatalf("payment error relayed %d jobs, want 0", len(q.args))
	}

	rq := &recordingJobs{}
	if err := OnRefundChanged(rq, owner)(context.Background(), refundChanged(payment.RefundSucceeded)); !errors.Is(err, lookupErr) {
		t.Fatalf("refund err = %v, want %v", err, lookupErr)
	}
	if len(rq.args) != 0 {
		t.Fatalf("refund error relayed %d jobs, want 0", len(rq.args))
	}
}

func TestNilOrderOwnerPanics(t *testing.T) {
	t.Parallel()
	q := &recordingJobs{}
	for name, fn := range map[string]func(){
		"payment": func() { _ = OnPaymentChanged(q, nil) },
		"refund":  func() { _ = OnRefundChanged(q, nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: nil OrderOwner must panic", name)
				}
			}()
			fn()
		}()
	}
}
