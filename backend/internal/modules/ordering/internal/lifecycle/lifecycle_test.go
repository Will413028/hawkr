package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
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

type fakePayments struct {
	refundErr error
	closeErr  error
}

func (f *fakePayments) CreatePaymentRefund(context.Context, payment.RefundRequest) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, f.refundErr
}

func (f *fakePayments) CloseOrderPayment(context.Context, string) (bool, error) {
	return true, f.closeErr
}

type fakeRepo struct {
	paymentRow   store.GetOrderForPaymentRow
	paymentErr   error
	ordersByNo   map[string]store.GetOrderForUpdateByOrderNoRow
	markedPaid   []uuid.UUID
	paidEvents   []model.OrderPaid
	expiredRows  []store.ListExpiredPendingOrdersRow
	byCheckout   map[uuid.UUID][]store.ListPendingOrdersByCheckoutIDRow
	itemsByID    []store.ListCatalogItemsByOrderIDsRow
	cancelHook   func() []store.CancelPendingOrdersByIDsRow
	cancels      []store.InsertCancellationParams
	cancelEvts   []model.OrderCancelled
	checkoutPaid []uuid.UUID
}

type fakeWorkspace struct{ stores []int64 }

func (w *fakeWorkspace) SellerOrdersChanged(_ context.Context, storeID int64) error {
	w.stores = append(w.stores, storeID)
	return nil
}

func (f *fakeRepo) PublishCheckoutPaid(_ context.Context, checkoutID uuid.UUID, _ time.Time) error {
	f.checkoutPaid = append(f.checkoutPaid, checkoutID)
	return nil
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		ordersByNo: map[string]store.GetOrderForUpdateByOrderNoRow{},
		byCheckout: map[uuid.UUID][]store.ListPendingOrdersByCheckoutIDRow{},
	}
}

