package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type enqueuedJob struct {
	args river.JobArgs
	opts *river.InsertOpts
}

type recordingJobs struct {
	enqueued []enqueuedJob
}

func (r *recordingJobs) Enqueue(_ context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	r.enqueued = append(r.enqueued, enqueuedJob{args: args, opts: opts})
	return nil
}

type fakeCalendar struct {
	cal *bizcalendar.Calendar
}

func (f fakeCalendar) Load(context.Context) (*bizcalendar.Calendar, error) { return f.cal, nil }

type fakeCatalog struct {
	calls []string
}

func (f *fakeCatalog) RestoreStock(_ context.Context, key, _ string, _ []catalog.StockItem) error {
	f.calls = append(f.calls, key)
	return nil
}

type fakeCoupon struct {
	released []string
}

func (f *fakeCoupon) Release(_ context.Context, orderNo string) (coupon.ReleaseResult, error) {
	f.released = append(f.released, orderNo)
	return coupon.ReleaseResult{}, nil
}

type createCall struct {
	buyerID ids.BuyerID
	orders  []payment.PaymentOrder
}

type fakePayments struct {
	refundErr error
	closeErr  error
	created   []createCall
}

func (f *fakePayments) CreatePayment(_ context.Context, buyerID ids.BuyerID, orders []payment.PaymentOrder) (payment.Payment, error) {
	f.created = append(f.created, createCall{buyerID: buyerID, orders: orders})
	return payment.Payment{BuyerID: buyerID}, nil
}

func (f *fakePayments) CreatePaymentRefund(context.Context, payment.RefundRequest) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, f.refundErr
}

func (f *fakePayments) CloseOrderPayment(context.Context, string) (bool, error) {
	return true, f.closeErr
}

type fakeRepo struct {
	paymentRows  []store.ListOrdersForPaymentRow
	paymentReads int
	ordersByNo   map[string]store.GetOrderForUpdateByOrderNoRow
	markedPaid   []ids.OrderID
	paidEvents   []model.OrderPaid
	expiredRows  []store.ListExpiredPendingOrdersRow
	byCheckout   map[ids.CheckoutID][]store.ListPendingOrdersByCheckoutIDRow
	itemsByID    []store.ListCatalogItemsByOrderIDsRow
	cancelHook   func() []store.CancelPendingOrdersByIDsRow
	cancels      []store.InsertCancellationParams
	cancelEvts   []model.OrderCancelled
	checkoutPaid []ids.CheckoutID
	reopened     []ids.OrderID
	accepted     []store.MarkRefundAcceptedParams
}

func (f *fakeRepo) ReopenCancellationRefund(_ context.Context, orderID ids.OrderID) error {
	f.reopened = append(f.reopened, orderID)
	return nil
}

func (f *fakeRepo) MarkRefundAccepted(_ context.Context, arg store.MarkRefundAcceptedParams) error {
	f.accepted = append(f.accepted, arg)
	return nil
}

func (f *fakeRepo) PublishSellerOrdersChanged(context.Context, ids.StoreID) error {
	return nil
}

func (f *fakeRepo) PublishCheckoutPaid(_ context.Context, checkoutID ids.CheckoutID, _ time.Time) error {
	f.checkoutPaid = append(f.checkoutPaid, checkoutID)
	return nil
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		ordersByNo: map[string]store.GetOrderForUpdateByOrderNoRow{},
		byCheckout: map[ids.CheckoutID][]store.ListPendingOrdersByCheckoutIDRow{},
	}
}

