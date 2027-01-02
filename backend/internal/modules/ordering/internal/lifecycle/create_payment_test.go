package lifecycle

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var createPaymentNow = time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC)

func payableRow(orderNo string, buyerID ids.BuyerID, storeID ids.StoreID, amount int64) store.ListOrdersForPaymentRow {
	return store.ListOrdersForPaymentRow{
		OrderNo:           orderNo,
		BuyerID:           buyerID,
		StoreID:           storeID,
		Status:            string(model.StatusPendingPayment),
		Currency:          "TWD",
		PayableAmount:     amount,
		PaymentDueAt:      createPaymentNow.Add(time.Second),
		FirstProductTitle: "手工皂",
	}
}

func createPaymentService(t *testing.T, rows ...store.ListOrdersForPaymentRow) (*Service, *fakeRepo, *fakePayments) {
	t.Helper()
	r := newFakeRepo()
	r.paymentRows = rows
	payments := &fakePayments{}
	return newWithRepo(Deps{
		Logger:   slog.New(slog.DiscardHandler),
		Jobs:     &recordingJobs{},
		Calendar: fakeCalendar{cal: buildCalendar(t, 2026)},
		Catalog:  &fakeCatalog{},
		Coupon:   &fakeCoupon{},
		Payments: payments,
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return createPaymentNow },
	}, r), r, payments
}

func TestCreatePaymentPassesEveryStoreAmountInTheRequestedOrder(t *testing.T) {
	t.Parallel()
	svc, repo, payments := createPaymentService(t, payableRow("O-A", idfixture.Buyer(10), idfixture.Store(20), 500), payableRow("O-B", idfixture.Buyer(10), idfixture.Store(21), 700))

	got, err := svc.CreatePayment(context.Background(), idfixture.Buyer(10), []string{" O-B ", "O-A"})
	if err != nil {
		t.Fatal(err)
	}
	want := []payment.PaymentOrder{
		{OrderNo: "O-B", BuyerID: idfixture.Buyer(10), StoreID: idfixture.Store(21), Amount: 700, Currency: "TWD", Payable: true, Description: "手工皂"},
		{OrderNo: "O-A", BuyerID: idfixture.Buyer(10), StoreID: idfixture.Store(20), Amount: 500, Currency: "TWD", Payable: true, Description: "手工皂"},
	}
	if len(payments.created) != 1 || payments.created[0].buyerID != idfixture.Buyer(10) || !slices.Equal(payments.created[0].orders, want) {
		t.Fatalf("created = %+v, want %+v", payments.created, want)
	}
	if got.BuyerID != idfixture.Buyer(10) || repo.paymentReads != 1 {
		t.Fatalf("payment = %+v, order reads = %d, want one batch", got, repo.paymentReads)
	}
}

func TestCreatePaymentHidesWhetherAnOrderExists(t *testing.T) {
	t.Parallel()
	for name, orderNos := range map[string][]string{
		"another buyer's order":            {"O-OTHER"},
		"missing order":                    {"O-MISSING"},
		"another buyer's order among mine": {"O-A", "O-OTHER"},
		"missing order among mine":         {"O-A", "O-MISSING"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, _, payments := createPaymentService(t, payableRow("O-A", idfixture.Buyer(10), idfixture.Store(20), 500), payableRow("O-OTHER", idfixture.Buyer(11), idfixture.Store(20), 500))
			_, err := svc.CreatePayment(context.Background(), idfixture.Buyer(10), orderNos)
			if apperr.KindOf(err) != apperr.KindNotFound || err.Error() != apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.ZhTW)).Error() || errsentence.Of(err) != errsentence.Of(apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.ZhTW))) {
				t.Fatalf("err = %v, want NotFound", err)
			}
			if len(payments.created) != 0 {
				t.Fatalf("payment was asked to charge %+v", payments.created)
			}
		})
	}
}

func TestCreatePaymentRefusesABadOrderNumberListBeforeReadingOrders(t *testing.T) {
	t.Parallel()
	over := make([]string, payment.MaxPaymentOrders+1)
	for i := range over {
		over[i] = "O-" + strconv.Itoa(i)
	}
	for name, orderNos := range map[string][]string{
		"empty list":               nil,
		"over the limit":           over,
		"blank number":             {"  "},
		"too long number":          {strings.Repeat("A", 65)},
		"duplicate after trimming": {"O-A", " O-A"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, repo, payments := createPaymentService(t, payableRow("O-A", idfixture.Buyer(10), idfixture.Store(20), 500))
			_, err := svc.CreatePayment(context.Background(), idfixture.Buyer(10), orderNos)
			if apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Fatalf("err = %v, want InvalidInput", err)
			}
			if repo.paymentReads != 0 || len(payments.created) != 0 {
				t.Fatalf("order reads = %d, created = %+v", repo.paymentReads, payments.created)
			}
		})
	}
}

func TestCreatePaymentTellsPaymentWhichOrdersCannotBePaid(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change  func(*store.ListOrdersForPaymentRow)
		payable bool
	}{
		"before the deadline": {change: func(*store.ListOrdersForPaymentRow) {}, payable: true},
		"at the deadline":     {change: func(r *store.ListOrdersForPaymentRow) { r.PaymentDueAt = createPaymentNow }},
		"already paid":        {change: func(r *store.ListOrdersForPaymentRow) { r.Status = string(model.StatusPaid) }},
		"cancelled":           {change: func(r *store.ListOrdersForPaymentRow) { r.Status = string(model.StatusCancelled) }},
		"nothing to pay":      {change: func(r *store.ListOrdersForPaymentRow) { r.PayableAmount = 0 }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := payableRow("O-A", idfixture.Buyer(10), idfixture.Store(20), 500)
			tc.change(&row)
			svc, _, payments := createPaymentService(t, row)
			if _, err := svc.CreatePayment(context.Background(), idfixture.Buyer(10), []string{"O-A"}); err != nil {
				t.Fatal(err)
			}
			if len(payments.created) != 1 || payments.created[0].orders[0].Payable != tc.payable {
				t.Fatalf("created = %+v, want Payable=%v", payments.created, tc.payable)
			}
		})
	}
}

func TestCreatePaymentAnswersAnEmptyRequestInTheRequestLocale(t *testing.T) {
	t.Parallel()
	svc, _, _ := createPaymentService(t)

	_, err := svc.CreatePayment(uitext.WithLocale(context.Background(), uitext.EN), idfixture.Buyer(10), nil)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || sentence != text.OrderingPaymentOrdersRequired(uitext.EN).String() {
		t.Fatalf("sentence = %q (%s), %v", sentence, locale, ok)
	}
}