func (f *fakeRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *fakeRepo) GetOrderForPayment(context.Context, string) (store.GetOrderForPaymentRow, error) {
	if f.paymentErr != nil {
		return store.GetOrderForPaymentRow{}, f.paymentErr
	}
	return f.paymentRow, nil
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

func (f *fakeRepo) ListPendingOrdersByCheckoutID(_ context.Context, checkoutID *uuid.UUID) ([]store.ListPendingOrdersByCheckoutIDRow, error) {
	if checkoutID == nil {
		return nil, nil
	}
	return f.byCheckout[*checkoutID], nil
}

func (f *fakeRepo) GetPendingOrderByID(context.Context, uuid.UUID) (store.GetPendingOrderByIDRow, error) {
	return store.GetPendingOrderByIDRow{}, pgx.ErrNoRows
}

func (f *fakeRepo) ListCatalogItemsByOrderIDs(context.Context, []uuid.UUID) ([]store.ListCatalogItemsByOrderIDsRow, error) {
	return f.itemsByID, nil
}

func (f *fakeRepo) CancelPendingOrdersByIDs(ctx context.Context, arg store.CancelPendingOrdersByIDsParams) ([]store.CancelPendingOrdersByIDsRow, error) {
	_ = ctx
	if f.cancelHook != nil {
		return f.cancelHook(), nil
	}
	out := make([]store.CancelPendingOrdersByIDsRow, len(arg.Ids))
	for i, id := range arg.Ids {
		out[i] = store.CancelPendingOrdersByIDsRow{ID: id}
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

func TestOrderForPaymentPayableCutoff(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC)
	r := newFakeRepo()
	r.paymentRow = store.GetOrderForPaymentRow{
		OrderNo:           "O-1",
		BuyerID:           10,
		StoreID:           20,
		Status:            string(model.StatusPendingPayment),
		Currency:          "TWD",
		PayableAmount:     500,
		PaymentDueAt:      now,
		FirstProductTitle: "手工皂",
	}
	svc := newWithRepo(Deps{
		Workspace: &fakeWorkspace{},
		Jobs:      &recordingJobs{},
		Calendar:  fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:   &fakeCatalog{},
		Coupon:    &fakeCoupon{},
		Payments:  &fakePayments{},
		NewID:     uuid.NewV7,
		Now:       func() time.Time { return now },
	}, r)

	got, err := svc.OrderForPayment(context.Background(), "O-1")
	if err != nil || got.Payable {
		t.Fatalf("at exact payment_due_at expected Payable=false, got %+v err=%v", got, err)
	}
	r.paymentRow.PaymentDueAt = now.Add(time.Second)
	got, err = svc.OrderForPayment(context.Background(), "O-1")
	if err != nil || !got.Payable || got.Description != "手工皂" {
		t.Fatalf("before deadline expected Payable=true, got %+v err=%v", got, err)
	}
	r.paymentErr = pgx.ErrNoRows
	if _, err := svc.OrderForPayment(context.Background(), "O-MISSING"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

func TestOnPaymentChangedHandlesMismatchPaidIdempotencyAndCancelledRefund(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	r := newFakeRepo()
	j := &recordingJobs{}

	idPendingOK, idMismatch, idPaid, idCancelled := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	r.ordersByNo = map[string]store.GetOrderForUpdateByOrderNoRow{
		"O-OK":       {ID: idPendingOK, OrderNo: "O-OK", BuyerID: 1, StoreID: 11, Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 500, HandlingDays: 2},
		"O-MISMATCH": {ID: idMismatch, OrderNo: "O-MISMATCH", BuyerID: 1, StoreID: 12, Status: string(model.StatusPendingPayment), Currency: "TWD", PayableAmount: 600, HandlingDays: 2},
		"O-PAID":     {ID: idPaid, OrderNo: "O-PAID", BuyerID: 1, StoreID: 13, Status: string(model.StatusPaid), Currency: "TWD", PayableAmount: 700, HandlingDays: 2},
		"O-CANCEL":   {ID: idCancelled, OrderNo: "O-CANCEL", BuyerID: 1, StoreID: 14, Status: string(model.StatusCancelled), Currency: "TWD", PayableAmount: 800, HandlingDays: 2},
	}

	svc := newWithRepo(Deps{
		Workspace: &fakeWorkspace{},
		Jobs:      j,
		Calendar:  fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:   &fakeCatalog{},
		Coupon:    &fakeCoupon{},
		Payments:  &fakePayments{},
		NewID:     uuid.NewV7,
		Now:       func() time.Time { return now },
		Logger:    logger,
	}, r)

	pid := uuid.NewV7()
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
	if len(j.enqueued) != 1 {
		t.Fatalf("expected 1 refund job for O-CANCEL only (never refund O-PAID), got %+v", j.enqueued)
	}
	ref := j.enqueued[0].args.(SubmitRefundArgs)
	if ref.OrderNo != "O-CANCEL" || ref.Amount != 800 || !ref.Auto {
		t.Fatalf("unexpected refund args: %+v", ref)
	}
}

func TestWorkerRunJobLogsDiscardedOnlyOnFinalAttempt(t *testing.T) {
	t.Parallel()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	boom := errors.New("boom")

	jobRetry := &river.Job[ClosePaymentArgs]{
		JobRow: &rivertype.JobRow{ID: 42, Attempt: 6, MaxAttempts: 7},
		Args:   ClosePaymentArgs{OrderNo: "O-1"},
	}
	if err := RunJob(context.Background(), logger, jobRetry, func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if logBuf.Len() != 0 {
		t.Fatalf("must not log ordering.job_discarded before final attempt: %s", logBuf.String())
	}

	jobFinal := &river.Job[ClosePaymentArgs]{
		JobRow: &rivertype.JobRow{ID: 42, Attempt: 7, MaxAttempts: 7},
		Args:   ClosePaymentArgs{OrderNo: "O-1"},
	}
	if err := RunJob(context.Background(), logger, jobFinal, func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(logBuf.String(), "ordering.job_discarded") || !strings.Contains(logBuf.String(), KindClosePayment) {
		t.Fatalf("expected ordering.job_discarded structured log, got %s", logBuf.String())
	}
}

func TestCancelPendingByBuyerLeavesAGroupThatKeepsChangingToTheCallerToReread(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 8, 10, 0, 0, time.UTC)
	checkoutID, orderID := uuid.NewV7(), uuid.NewV7()
	r := newFakeRepo()
	r.byCheckout[checkoutID] = []store.ListPendingOrdersByCheckoutIDRow{{ID: orderID, OrderNo: "O1", CheckoutID: &checkoutID, BuyerID: 1, StoreID: 11}}
	attempts := 0
	r.cancelHook = func() []store.CancelPendingOrdersByIDsRow {
		attempts++
		return nil
	}
	svc := newWithRepo(Deps{
		Workspace: &fakeWorkspace{},
		Jobs:      &recordingJobs{},
		Calendar:  fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:   &fakeCatalog{},
		Coupon:    &fakeCoupon{},
		Payments:  &fakePayments{},
		NewID:     uuid.NewV7,
		Now:       func() time.Time { return now },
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
	checkoutID, first, second := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	r := newFakeRepo()
	r.byCheckout[checkoutID] = []store.ListPendingOrdersByCheckoutIDRow{
		{ID: first, OrderNo: "O1", CheckoutID: &checkoutID, BuyerID: 1, StoreID: 11, PaymentDueAt: now.Add(time.Hour)},
		{ID: second, OrderNo: "O2", CheckoutID: &checkoutID, BuyerID: 1, StoreID: 12, PaymentDueAt: now.Add(-time.Hour)},
	}
	svc := newWithRepo(Deps{
		Workspace: &fakeWorkspace{},
		Jobs:      &recordingJobs{},
		Calendar:  fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:   &fakeCatalog{},
		Coupon:    &fakeCoupon{},
		Payments:  &fakePayments{},
		NewID:     uuid.NewV7,
		Now:       func() time.Time { return now },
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
