//go:build integration

package ordering

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const retention = 180 * 24 * time.Hour

type purgePayments struct {
	*payment.Module
	mu       sync.Mutex
	refunds  map[string]payment.PaymentRefund
	payments map[string]payment.OrderPayment
	closures map[string]payment.OrderRefundClosure
	disputes map[string]payment.OrderDisputes
	hook     func()
}

func (p *purgePayments) RefundsByRequestKeys(_ context.Context, keys []string) ([]payment.PaymentRefund, error) {
	var out []payment.PaymentRefund
	for _, k := range keys {
		if r, ok := p.refunds[k]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (p *purgePayments) PaymentsByOrderNos(_ context.Context, orderNos []string) ([]payment.OrderPayment, error) {
	var out []payment.OrderPayment
	for _, no := range orderNos {
		if v, ok := p.payments[no]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}

func (p *purgePayments) RefundClosureByOrderNos(_ context.Context, orderNos []string) ([]payment.OrderRefundClosure, error) {
	p.mu.Lock()
	hook := p.hook
	p.hook = nil
	p.mu.Unlock()
	if hook != nil {
		hook()
	}
	var out []payment.OrderRefundClosure
	for _, no := range orderNos {
		if c, ok := p.closures[no]; ok {
			c.OrderNo = no
			out = append(out, c)
		}
	}
	return out, nil
}

func (p *purgePayments) DisputesByOrderNos(_ context.Context, orderNos []string) ([]payment.OrderDisputes, error) {
	var out []payment.OrderDisputes
	for _, no := range orderNos {
		if d, ok := p.disputes[no]; ok {
			d.OrderNo = no
			out = append(out, d)
		}
	}
	return out, nil
}

type purgeFixture struct {
	*lifecycleFixture
	pay     *purgePayments
	module  *Module
	cleared []OrderPersonalDataCleared
}

func setupPurge(t *testing.T) *purgeFixture {
	t.Helper()
	base := setupLifecycleFixture(t, 2026, 2027)
	f := &purgeFixture{
		lifecycleFixture: base,
		pay: &purgePayments{
			Module:  base.payments,
			refunds: map[string]payment.PaymentRefund{}, payments: map[string]payment.OrderPayment{},
			closures: map[string]payment.OrderRefundClosure{}, disputes: map[string]payment.OrderDisputes{},
		},
	}
	queue, err := jobs.NewInsertOnly(base.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	f.module = newModule(ports{
		Logger: slog.New(slog.DiscardHandler),
		Preservation: preservation.New(preservation.Deps{DB: base.d, Now: func() time.Time {
			base.mu.Lock()
			defer base.mu.Unlock()
			return base.now
		}}),
		Parties:  partyfixture.DB(base.d),
		DB:       base.d,
		Events:   base.bus,
		Jobs:     queue,
		Calendar: base.calendar,
		Buyers:   base.buyers,
		Stores:   base.sellers,
		Shipping: base.shippings,
		Catalog:  base.catalog,
		Cart:     base.cart,
		Coupon:   base.coupon,
		Payments: f.pay,
		Media:    base.media,
		NewID:    uuid.NewV7,
		Now: func() time.Time {
			base.mu.Lock()
			defer base.mu.Unlock()
			return base.now
		},
	})
	events.Subscribe(base.bus, func(_ context.Context, e OrderPersonalDataCleared) error {
		base.mu.Lock()
		defer base.mu.Unlock()
		f.cleared = append(f.cleared, e)
		return nil
	})
	events.Subscribe(base.bus, f.module.OnBuyerDeleted)
	events.Subscribe(base.bus, f.module.OnBuyerErasable)
	return f
}

func (f *purgeFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *purgeFixture) complete(t *testing.T, id ids.OrderID, at time.Time) {
	t.Helper()
	f.exec(t, `UPDATE ordering.orders SET status = 'COMPLETED', completed_at = $2 WHERE id = $1`, id, at)
}

func (f *purgeFixture) completedOrder(t *testing.T, key string) (fulfillmentOrder, time.Time) {
	t.Helper()
	o := f.paidOrder(t, key, nil, 1)
	at := f.now
	f.complete(t, o.ID, at)
	return o, at
}

func (f *purgeFixture) purgeAt(t *testing.T, now time.Time) {
	t.Helper()
	if err := f.tryPurgeAt(now); err != nil {
		t.Fatal(err)
	}
}

func (f *purgeFixture) tryPurgeAt(now time.Time) error {
	f.setNow(now)
	var cursor uuid.UUID
	var errs []error
	for {
		next, err := f.module.PurgePersonalData(context.Background(), cursor)
		errs = append(errs, err)
		if next == nil {
			return errors.Join(errs...)
		}
		cursor = *next
	}
}

func (f *purgeFixture) isCleared(t *testing.T, id ids.OrderID) bool {
	t.Helper()
	var cleared bool
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT personal_data_cleared_at IS NOT NULL FROM ordering.orders WHERE id = $1`, id).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	return cleared
}

func (f *purgeFixture) wantCleared(t *testing.T, name string, id ids.OrderID, want bool) {
	t.Helper()
	if got := f.isCleared(t, id); got != want {
		t.Fatalf("%s: cleared = %v, want %v", name, got, want)
	}
}

func (f *purgeFixture) rows(t *testing.T, table, column string, id uuid.UUID) []map[string]any {
	t.Helper()
	rows, err := f.d.Pool().Query(context.Background(), `SELECT to_jsonb(x) FROM `+table+` x WHERE x.`+column+` = $1 ORDER BY x.id`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var row map[string]any
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *purgeFixture) refundRecord(key string, status payment.PaymentRefundStatus) {
	f.pay.refunds[key] = payment.PaymentRefund{RequestKey: key, Status: status, Amount: 1}
}

func (f *purgeFixture) sellerRefund(t *testing.T, orderID ids.OrderID, at time.Time) string {
	t.Helper()
	id := ids.New[ids.SellerRefundID](uuid.NewV7)
	f.exec(t, `INSERT INTO ordering.seller_refunds (id, order_id, amount, reason, created_at) VALUES ($1, $2, 1, '補償', $3)`, id, orderID, at)
	return model.SellerRefundKey(id)
}

func (f *purgeFixture) returnRow(t *testing.T, orderID ids.OrderID, status string, closedAt *time.Time) {
	t.Helper()
	f.exec(t, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, closed_at)
		VALUES ($1, $2, gen_random_uuid(), $3, 'OTHER', $4, $4, $5)`, uuid.NewV7(), orderID, status, f.now, closedAt)
}

func (f *purgeFixture) notReceivedRow(t *testing.T, orderID ids.OrderID, status string, closedAt *time.Time) {
	t.Helper()
	f.exec(t, `INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, description, reported_at, respond_due_at, closed_at)
		VALUES ($1, $2, gen_random_uuid(), $3, '沒收到，電話 0912345678', $4, $4, $5)`, uuid.NewV7(), orderID, status, f.now, closedAt)
}

func TestPurgeClearsOnlyPersonalFieldsAfterExactly180Days(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	o := f.shippedOrder(t, "purge-fields")
	id, err := f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{
		Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonDefective, Description: "壞了，打給我", EvidenceTokens: []string{"purge-claim"}, RequestID: uuid.NewV4(),
	})
	if err != nil {
		t.Fatal(err)
	}
	f.approveReturn(t, o, id)
	f.shipReturn(t, o, id)
	if err := f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, o.Amount-o.Amount/2, "缺件", "purge-inspect")); err != nil {
		t.Fatal(err)
	}
	f.refundRecord(model.ReturnRefundKey(id), payment.RefundSucceeded)
	f.notReceivedRow(t, o.ID, "WITHDRAWN", &f.now)
	f.exec(t, `UPDATE ordering.orders SET address_line2 = '3 樓', buyer_note = '請打 0912345678' WHERE id = $1`, o.ID)
	completedAt := f.now.Add(time.Hour)
	f.complete(t, o.ID, completedAt)
	f.exec(t, `UPDATE ordering.return_requests SET return_address_line2 = '2 樓' WHERE order_id = $1`, o.ID)

	tables := map[string]string{
		"ordering.orders": "id", "ordering.return_requests": "order_id", "ordering.not_received_reports": "order_id",
		"ordering.seller_refunds": "order_id", "ordering.shipments": "order_id", "ordering.order_items": "order_id",
	}
	snapshot := func() map[string][]map[string]any {
		out := map[string][]map[string]any{}
		for table, column := range tables {
			out[table] = f.rows(t, table, column, o.ID.UUID())
		}
		return out
	}
	before := snapshot()

	f.purgeAt(t, completedAt.Add(retention-time.Microsecond))
	if !reflect.DeepEqual(snapshot(), before) || len(f.cleared) != 0 || f.media.IsDeleted(mediatest.AssetFor("purge-claim")) {
		t.Fatal("nothing may change before the 180 days are over")
	}
	f.purgeAt(t, completedAt.Add(retention))
	f.wantCleared(t, "at 180 days", o.ID, true)
	after := snapshot()

	row := before["ordering.orders"][0]
	for _, column := range []string{"receiver_name", "receiver_phone", "postal_code", "address_line1", "address_line2"} {
		if row[column] == nil {
			t.Fatalf("fixture has no %s", column)
		}
		row[column] = nil
	}
	row["buyer_note"] = ""
	row["personal_data_cleared_at"] = after["ordering.orders"][0]["personal_data_cleared_at"]
	for _, r := range before["ordering.return_requests"] {
		for _, column := range []string{"description", "return_receiver_name", "return_receiver_phone", "return_region_code", "return_postal_code",
			"return_administrative_area", "return_locality", "return_address_line1", "return_address_line2"} {
			if r[column] == nil {
				t.Fatalf("fixture has no %s", column)
			}
			r[column] = nil
		}
	}
	for _, r := range before["ordering.not_received_reports"] {
		r["description"] = nil
	}
	for table := range tables {
		if !reflect.DeepEqual(after[table], before[table]) {
			t.Fatalf("%s after = %v, want %v", table, after[table], before[table])
		}
	}
	for _, token := range []string{"purge-claim", "purge-inspect", "label-" + id.String()} {
		if !f.media.IsDeleted(mediatest.AssetFor(token)) {
			t.Fatalf("%s must be released", token)
		}
	}
	var evidence int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM ordering.after_sale_evidence`).Scan(&evidence); err != nil || evidence != 0 {
		t.Fatalf("evidence rows = %d, %v", evidence, err)
	}

	f.purgeAt(t, completedAt.Add(retention+48*time.Hour))
	if !reflect.DeepEqual(snapshot(), after) {
		t.Fatal("a second run must change nothing")
	}
	want := OrderPersonalDataCleared{OrderID: o.ID, OrderNo: o.No, OccurredAt: completedAt.Add(retention)}
	if len(f.cleared) != 1 || f.cleared[0] != want {
		t.Fatalf("events = %+v, want one %+v", f.cleared, want)
	}
	f.assertLockOrderClean(t)
}

func TestPurgeIsBlockedByEveryUnfinishedMatter(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	type blocker func(t *testing.T, o fulfillmentOrder) (resolve func())
	refundInStatus := func(status payment.PaymentRefundStatus) blocker {
		return func(t *testing.T, o fulfillmentOrder) func() {
			key := f.sellerRefund(t, o.ID, f.now)
			f.refundRecord(key, status)
			return func() { f.refundRecord(key, payment.RefundSucceeded) }
		}
	}
	needsActionThen := func(closure payment.PaymentRefundStatus) blocker {
		return func(t *testing.T, o fulfillmentOrder) func() {
			key := f.sellerRefund(t, o.ID, f.now)
			f.refundRecord(key, payment.RefundNeedsAction)
			return func() { f.refundRecord(key, closure) }
		}
	}
	cancel := func(t *testing.T, o fulfillmentOrder, paid bool) uuid.UUID {
		id := uuid.NewV7()
		f.exec(t, `UPDATE ordering.orders SET status = 'CANCELLED', completed_at = NULL, cancelled_at = $2, paid_at = CASE WHEN $3::boolean THEN paid_at END WHERE id = $1`, o.ID, f.now, paid)
		f.exec(t, `INSERT INTO ordering.cancellations (id, order_id, role, created_at) VALUES ($1, $2, 'SYSTEM', $3)`, id, o.ID, f.now)
		return id
	}
	paymentInStatus := func(status payment.PaymentStatus) blocker {
		return func(t *testing.T, o fulfillmentOrder) func() {
			cancel(t, o, false)
			p := payment.OrderPayment{ID: ids.New[ids.PaymentID](uuid.NewV7), Status: status, Order: payment.PaymentOrderReceivable{OrderNo: o.No, Amount: o.Amount, Currency: "TWD"}}
			f.pay.payments[o.No] = p
			return func() {
				p.Status = payment.PaymentCanceled
				f.pay.payments[o.No] = p
			}
		}
	}
	cases := map[string]blocker{
		"payment creating":   paymentInStatus(payment.PaymentCreating),
		"payment awaiting":   paymentInStatus(payment.PaymentAwaitingPayment),
		"payment processing": paymentInStatus(payment.PaymentProcessing),
		"payment anomaly":    paymentInStatus(payment.PaymentAnomaly),
		"open return": func(t *testing.T, o fulfillmentOrder) func() {
			f.returnRow(t, o.ID, "REQUESTED", nil)
			return func() {
				f.exec(t, `UPDATE ordering.return_requests SET status = 'WITHDRAWN', closed_at = requested_at WHERE order_id = $1`, o.ID)
			}
		},
		"open not received": func(t *testing.T, o fulfillmentOrder) func() {
			f.notReceivedRow(t, o.ID, "REPORTED", nil)
			return func() {
				f.exec(t, `UPDATE ordering.not_received_reports SET status = 'WITHDRAWN', closed_at = reported_at WHERE order_id = $1`, o.ID)
			}
		},
		"refund pending":       refundInStatus(payment.RefundPending),
		"refund refunding":     refundInStatus(payment.RefundRefunding),
		"refund needs action":  refundInStatus(payment.RefundNeedsAction),
		"refund anomaly":       refundInStatus(payment.RefundAnomaly),
		"refunded externally":  needsActionThen(payment.RefundRefundedExternally),
		"recovered by dispute": needsActionThen(payment.RefundRecoveredByDispute),
		"waived":               needsActionThen(payment.RefundWaived),
		"refund not sent": func(t *testing.T, o fulfillmentOrder) func() {
			key := f.sellerRefund(t, o.ID, f.now)
			return func() { f.refundRecord(key, payment.RefundSucceeded) }
		},
		"refund row outside the order's own": func(t *testing.T, o fulfillmentOrder) func() {
			f.pay.closures[o.No] = payment.OrderRefundClosure{HasOpen: true}
			return func() { delete(f.pay.closures, o.No) }
		},
		"cancellation refund not sent": func(t *testing.T, o fulfillmentOrder) func() {
			id := cancel(t, o, true)
			return func() { f.refundRecord("cancel:"+id.String(), payment.RefundSucceeded) }
		},
		"paid after cancellation without a refund": func(t *testing.T, o fulfillmentOrder) func() {
			cancel(t, o, false)
			paidAt := f.now.Add(time.Minute)
			p := payment.OrderPayment{ID: ids.New[ids.PaymentID](uuid.NewV7), Status: payment.PaymentSucceeded, PaidAt: &paidAt, Order: payment.PaymentOrderReceivable{OrderNo: o.No, Amount: o.Amount, Currency: "TWD"}}
			f.pay.payments[o.No] = p
			return func() { f.refundRecord(model.LatePaymentRefundKey(p.ID, o.No), payment.RefundSucceeded) }
		},
		"open dispute": func(t *testing.T, o fulfillmentOrder) func() {
			f.pay.disputes[o.No] = payment.OrderDisputes{HasOpen: true}
			return func() { delete(f.pay.disputes, o.No) }
		},
		"not ended": func(t *testing.T, o fulfillmentOrder) func() {
			f.exec(t, `UPDATE ordering.orders SET status = 'PAID' WHERE id = $1`, o.ID)
			return func() { f.exec(t, `UPDATE ordering.orders SET status = 'COMPLETED' WHERE id = $1`, o.ID) }
		},
	}
	start := f.now
	i := 0
	for name, block := range cases {
		i++
		f.setNow(start)
		o, at := f.completedOrder(t, "purge-block-"+string(rune('a'+i)))
		resolve := block(t, o)
		now := at.Add(2 * retention)
		f.purgeAt(t, now)
		f.wantCleared(t, name+" blocked", o.ID, false)
		resolve()
		f.purgeAt(t, now)
		f.wantCleared(t, name+" resolved", o.ID, true)
	}
	f.assertLockOrderClean(t)
}

func TestPurgeRechecksEverythingUnderTheOrderLock(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	start := f.now
	for name, change := range map[string]func(o fulfillmentOrder, now time.Time){
		"return opened": func(o fulfillmentOrder, _ time.Time) { f.returnRow(t, o.ID, "REQUESTED", nil) },
		"order reopened": func(o fulfillmentOrder, _ time.Time) {
			f.exec(t, `UPDATE ordering.orders SET status = 'SHIPPED' WHERE id = $1`, o.ID)
		},
		"end moved later": func(o fulfillmentOrder, now time.Time) { f.complete(t, o.ID, now) },
	} {
		f.setNow(start)
		o, at := f.completedOrder(t, "purge-recheck-"+strings.ReplaceAll(name, " ", "-"))
		now := at.Add(retention)
		f.pay.hook = func() { change(o, now) }
		f.purgeAt(t, now)
		f.wantCleared(t, name, o.ID, false)
		f.exec(t, `UPDATE ordering.orders SET status = 'PAID' WHERE id = $1`, o.ID)
	}
	f.assertLockOrderClean(t)
}

func TestPurgeCountsFromTheLatestEnd(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	const gap = 10 * 24 * time.Hour
	cases := map[string]func(t *testing.T, o fulfillmentOrder, at time.Time){
		"paid": func(t *testing.T, o fulfillmentOrder, at time.Time) {
			f.exec(t, `UPDATE ordering.orders SET paid_at = $2 WHERE id = $1`, o.ID, at)
		},
		"return closed": func(t *testing.T, o fulfillmentOrder, at time.Time) { f.returnRow(t, o.ID, "WITHDRAWN", &at) },
		"not received closed": func(t *testing.T, o fulfillmentOrder, at time.Time) {
			f.notReceivedRow(t, o.ID, "WITHDRAWN", &at)
		},
		"seller refund": func(t *testing.T, o fulfillmentOrder, at time.Time) {
			f.refundRecord(f.sellerRefund(t, o.ID, at), payment.RefundSucceeded)
		},
		"refund closed": func(_ *testing.T, o fulfillmentOrder, at time.Time) {
			f.pay.closures[o.No] = payment.OrderRefundClosure{LastClosedAt: &at}
		},
		"dispute closed": func(_ *testing.T, o fulfillmentOrder, at time.Time) {
			f.pay.disputes[o.No] = payment.OrderDisputes{LastClosedAt: &at}
		},
	}
	start := f.now
	i := 0
	for name, end := range cases {
		i++
		f.setNow(start)
		o, completedAt := f.completedOrder(t, "purge-start-"+string(rune('a'+i)))
		latest := completedAt.Add(gap)
		end(t, o, latest)
		f.purgeAt(t, latest.Add(retention-time.Microsecond))
		f.wantCleared(t, name+" one microsecond early", o.ID, false)
		f.purgeAt(t, latest.Add(retention))
		f.wantCleared(t, name, o.ID, true)
	}
	f.assertLockOrderClean(t)
}

func TestAnErasableBuyerSkipsTheWaitButNotTheConditions(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	settled, at := f.completedOrder(t, "purge-deleted")
	open, _ := f.completedOrder(t, "purge-deleted-open")
	other, _ := f.completedOrder(t, "purge-deleted-other")
	f.exec(t, `UPDATE ordering.orders SET buyer_id = $2 WHERE id = $1`, open.ID, settled.Owner.BuyerID)
	f.returnRow(t, open.ID, "REQUESTED", nil)

	for range 2 {
		if err := publishInTx(ctx, f.d, f.bus, buyer.BuyerDeleted{EventID: uuid.NewV7(), BuyerID: settled.Owner.BuyerID, AccountID: settled.Owner.AccountID, OccurredAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	if hide, clearing := f.jobCount(t, purge.KindSyncVisibility), f.jobCount(t, purge.KindPurgePersonalData); hide != 1 || clearing != 0 {
		t.Fatalf("after deactivation: %d hide jobs and %d purge jobs, want 1 and 0", hide, clearing)
	}
	now := at.Add(time.Hour)
	f.purgeAt(t, now)
	f.wantCleared(t, "deactivated but not yet erasable", settled.ID, false)
	f.makeErasable(t, settled.Owner.BuyerID)
	for range 2 {
		if err := publishInTx(ctx, f.d, f.bus, buyer.BuyerErasable{BuyerID: settled.Owner.BuyerID, AccountID: settled.Owner.AccountID}); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.jobCount(t, purge.KindPurgePersonalData); n != 1 {
		t.Fatalf("purge jobs = %d, want one for the release", n)
	}
	f.purgeAt(t, now)
	f.wantCleared(t, "settled order of the deleted buyer", settled.ID, true)
	f.wantCleared(t, "open order of the deleted buyer", open.ID, false)
	f.wantCleared(t, "another buyer", other.ID, false)

	f.exec(t, `UPDATE ordering.return_requests SET status = 'WITHDRAWN', closed_at = requested_at WHERE order_id = $1`, open.ID)
	f.purgeAt(t, now)
	f.wantCleared(t, "closed afterwards", open.ID, true)
	f.assertLockOrderClean(t)
}

func (f *purgeFixture) makeErasable(t *testing.T, buyerID ids.BuyerID) {
	t.Helper()
	f.exec(t, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), erasable_at = now() WHERE buyer_id = $1`, buyerID)
}