func (f *fakeRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *fakeRepo) ListOrdersForPayment(_ context.Context, orderNos []string) ([]store.ListOrdersForPaymentRow, error) {
	f.paymentReads++
	var rows []store.ListOrdersForPaymentRow
	for _, row := range f.paymentRows {
		if slices.Contains(orderNos, row.OrderNo) {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (f *fakeRepo) GetOrderForUpdateByOrderNo(_ context.Context, orderNo string) (store.GetOrderForUpdateByOrderNoRow, error) {
	if row, ok := f.ordersByNo[orderNo]; ok {
		return row, nil
	}
	return store.GetOrderForUpdateByOrderNoRow{}, pgx.ErrNoRows
}

func (f *fakeRepo) MarkOrderPaid(_ context.Context, arg store.MarkOrderPaidParams) (int64, error) {
	f.markedPaid = append(f.markedPaid, arg.ID)
	return 1, nil
}

func (f *fakeRepo) ListExpiredPendingOrders(context.Context, store.ListExpiredPendingOrdersParams) ([]store.ListExpiredPendingOrdersRow, error) {
	rows := f.expiredRows
	f.expiredRows = nil
	return rows, nil
}

func (f *fakeRepo) ListPendingOrdersByStoreID(context.Context, store.ListPendingOrdersByStoreIDParams) ([]store.ListPendingOrdersByStoreIDRow, error) {
	return nil, nil
}

func (f *fakeRepo) ListPendingOrdersByCheckoutID(_ context.Context, checkoutID *ids.CheckoutID) ([]store.ListPendingOrdersByCheckoutIDRow, error) {
	if checkoutID == nil {
		return nil, nil
	}
	return f.byCheckout[*checkoutID], nil
}

func (f *fakeRepo) GetPendingOrderByID(context.Context, ids.OrderID) (store.GetPendingOrderByIDRow, error) {
	return store.GetPendingOrderByIDRow{}, pgx.ErrNoRows
}

func (f *fakeRepo) ListCatalogItemsByOrderIDs(context.Context, []ids.OrderID) ([]store.ListCatalogItemsByOrderIDsRow, error) {
	return f.itemsByID, nil
}

func (f *fakeRepo) CancelPendingOrdersByIDs(ctx context.Context, arg store.CancelPendingOrdersByIDsParams) ([]store.CancelPendingOrdersByIDsRow, error) {
	_ = ctx
	if f.cancelHook != nil {
		return f.cancelHook(), nil
	}
	out := make([]store.CancelPendingOrdersByIDsRow, len(arg.Ids))
	for i, id := range arg.Ids {
		out[i] = store.CancelPendingOrdersByIDsRow{ID: ids.From[ids.OrderID](id)}
	}
	return out, nil
}

func (f *fakeRepo) InsertCancellation(_ context.Context, arg store.InsertCancellationParams) error {
	f.cancels = append(f.cancels, arg)
	return nil
}

func (f *fakeRepo) PublishOrderPaid(_ context.Context, evt model.OrderPaid) error {
	f.paidEvents = append(f.paidEvents, evt)
	return nil
}

func (f *fakeRepo) PublishOrderCancelled(_ context.Context, evt model.OrderCancelled) error {
	f.cancelEvts = append(f.cancelEvts, evt)
	return nil
}

func buildCalendar(t *testing.T, year int) *bizcalendar.Calendar {
	t.Helper()
	var days []bizcalendar.Day
	cur := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	for cur.Year() == year {
		days = append(days, bizcalendar.Day{Date: cur, Holiday: cur.Weekday() == time.Saturday || cur.Weekday() == time.Sunday})
		cur = cur.AddDate(0, 0, 1)
	}
	cal, err := bizcalendar.NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func TestOnPaymentChangedHandlesMismatchPaidIdempotencyAndCancelledRefund(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	r := newFakeRepo()
	j := &recordingJobs{}

	idPendingOK, idMismatch, idPaid, idCancelled := ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7)
	r.ordersByNo = map[string]store.GetOrderForUpdateByOrderNoRow{
		"O-OK":       {ID: idPendingOK, OrderNo: "O-OK", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(11), Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 500, HandlingDays: 2},
		"O-MISMATCH": {ID: idMismatch, OrderNo: "O-MISMATCH", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(12), Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 600, HandlingDays: 2},
		"O-PAID":     {ID: idPaid, OrderNo: "O-PAID", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(13), Status: string(model.StatusPaid), Currency: "TWD", PayableAmount: 700, HandlingDays: 2},
		"O-CANCEL":   {ID: idCancelled, OrderNo: "O-CANCEL", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(14), Status: string(model.StatusCancelled), Currency: "TWD", PayableAmount: 800, HandlingDays: 2},
	}

	svc := newWithRepo(Deps{
		Jobs:     j,
		Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:  &fakeCatalog{},
		Coupon:   &fakeCoupon{},
		Payments: &fakePayments{},
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return now },
		Logger:   logger,
	}, r)

	pid := ids.New[ids.PaymentID](uuid.NewV7)
	err := svc.OnPaymentChanged(context.Background(), payment.PaymentChanged{
		PaymentID: pid,
		Status:    payment.PaymentSucceeded,
		PaidAt:    &now,
		Orders: []payment.PaymentOrderReceivable{
			{OrderNo: "O-OK", Amount: 500, Currency: "TWD"},
			{OrderNo: "O-MISMATCH", Amount: 599, Currency: "TWD"},
			{OrderNo: "O-PAID", Amount: 700, Currency: "TWD"},
			{OrderNo: "O-CANCEL", Amount: 800, Currency: "TWD"},
			{OrderNo: "O-LEGACY", Amount: 100, Currency: "TWD"},
		},
	})
	if err != nil {
		t.Fatalf("OnPaymentChanged() err = %v", err)
	}
	if len(r.markedPaid) != 1 || r.markedPaid[0] != idPendingOK {
		t.Fatalf("markedPaid = %v, want [%v]", r.markedPaid, idPendingOK)
	}
	if len(r.paidEvents) != 1 || r.paidEvents[0].OrderNo != "O-OK" {
		t.Fatalf("paidEvents = %+v", r.paidEvents)
	}
	if !strings.Contains(logBuf.String(), "ordering.payment_amount_mismatch") {
		t.Fatalf("expected mismatch error log, got %s", logBuf.String())
	}
	if !strings.Contains(logBuf.String(), "ordering.payment_order_missing") {
		t.Fatalf("expected missing order error log, got %s", logBuf.String())
	}
	want := []SubmitRefundArgs{
		{OrderNo: "O-CANCEL", Amount: 800, RequestKey: model.LatePaymentRefundKey(pid, "O-CANCEL"), Auto: true},
		{OrderNo: "O-LEGACY", Amount: 100, RequestKey: model.LatePaymentRefundKey(pid, "O-LEGACY"), Auto: true},
		{OrderNo: "O-MISMATCH", Amount: 599, RequestKey: model.LatePaymentRefundKey(pid, "O-MISMATCH"), Auto: true},
	}
	if got := refundArgs(j); !slices.Equal(got, want) {
		t.Fatalf("refund args = %+v, want %+v (never refund O-OK or O-PAID)", got, want)
	}
	if !slices.Equal(r.reopened, []ids.OrderID{idCancelled}) {
		t.Fatalf("reopened cancellations = %v, want only the cancelled order %v", r.reopened, idCancelled)
	}
}

func TestSubmitRefundMarksItsSourceOnlyAfterPaymentTookTheCommand(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	source, paymentID := uuid.NewV7(), ids.New[ids.PaymentID](uuid.NewV7)
	for _, tc := range []struct {
		key  string
		kind string
		id   uuid.UUID
	}{
		{key: model.CancellationRefundKey(ids.From[ids.CancellationID](source)), kind: "cancel", id: source},
		{key: model.ReturnRefundKey(ids.From[ids.ReturnRequestID](source)), kind: "return", id: source},
		{key: model.NotReceivedRefundKey(ids.From[ids.NotReceivedReportID](source)), kind: "notreceived", id: source},
		{key: model.SellerRefundKey(ids.From[ids.SellerRefundID](source)), kind: "sellerrefund", id: source},
		{key: model.LatePaymentRefundKey(paymentID, "O1"), kind: "late_pay", id: uuid.Nil()},
	} {
		r := newFakeRepo()
		payments := &fakePayments{}
		svc := newWithRepo(Deps{Jobs: &recordingJobs{}, Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
			Catalog: &fakeCatalog{}, Coupon: &fakeCoupon{}, Payments: payments, NewID: uuid.NewV7,
			Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
		}, r)
		args := SubmitRefundArgs{OrderNo: "O1", Amount: 600, RequestKey: tc.key}

		payments.refundErr = errors.New("payment down")
		if err := svc.SubmitRefund(context.Background(), args); err == nil || len(r.accepted) != 0 {
			t.Fatalf("%s refused: err = %v, accepted = %+v, want an error and nothing marked", tc.kind, err, r.accepted)
		}
		payments.refundErr = nil
		if err := svc.SubmitRefund(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		want := store.MarkRefundAcceptedParams{AcceptedAt: now, Kind: tc.kind, ID: tc.id, OrderNo: "O1"}
		if len(r.accepted) != 1 || r.accepted[0] != want {
			t.Fatalf("%s accepted: marks = %+v, want %+v", tc.kind, r.accepted, want)
		}
	}
}

func refundArgs(j *recordingJobs) []SubmitRefundArgs {
	var out []SubmitRefundArgs
	for _, e := range j.enqueued {
		if args, ok := e.args.(SubmitRefundArgs); ok {
			out = append(out, args)
		}
	}
	return out
}

func TestOnPaymentChangedRefundsOnlyTheMismatchedOrderOfAMultiStorePayment(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	r := newFakeRepo()
	j := &recordingJobs{}
	idA, idB, idC := ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7)
	r.ordersByNo = map[string]store.GetOrderForUpdateByOrderNoRow{
		"O-A": {ID: idA, OrderNo: "O-A", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(11), Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 500, HandlingDays: 2},
		"O-B": {ID: idB, OrderNo: "O-B", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(12), Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 600, HandlingDays: 2},
		"O-C": {ID: idC, OrderNo: "O-C", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(13), Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 700, HandlingDays: 2},
	}
	svc := newWithRepo(Deps{
		Jobs:     j,
		Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:  &fakeCatalog{},
		Coupon:   &fakeCoupon{},
		Payments: &fakePayments{},
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return now },
		Logger:   slog.New(slog.DiscardHandler),
	}, r)
	pid := ids.New[ids.PaymentID](uuid.NewV7)
	evt := payment.PaymentChanged{
		PaymentID: pid,
		Status:    payment.PaymentSucceeded,
		PaidAt:    &now,
		Orders: []payment.PaymentOrderReceivable{
			{OrderNo: "O-A", Amount: 500, Currency: "TWD"},
			{OrderNo: "O-B", Amount: 600, Currency: "JPY"},
			{OrderNo: "O-C", Amount: 700, Currency: "TWD"},
		},
	}
	want := SubmitRefundArgs{OrderNo: "O-B", Amount: 600, RequestKey: model.LatePaymentRefundKey(pid, "O-B"), Auto: true}

	if err := svc.OnPaymentChanged(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.markedPaid, []ids.OrderID{idA, idC}) {
		t.Fatalf("markedPaid = %v, want [%v %v]", r.markedPaid, idA, idC)
	}
	if got := refundArgs(j); !slices.Equal(got, []SubmitRefundArgs{want}) {
		t.Fatalf("refund args = %+v, want %+v", got, want)
	}

	if err := svc.OnPaymentChanged(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	cancelled := r.ordersByNo["O-B"]
	cancelled.Status = string(model.StatusCancelled)
	r.ordersByNo["O-B"] = cancelled
	evt.Orders = evt.Orders[1:2]
	if err := svc.OnPaymentChanged(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if got := refundArgs(j); !slices.Equal(got, []SubmitRefundArgs{want, want, want}) {
		t.Fatalf("redeliveries must reuse one refund command so the unique job and request key drop them, got %+v", got)
	}
}

func TestCancelPendingByBuyerLeavesAGroupThatKeepsChangingToTheCallerToReread(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	checkoutID, orderID := ids.New[ids.CheckoutID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7)
	r := newFakeRepo()
	r.byCheckout[checkoutID] = []store.ListPendingOrdersByCheckoutIDRow{{ID: orderID, OrderNo: "O1", CheckoutID: &checkoutID, BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(11)}}
	attempts := 0
	r.cancelHook = func() []store.CancelPendingOrdersByIDsRow {
		attempts++
		return nil
	}
	svc := newWithRepo(Deps{
		Logger:   slog.New(slog.DiscardHandler),
		Jobs:     &recordingJobs{},
		Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:  &fakeCatalog{},
		Coupon:   &fakeCoupon{},
		Payments: &fakePayments{},
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return now },
	}, r)

	if err := svc.CancelPendingByBuyer(context.Background(), &checkoutID, orderID); err != nil {
		t.Fatalf("CancelPendingByBuyer() = %v, want nil so the order status decides the answer", err)
	}
	if attempts != maxGroupCancelRetries || len(r.cancelEvts) != 0 {
		t.Fatalf("attempts = %d events = %+v", attempts, r.cancelEvts)
	}
}

func TestCancelPendingByBuyerRecordsTheBuyerReasonOnEveryOrderOfTheGroup(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	checkoutID, first, second := ids.New[ids.CheckoutID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7)
	r := newFakeRepo()
	r.byCheckout[checkoutID] = []store.ListPendingOrdersByCheckoutIDRow{
		{ID: first, OrderNo: "O1", CheckoutID: &checkoutID, BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(11), PaymentDueAt: now.Add(time.Hour)},
		{ID: second, OrderNo: "O2", CheckoutID: &checkoutID, BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(12), PaymentDueAt: now.Add(-time.Hour)},
	}
	svc := newWithRepo(Deps{
		Logger:   slog.New(slog.DiscardHandler),
		Jobs:     &recordingJobs{},
		Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:  &fakeCatalog{},
		Coupon:   &fakeCoupon{},
		Payments: &fakePayments{},
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return now },
	}, r)

	if err := svc.CancelPendingByBuyer(context.Background(), &checkoutID, first); err != nil {
		t.Fatal(err)
	}
	if len(r.cancels) != 2 || len(r.cancelEvts) != 2 {
		t.Fatalf("cancellations = %d events = %d, want 2", len(r.cancels), len(r.cancelEvts))
	}
	for i, c := range r.cancels {
		if c.ReasonCode == nil || *c.ReasonCode != "BUYER_REQUESTED" || r.cancelEvts[i].ReasonCode != model.CancelReasonBuyerRequested {
			t.Errorf("cancellation %d = %v, event %q", i, c.ReasonCode, r.cancelEvts[i].ReasonCode)
		}
	}
}

type noTxRepo struct {
	repo
	opened bool
}

func (r *noTxRepo) InTx(context.Context, func(context.Context) error) error {
	r.opened = true
	return nil
}

func TestOnPaymentChangedRejectsASucceededPaymentWithoutAPaidTime(t *testing.T) {
	t.Parallel()
	r := &noTxRepo{}
	svc := &Service{d: Deps{Now: time.Now, Logger: slog.New(slog.DiscardHandler)}, repo: r}
	err := svc.OnPaymentChanged(context.Background(), payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded,
		Orders:    []payment.PaymentOrderReceivable{{OrderNo: "O-1", Amount: 1, Currency: "TWD"}},
	})
	if err == nil || r.opened {
		t.Fatalf("err = %v, transaction opened = %v; want a rejection before any write", err, r.opened)
	}
}
