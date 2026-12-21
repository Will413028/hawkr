//go:build integration

package paymentrelay

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type stubCalendar struct{}

func (stubCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	return nil, errors.New("unused in paymentrelay integration test")
}

type stubBuyers struct{}

func (stubBuyers) LockActive(context.Context, int64) error { return nil }

type stubStores struct{}

func (stubStores) StoreIDsByAccount(context.Context, int64) ([]int64, error) { return nil, nil }
func (stubStores) QuoteStoreShippingFee(context.Context, int64, []seller.ShippingQuoteLine, postaladdr.Address) (seller.ShippingQuote, error) {
	return seller.ShippingQuote{}, nil
}

type stubCatalog struct{}

func (stubCatalog) CheckoutSnapshot(context.Context, []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error) {
	return nil, nil
}
func (stubCatalog) RecordSales(context.Context, string, []catalog.SalesItem) error { return nil }
func (stubCatalog) DeductStock(context.Context, string, []catalog.StockItem) error { return nil }
func (stubCatalog) RestoreStock(context.Context, string, string, []catalog.StockItem) error {
	return nil
}

type stubCart struct{}

func (stubCart) RemovePurchased(context.Context, int64, []cart.Purchased) error { return nil }

type stubCoupon struct{}

func (stubCoupon) Quote(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}
func (stubCoupon) Lock(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}
func (stubCoupon) Redeem(context.Context, string) (coupon.RedeemResult, error) {
	return coupon.RedeemResult{}, nil
}
func (stubCoupon) Release(context.Context, string) (coupon.ReleaseResult, error) {
	return coupon.ReleaseResult{}, nil
}

type stubJobs struct{}

func (stubJobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

type stubPayments struct{}

func (stubPayments) CreatePaymentRefund(context.Context, payment.RefundRequest) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, nil
}
func (stubPayments) PaymentsByOrderNos(context.Context, []string) ([]payment.OrderPayment, error) {
	return nil, nil
}

func (stubPayments) ReleaseOrderSettlement(context.Context, string) (payment.SettlementRelease, error) {
	return payment.SettlementRelease{}, nil
}
func (stubPayments) CloseOrderPayment(context.Context, string) (bool, error) { return true, nil }

type stubWorkspace struct{}

func (stubWorkspace) SellerOrdersChanged(context.Context, int64) error { return nil }

