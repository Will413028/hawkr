package charge

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recordingEnqueuer struct{ opts []river.InsertOpts }

func (r *recordingEnqueuer) Enqueue(_ context.Context, _ river.JobArgs, opts *river.InsertOpts) error {
	r.opts = append(r.opts, *opts)
	return nil
}

func TestEnqueueCreateAtDelaysTheJobOnlyWhenAskedTo(t *testing.T) {
	t.Parallel()
	rec := &recordingEnqueuer{}
	at := time.Date(2026, 11, 23, 4, 0, 15, 0, time.UTC)
	if err := enqueueCreateAt(context.Background(), rec, ids.New[ids.PaymentID](uuid.NewV7), at); err != nil {
		t.Fatal(err)
	}
	if err := enqueueCreate(context.Background(), rec, ids.New[ids.PaymentID](uuid.NewV7)); err != nil {
		t.Fatal(err)
	}
	if len(rec.opts) != 2 || !rec.opts[0].ScheduledAt.Equal(at) || !rec.opts[1].ScheduledAt.IsZero() {
		t.Fatalf("ScheduledAt=%v", rec.opts)
	}
	if createJobDelay <= requestCallTimeout+2*writeTimeout {
		t.Fatalf("補做的延後 %v 必須長於請求內的全部上限（記呼叫時刻、呼叫 provider、寫結果）%v", createJobDelay, requestCallTimeout+2*writeTimeout)
	}
}

func TestPaymentDescriptionTrimsFallsBackToTheOrderNoAndCapsByRunes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		in   Order
		want string
	}{
		"商品名稱":  {Order{OrderNo: "O-1", Description: "  藍色 T 恤 "}, "藍色 T 恤"},
		"空白":    {Order{OrderNo: "O-2", Description: " \t "}, "O-2"},
		"沒有":    {Order{OrderNo: "O-3"}, "O-3"},
		"截斷以字計": {Order{OrderNo: "O-4", Description: strings.Repeat("長", 250)}, strings.Repeat("長", descriptionMax)},
	} {
		if got := paymentDescription(tc.in); got != tc.want || utf8.RuneCountInString(got) < 1 || utf8.RuneCountInString(got) > descriptionMax {
			t.Errorf("%s：%q，want %q", name, got, tc.want)
		}
	}
}

func TestCreatePaymentRefusesAnOrderListItCannotChargeBeforeTouchingTheDatabase(t *testing.T) {
	t.Parallel()
	order := Order{OrderNo: "O-1", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 100, Currency: "TWD", Payable: true}
	foreign := Order{OrderNo: "O-2", BuyerID: idfixture.Buyer(12), StoreID: idfixture.Store(7), Amount: 100, Currency: "TWD", Payable: true}
	for name, tc := range map[string]struct {
		orders []Order
		kind   apperr.Kind
	}{
		"empty":                 {kind: apperr.KindInvalidInput},
		"duplicate":             {orders: []Order{order, order}, kind: apperr.KindInvalidInput},
		"another buyer's order": {orders: []Order{order, foreign}, kind: apperr.KindNotFound},
	} {
		s := &Service{d: Deps{Logger: slog.New(slog.DiscardHandler), Provider: NewFake()}}
		if _, err := s.CreatePayment(context.Background(), idfixture.Buyer(11), tc.orders); apperr.KindOf(err) != tc.kind {
			t.Errorf("%s: err = %v, want %v", name, err, tc.kind)
		}
	}
}