func (f *purgeFixture) hold(t *testing.T, subject preservation.Subject) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.d, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.d.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *purgeFixture) storeAccount(t *testing.T, storeID ids.StoreID) ids.AccountID {
	t.Helper()
	st, err := f.sellers.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	return st.AccountID
}

func TestPurgeKeepsAnOrderWhileEitherPartyIsHeld(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	held, at := f.completedOrder(t, "purge-held")
	free, _ := f.completedOrder(t, "purge-held-free")
	expired := at.Add(retention)
	release := f.hold(t, preservation.Account(held.Owner.AccountID))
	f.purgeAt(t, expired)
	f.wantCleared(t, "buyer account held", held.ID, false)
	f.wantCleared(t, "order behind the held one", free.ID, true)
	release()
	f.purgeAt(t, expired)
	f.wantCleared(t, "buyer account released", held.ID, true)

	for name, subject := range map[string]func(o fulfillmentOrder) preservation.Subject{
		"store": func(o fulfillmentOrder) preservation.Subject {
			return preservation.Subject{Kind: preservation.SubjectStore, ID: o.StoreID.UUID()}
		},
		"store owner account": func(o fulfillmentOrder) preservation.Subject {
			return preservation.Account(f.storeAccount(t, o.StoreID))
		},
	} {
		o, completedAt := f.completedOrder(t, "purge-held-"+strings.ReplaceAll(name, " ", "-"))
		release := f.hold(t, subject(o))
		f.purgeAt(t, completedAt.Add(retention))
		f.wantCleared(t, name+" held", o.ID, false)
		release()
		f.purgeAt(t, completedAt.Add(retention))
		f.wantCleared(t, name+" released", o.ID, true)
	}
	f.assertLockOrderClean(t)
}