func newOrderingModule(d *db.DB) *ordering.Module {
	return ordering.New(ordering.Deps{
		DB:        d,
		Jobs:      stubJobs{},
		Calendar:  stubCalendar{},
		Buyers:    stubBuyers{},
		Stores:    stubStores{},
		Catalog:   stubCatalog{},
		Cart:      stubCart{},
		Coupon:    stubCoupon{},
		Payments:  stubPayments{},
		Events:    events.NewBus(),
		Workspace: stubWorkspace{},
		NewID:     uuid.NewV7,
		Now:       func() time.Time { return occurred },
		Logger:    slog.Default(),
	})
}

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func publishRows(t *testing.T, ctx context.Context, q func(string, ...any) ([][2]string, error)) [][2]string {
	t.Helper()
	rows, err := q(`SELECT args->>'exchange', args->>'routing_key' FROM river.river_job WHERE kind = 'legacy.rabbitmq_publish' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestEachRelayedEventQueuesOnePublishJobInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "ordering", Dir: ordering.Migrations()}))
	owner := newOrderingModule(d)
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	query := func(sql string, args ...any) ([][2]string, error) {
		rows, err := d.Pool().Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out [][2]string
		for rows.Next() {
			var a, b string
			if err := rows.Scan(&a, &b); err != nil {
				return nil, err
			}
			out = append(out, [2]string{a, b})
		}
		return out, rows.Err()
	}
	paid := occurred
	rolledBack := errors.New("rollback")
	err = d.InTx(ctx, func(ctx context.Context) error {
		for _, e := range []payment.PaymentChanged{
			{OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 1, Amount: 10, Orders: []payment.PaymentOrderReceivable{{OrderNo: "O1", StoreID: 7, Amount: 10, Currency: "TWD"}}, Status: payment.PaymentSucceeded, PaidAt: &paid},
			{OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 1, Amount: 10, Orders: []payment.PaymentOrderReceivable{{OrderNo: "O2", StoreID: 7, Amount: 10, Currency: "TWD"}}, Status: payment.PaymentCreateFailed},
			{OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 1, Amount: 10, Orders: []payment.PaymentOrderReceivable{{OrderNo: "O3", StoreID: 7, Amount: 10, Currency: "TWD"}}, Status: payment.PaymentCanceled},
		} {
			if err := OnPaymentChanged(queue, owner)(ctx, e); err != nil {
				return err
			}
		}
		for _, e := range []payment.RefundChanged{
			{OccurredAt: occurred, RefundID: uuid.NewV7(), OrderNo: "O1", RequestKey: "k1", Amount: 5, Currency: "TWD", Status: payment.RefundSucceeded},
			{OccurredAt: occurred, RefundID: uuid.NewV7(), OrderNo: "O1", RequestKey: "k2", Amount: 5, Currency: "TWD", Status: payment.RefundFailed},
		} {
			if err := OnRefundChanged(queue, owner)(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := publishRows(t, ctx, query)
	want := [][2]string{
		{"payment.events", "payment.success"}, {"payment.events", "payment.failed"}, {"payment.events", "payment.closed"},
		{"payment.events", "refund.succeeded"}, {"payment.events", "refund.failed"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("publish jobs = %v, want %v", got, want)
	}

	err = d.InTx(ctx, func(ctx context.Context) error {
		if err := OnPaymentChanged(queue, owner)(ctx, payment.PaymentChanged{OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 1, Amount: 10, Orders: []payment.PaymentOrderReceivable{{OrderNo: "O9", StoreID: 7, Amount: 10, Currency: "TWD"}}, Status: payment.PaymentCanceled}); err != nil {
			return err
		}
		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatal(err)
	}
	if after := publishRows(t, ctx, query); len(after) != len(want) {
		t.Fatalf("a rolled-back event left %d publish jobs, want %d", len(after), len(want))
	}
}

func TestOwnedOrderingOrderEventsAreNotRelayedToLegacyQueue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "ordering", Dir: ordering.Migrations()}))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	owner := newOrderingModule(d)

	checkoutID := uuid.NewV7()
	orderID := uuid.NewV7()
	hash := sha256.Sum256([]byte("checkout-1"))
	if _, err := d.Pool().Exec(ctx,
		`INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at) VALUES ($1, 101, 'k1', $2, $3)`,
		checkoutID, hash[:], occurred,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `
		INSERT INTO ordering.orders (
			id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
			status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
			receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
			shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
			placed_at, payment_due_at
		) VALUES (
			$1, 'CATALOG', $2, NULL, 'O000000000NEW', 101, 201,
			'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
			'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
			'1', '宅配', false, 2,
			$3, $4
		)`,
		orderID, checkoutID, occurred, occurred.Add(30*time.Minute),
	); err != nil {
		t.Fatal(err)
	}

	paid := occurred
	err = d.InTx(ctx, func(ctx context.Context) error {
		for _, status := range []payment.PaymentStatus{payment.PaymentSucceeded, payment.PaymentCreateFailed, payment.PaymentCanceled} {
			if err := OnPaymentChanged(queue, owner)(ctx, payment.PaymentChanged{
				OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 101, Amount: 160,
				Orders: []payment.PaymentOrderReceivable{{OrderNo: "O000000000NEW", StoreID: 201, Amount: 160, Currency: "TWD"}},
				Status: status, PaidAt: &paid,
			}); err != nil {
				return err
			}
		}
		if err := OnPaymentChanged(queue, owner)(ctx, payment.PaymentChanged{
			OccurredAt: occurred, PaymentID: uuid.NewV7(), BuyerID: 101, Amount: 260,
			Orders: []payment.PaymentOrderReceivable{
				{OrderNo: "O000000000NEW", StoreID: 201, Amount: 160, Currency: "TWD"},
				{OrderNo: "OLD-1", StoreID: 202, Amount: 100, Currency: "TWD"},
			},
			Status: payment.PaymentSucceeded, PaidAt: &paid,
		}); err != nil {
			return err
		}
		for _, status := range []payment.PaymentRefundStatus{payment.RefundSucceeded, payment.RefundFailed} {
			if err := OnRefundChanged(queue, owner)(ctx, payment.RefundChanged{
				OccurredAt: occurred, RefundID: uuid.NewV7(), OrderNo: "O000000000NEW", RequestKey: "r1", Amount: 160, Currency: "TWD", Status: status,
			}); err != nil {
				return err
			}
		}
		return OnRefundChanged(queue, owner)(ctx, payment.RefundChanged{
			OccurredAt: occurred, RefundID: uuid.NewV7(), OrderNo: "OLD-1", RequestKey: "r2", Amount: 100, Currency: "TWD", Status: payment.RefundSucceeded,
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	rows, err := d.Pool().Query(ctx, `SELECT args->>'routing_key', COALESCE(args->'body'->>'order_id', args->'body'->>'orderId') FROM river.river_job WHERE kind = 'legacy.rabbitmq_publish' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got [][2]string
	for rows.Next() {
		var key, orderNo string
		if err := rows.Scan(&key, &orderNo); err != nil {
			t.Fatal(err)
		}
		got = append(got, [2]string{key, orderNo})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"payment.success", "OLD-1"}, {"refund.succeeded", "OLD-1"}}
	if !slices.Equal(got, want) {
		t.Fatalf("relayed jobs = %v, want %v", got, want)
	}
}