func (f *purgeFixture) workVisibilityJobs(t *testing.T) {
	t.Helper()
	workers := river.NewWorkers()
	purge.AddWorkers(workers, f.module.purge)
	worker, err := jobs.NewWorker(f.d, workers, map[string]int{river.QueueDefault: 2}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(ctx) }()
	const unfinished = "SELECT count(*)::text FROM river.river_job WHERE kind = $1 AND state <> 'completed'"
	deadline := time.Now().Add(30 * time.Second)
	left := f.scalar(t, unfinished, purge.KindSyncVisibility)
	for left != "0" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		left = f.scalar(t, unfinished, purge.KindSyncVisibility)
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if left != "0" {
		t.Fatalf("%s visibility jobs did not complete", left)
	}
}

func (f *purgeFixture) syncVisibility(t *testing.T) error {
	t.Helper()
	next, err := f.module.purge.SyncVisibilityPage(context.Background(), ids.BuyerID{}, uuid.UUID{})
	if next != nil {
		t.Fatal("one page is enough for this fixture")
	}
	return err
}

func TestADeletedBuyersSettledOrderLooksClearedToTheStoreWhileTheDataStays(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	o, at := f.completedOrder(t, "purge-hidden")
	release := f.hold(t, preservation.Account(o.Owner.AccountID))
	name := f.scalar(t, "SELECT receiver_name FROM ordering.orders WHERE id = $1", o.ID)
	search := func() int {
		t.Helper()
		found, err := f.module.ListSellerOrders(ctx, o.StoreID, SellerOrderFilter{Keyword: name, MatchRecipient: true}, nil, 20)
		if err != nil {
			t.Fatal(err)
		}
		return len(found.Orders)
	}
	if n := search(); n != 1 {
		t.Fatalf("before closing the store finds %d orders by recipient, want 1", n)
	}
	if err := publishInTx(ctx, f.d, f.bus, buyer.BuyerDeleted{EventID: uuid.NewV7(), BuyerID: o.Owner.BuyerID, AccountID: o.Owner.AccountID, OccurredAt: at}); err != nil {
		t.Fatal(err)
	}
	if n := f.jobCount(t, purge.KindSyncVisibility); n != 1 {
		t.Fatalf("deactivation must queue the job that hides settled orders, queued %d", n)
	}
	f.setNow(at)
	f.workVisibilityJobs(t)
	seller, err := f.module.SellerOrderView(ctx, o.StoreID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	page, err := f.module.ListSellerOrders(ctx, o.StoreID, SellerOrderFilter{}, nil, 20)
	if err != nil || len(page.Orders) == 0 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	one, err := f.module.StoreOrder(ctx, o.StoreID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]Order{"view": seller.Order, "list": page.Orders[0], "order": one} {
		if got.PersonalDataClearedAt == nil || got.Recipient.Name != "" || got.Recipient.Phone != "" || len(got.Recipient.Address.Lines) != 0 || got.BuyerNote != "" {
			t.Errorf("%s shows the deleted buyer: %+v", name, got)
		}
	}
	admin, err := f.module.AdminOrderView(ctx, o.No)
	if err != nil || admin.PersonalDataClearedAt != nil || admin.Recipient.Name == "" {
		t.Fatalf("admin keeps seeing the data: %+v, %v", admin.Order, err)
	}
	if got := f.scalar(t, "SELECT (receiver_name IS NOT NULL)::text FROM ordering.orders WHERE id = $1", o.ID); got != "true" {
		t.Fatal("the data must stay")
	}
	if n := search(); n != 0 {
		t.Fatalf("the store still finds %d orders by the deleted buyer's name", n)
	}
	release()
	f.purgeAt(t, at.Add(time.Hour))
	f.wantCleared(t, "closed but not yet erasable", o.ID, false)
}

func TestADeletedBuyersOrderStaysVisibleUntilSettledAndShowsAgainWhenReopened(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	o, at := f.completedOrder(t, "purge-unhide")
	f.pay.disputes[o.No] = payment.OrderDisputes{HasOpen: true}
	if err := publishInTx(ctx, f.d, f.bus, buyer.BuyerDeleted{EventID: uuid.NewV7(), BuyerID: o.Owner.BuyerID, AccountID: o.Owner.AccountID, OccurredAt: at}); err != nil {
		t.Fatal(err)
	}
	shown := func() bool {
		t.Helper()
		got, err := f.module.StoreOrder(ctx, o.StoreID, o.No)
		if err != nil {
			t.Fatal(err)
		}
		return got.Recipient.Name != ""
	}

	f.setNow(at)
	f.workVisibilityJobs(t)
	if !shown() {
		t.Fatal("an unsettled order keeps showing the recipient")
	}
	delete(f.pay.disputes, o.No)
	if err := f.syncVisibility(t); err != nil {
		t.Fatal(err)
	}
	if shown() {
		t.Fatal("a settled order of a deleted buyer hides the recipient")
	}
	f.pay.disputes[o.No] = payment.OrderDisputes{HasOpen: true}
	if err := f.syncVisibility(t); err != nil {
		t.Fatal(err)
	}
	if !shown() {
		t.Fatal("a reopened order shows the recipient again")
	}
}

func TestOneOrderThatCannotBeHiddenDoesNotKeepTheOthersVisible(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	bad, at := f.completedOrder(t, "hide-fail-bad")
	good, _ := f.completedOrder(t, "hide-fail-good")
	if bad.ID.String() > good.ID.String() {
		bad, good = good, bad
	}
	f.setNow(at)
	f.exec(t, `UPDATE ordering.orders SET buyer_deleted_at = $1`, at)
	f.exec(t, `ALTER TABLE ordering.orders ADD CONSTRAINT refuse_one CHECK (recipient_hidden_at IS NULL OR order_no <> '`+bad.No+`')`)
	if err := f.syncVisibility(t); err == nil || !strings.Contains(err.Error(), bad.No) {
		t.Fatalf("the failing order must be reported: %v", err)
	}
	got, err := f.module.StoreOrder(ctx, good.StoreID, good.No)
	if err != nil {
		t.Fatal(err)
	}
	if got.Recipient.Name != "" {
		t.Fatal("the order after the failing one must still be hidden")
	}
}

func TestPurgeKeepsGoingAfterOneOrderFailsAndRollsThatOneBack(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	bad, at := f.completedOrder(t, "purge-fail-bad")
	good, _ := f.completedOrder(t, "purge-fail-good")
	refuse := true
	events.Subscribe(f.bus, func(_ context.Context, e OrderPersonalDataCleared) error {
		if refuse && e.OrderID == bad.ID {
			return errors.New("subscriber refused")
		}
		return nil
	})
	if err := f.tryPurgeAt(at.Add(retention)); err == nil {
		t.Fatal("the failure must be reported")
	}
	f.wantCleared(t, "failing order", bad.ID, false)
	f.wantCleared(t, "order after the failing one", good.ID, true)
	var name *string
	if err := f.d.Pool().QueryRow(ctx, `SELECT receiver_name FROM ordering.orders WHERE id = $1`, bad.ID).Scan(&name); err != nil || name == nil {
		t.Fatalf("the failed order must keep its data: %v, %v", name, err)
	}
	refuse = false
	f.purgeAt(t, at.Add(retention))
	f.wantCleared(t, "next run", bad.ID, true)
}

func TestPurgeReachesOrdersBehindAFullPageOfBlockedOnes(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	var last fulfillmentOrder
	var at time.Time
	for i, key := range []string{"purge-page-a", "purge-page-b", "purge-page-c", "purge-page-d"} {
		last, at = f.completedOrder(t, key)
		if i < 3 {
			f.pay.disputes[last.No] = payment.OrderDisputes{HasOpen: true}
		}
	}
	f.setNow(at.Add(retention))
	queue, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	svc := purge.New(purge.Deps{
		Logger:       slog.New(slog.DiscardHandler),
		Preservation: preservation.New(preservation.Deps{DB: f.d, Now: func() time.Time { return at.Add(retention) }}),
		DB:           f.d, Events: f.bus, Jobs: queue, Payments: f.pay, Refunds: f.module.fulfill, Evidence: f.module.afterSale, Parties: partyfixture.DB(f.d),
		Now: func() time.Time { return at.Add(retention) }, BatchSize: 2,
	})
	var cursor uuid.UUID
	pages := 0
	for {
		next, err := svc.PurgePage(ctx, ids.BuyerID{}, cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		if next == nil {
			break
		}
		cursor = *next
	}
	f.wantCleared(t, "behind the blocked page", last.ID, true)
	if pages < 2 || len(f.cleared) != 1 {
		t.Fatalf("pages = %d, events = %d", pages, len(f.cleared))
	}
}

func TestPurgeDropsTheCheckoutHashOnlyWhenEveryOrderOfItIsCleared(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	first, at := f.completedOrder(t, "purge-hash-first")
	second, _ := f.completedOrder(t, "purge-hash-second")
	f.exec(t, `UPDATE ordering.orders SET checkout_id = (SELECT checkout_id FROM ordering.orders WHERE id = $1) WHERE id = $2`, first.ID, second.ID)
	f.pay.disputes[second.No] = payment.OrderDisputes{HasOpen: true}
	hasHash := func() bool {
		var has bool
		if err := f.d.Pool().QueryRow(ctx, `SELECT request_hash IS NOT NULL FROM ordering.checkouts WHERE buyer_id = $1 AND idempotency_key = 'purge-hash-first'`, first.Owner.BuyerID).Scan(&has); err != nil {
			t.Fatal(err)
		}
		return has
	}
	f.purgeAt(t, at.Add(retention))
	f.wantCleared(t, "first", first.ID, true)
	if !hasHash() {
		t.Fatal("the hash must stay while another order of the checkout still has its data")
	}
	delete(f.pay.disputes, second.No)
	f.purgeAt(t, at.Add(retention))
	f.wantCleared(t, "second", second.ID, true)
	if hasHash() {
		t.Fatal("the hash must be dropped once every order of the checkout is cleared")
	}

	opts, err := f.shippings.ShippingOptions(ctx, first.StoreID)
	if err != nil || len(opts) == 0 {
		t.Fatal(err)
	}
	orders := f.orderCount(t)
	_, err = f.module.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner: first.Owner, IdempotencyKey: "purge-hash-first",
		Items:         []CheckoutItemInput{{SkuID: first.SkuID, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"}},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: first.StoreID, ShippingOptionHandle: opts[0].ID.String(), ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	wantReason(t, err, apperr.ReasonIdempotencyKeyReused)
	if got := f.orderCount(t); got != orders {
		t.Fatalf("orders = %d, want %d", got, orders)
	}
}

func (f *purgeFixture) orderCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM ordering.orders`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestClearedOrdersReadAsClearedAndCannotBeRevealed(t *testing.T) {
	t.Parallel()
	f := setupPurge(t)
	ctx := context.Background()
	o := f.shippedOrder(t, "purge-reads")
	id := f.requestReturn(t, o, ReturnReasonDefective)
	f.approveReturn(t, o, id)
	f.shipReturn(t, o, id)
	if err := f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, o.Amount, "")); err != nil {
		t.Fatal(err)
	}
	f.refundRecord(model.ReturnRefundKey(id), payment.RefundSucceeded)
	completedAt := f.now
	f.complete(t, o.ID, completedAt)
	search := func(keyword string) int {
		page, err := f.module.ListSellerOrders(ctx, o.StoreID, SellerOrderFilter{Keyword: keyword, MatchRecipient: true}, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Orders)
	}
	if search("王小明") != 1 {
		t.Fatal("the recipient search must find the order before the purge")
	}
	f.purgeAt(t, completedAt.Add(retention))
	clearedAt := completedAt.Add(retention)
	if search("王小明") != 0 || search(o.No) != 1 {
		t.Fatal("a cleared order is found by its number, not by the recipient")
	}

	if err := f.ordering.ApproveReturnRequest(ctx, f.sellerPaidInput(o, id, "label-"+id.String())); err != nil {
		t.Fatalf("repeating an approval after the purge: %v", err)
	}

	audits := func() int {
		var n int
		if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM adminaudit.records`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := audits()
	grounds := RevealGrounds{Reason: RevealReasonLegalRequest}
	actor := adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "test"}
	_, err := f.module.AdminRevealRecipient(ctx, actor, o.No, grounds)
	wantReason(t, err, apperr.ReasonOrderPersonalDataCleared)
	_, err = f.module.AdminRevealReturnDetails(ctx, actor, id, grounds)
	wantReason(t, err, apperr.ReasonOrderPersonalDataCleared)
	if after := audits(); after != before {
		t.Fatalf("audit records = %d, want %d", after, before)
	}

	buyerView, err := f.module.BuyerOrderView(ctx, o.Owner.BuyerID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	sellerView, err := f.module.SellerOrderView(ctx, o.StoreID, o.No)
	if err != nil {
		t.Fatal(err)
	}
	adminView, err := f.module.AdminOrderView(ctx, o.No)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]Order{"buyer": buyerView.Order, "seller": sellerView.Order, "admin": adminView.Order} {
		r := got.Recipient
		if got.PersonalDataClearedAt == nil || !got.PersonalDataClearedAt.Equal(clearedAt) || r.Name != "" || r.Phone != "" || r.Address.PostalCode != "" ||
			len(r.Address.Lines) != 0 || r.Address.Locality == "" || r.Address.AdministrativeArea == "" || r.Address.RegionCode != "TW" || got.BuyerNote != "" {
			t.Errorf("%s order = %+v", name, got)
		}
	}
	if len(adminView.ReturnRequests) != 1 || adminView.ReturnRequests[0].ReturnAddress != nil || adminView.ReturnRequests[0].Description != "" {
		t.Fatalf("returns = %+v", adminView.ReturnRequests)
	}
}
