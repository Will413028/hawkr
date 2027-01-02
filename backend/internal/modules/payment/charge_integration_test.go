//go:build integration

package payment_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	kindChargeCreate = "payment.charge_create"
	kindChargeSync   = "payment.charge_sync"
)

type chargeOrders struct {
	mu     sync.Mutex
	orders map[string]PaymentOrder
}

func (o *chargeOrders) put(order PaymentOrder) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if order.Currency == "" {
		order.Currency = "TWD"
	}
	o.orders[order.OrderNo] = order
}

type chargeFixture struct {
	db              *db.DB
	jobs            *queue
	inbox           *inbox.Inbox
	fake            *paymenttest.ChargeFake
	orders          *chargeOrders
	module          *Module
	accountFake     *paymenttest.Fake
	owners          *owners
	now             time.Time
	changes         []PaymentChanged
	refundChanges   []RefundChanged
	autoDone        []AutoRefundCompleted
	waiverVoided    []RefundWaiverVoided
	transfers       []TransferSucceeded
	transferInTx    []bool
	refundEventInTx []bool
	inTx            []bool
	logs            bytes.Buffer
}

func setupCharge(t *testing.T) *chargeFixture {
	t.Helper()
	return setupChargeWith(t, nil)
}

func setupChargeWith(t *testing.T, wrap func(*paymenttest.ChargeFake) ChargePort) *chargeFixture {
	t.Helper()
	steps := []testdb.Step{testdb.Migrations(migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()}, migrate.Module{Name: "payment", Dir: Migrations()}, migrate.Module{Name: "preservation", Dir: preservation.Migrations()})}
	f := &chargeFixture{db: pg.NewDB(t, steps...), jobs: &queue{}, fake: paymenttest.NewChargeFake(), orders: &chargeOrders{orders: map[string]PaymentOrder{}}, now: time.Date(2026, 11, 23, 4, 0, 0, 0, time.UTC)}
	bus := events.NewBus()
	events.Subscribe(bus, func(ctx context.Context, e PaymentChanged) error {
		_, ok := db.TxFrom(ctx)
		f.changes = append(f.changes, e)
		f.inTx = append(f.inTx, ok)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e RefundChanged) error {
		_, ok := db.TxFrom(ctx)
		f.refundChanges = append(f.refundChanges, e)
		f.refundEventInTx = append(f.refundEventInTx, ok)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e AutoRefundCompleted) error {
		_, ok := db.TxFrom(ctx)
		f.autoDone = append(f.autoDone, e)
		f.refundEventInTx = append(f.refundEventInTx, ok)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e RefundWaiverVoided) error {
		_, ok := db.TxFrom(ctx)
		f.waiverVoided = append(f.waiverVoided, e)
		f.refundEventInTx = append(f.refundEventInTx, ok)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e TransferSucceeded) error {
		_, ok := db.TxFrom(ctx)
		f.transfers = append(f.transfers, e)
		f.transferInTx = append(f.transferInTx, ok)
		return nil
	})
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	clock := func() time.Time { return f.now }
	f.inbox = inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: clock, Logger: log})
	var charge ChargePort = f.fake
	if wrap != nil {
		charge = wrap(f.fake)
	}
	f.accountFake, f.owners = paymenttest.NewFake(), &owners{emails: map[ids.StoreID]string{}}
	f.module = NewForTest(Ports{
		Preservation: preservation.New(preservation.Deps{DB: f.db, Now: clock}),
		DB:           f.db, Events: bus, Jobs: f.jobs, Inbox: f.inbox, Audit: adminaudit.New(f.db, clock), Provider: f.accountFake, Identity: f.owners,
		Charge: charge, Now: clock, Logger: log,
	})
	return f
}

func (f *chargeFixture) order(no string, buyerID ids.BuyerID, storeID ids.StoreID, amount int64) {
	f.orders.put(PaymentOrder{OrderNo: no, BuyerID: buyerID, StoreID: storeID, Amount: amount, Payable: true, Description: "商品"})
}

func (f *chargeFixture) unpayable(no string, buyerID ids.BuyerID) {
	f.orders.put(PaymentOrder{OrderNo: no, BuyerID: buyerID, StoreID: idfixture.Store(7), Amount: 100, Payable: false})
}

func (f *chargeFixture) pay(ctx context.Context, buyerID ids.BuyerID, orderNos ...string) (Payment, error) {
	f.orders.mu.Lock()
	orders := make([]PaymentOrder, len(orderNos))
	for i, no := range orderNos {
		order, found := f.orders.orders[no]
		if !found {
			f.orders.mu.Unlock()
			return Payment{}, fmt.Errorf("測試沒有建立訂單 %s", no)
		}
		orders[i] = order
	}
	f.orders.mu.Unlock()
	return f.module.CreatePayment(ctx, buyerID, orders)
}

func (f *chargeFixture) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	ctx := context.Background()
	var n int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, sql, args...).Scan(&n))
	return n
}

func (f *chargeFixture) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	ctx := context.Background()
	var s *string
	must(t, f.db.Conn(ctx).QueryRow(ctx, sql, args...).Scan(&s))
	if s == nil {
		return ""
	}
	return *s
}

func (f *chargeFixture) externalOf(t *testing.T, orderNo string) string {
	t.Helper()
	return f.text(t, "SELECT external_payment_id FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = $1)", orderNo)
}

func (f *chargeFixture) statusOf(t *testing.T, orderNo string) PaymentStatus {
	t.Helper()
	return PaymentStatus(f.text(t, "SELECT status FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = $1)", orderNo))
}

func (f *chargeFixture) keyOf(t *testing.T, orderNo string) string {
	t.Helper()
	return f.text(t, "SELECT id::text FROM payment.payment_attempts WHERE superseded_at IS NULL AND payment_id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = $1)", orderNo)
}

func (f *chargeFixture) create(t *testing.T, buyerID ids.BuyerID, orderNo string) Payment {
	t.Helper()
	p, err := f.pay(context.Background(), buyerID, orderNo)
	must(t, err)
	return p
}

func (f *chargeFixture) paymentIDs(t *testing.T, kind string) []ids.PaymentID {
	t.Helper()
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []ids.PaymentID
	for _, a := range f.jobs.args {
		if a.Kind() != kind {
			continue
		}
		raw, err := json.Marshal(a)
		must(t, err)
		var v struct {
			PaymentID ids.PaymentID `json:"payment_id"`
		}
		must(t, json.Unmarshal(raw, &v))
		out = append(out, v.PaymentID)
	}
	return out
}

func (f *chargeFixture) sync(t *testing.T, id ids.PaymentID) bool {
	t.Helper()
	again, err := f.module.SyncPayment(context.Background(), id)
	must(t, err)
	return again
}

func (f *chargeFixture) receive(t *testing.T, eventID, body string) {
	t.Helper()
	ctx := context.Background()
	h := http.Header{}
	h.Set(ChargeFakeEventHeader, eventID)
	must(t, f.module.ReceivePaymentEvent(ctx, h, []byte(body)))
	must(t, f.inbox.Dispatch(ctx, ChargeFakeName, eventID))
}

func (f *chargeFixture) changesTo(status PaymentStatus) int {
	n := 0
	for _, c := range f.changes {
		if c.Status == status {
			n++
		}
	}
	return n
}

func (f *chargeFixture) noViolations(t *testing.T) {
	t.Helper()
	if v := f.fake.Violations(); len(v) != 0 {
		t.Fatalf("provider 的呼叫違反規則：%v", v)
	}
}

func TestCreatePaymentCreatesTheIntentAfterCommitOutsideTheTransactionWithTheStoredKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-1", idfixture.Buyer(11), idfixture.Store(7), 250)
	p := f.create(t, idfixture.Buyer(11), "O-1")
	if p.Status != PaymentAwaitingPayment || p.ClientSecret == "" || p.Amount != 250 || len(p.Orders) != 1 || p.Orders[0].StoreID != idfixture.Store(7) || p.Orders[0].Amount != 250 || p.BuyerID != idfixture.Buyer(11) || p.Provider != ChargeFakeName {
		t.Fatalf("付款=%+v", p)
	}
	f.noViolations(t)
	if got := f.fake.Intents(); got != 1 {
		t.Fatalf("PaymentIntent %d 個", got)
	}
	if keys := f.fake.CreateKeys(); len(keys) != 1 || keys[0] != f.keyOf(t, "O-1") || len(keys[0]) != 36 {
		t.Fatalf("送出的冪等鍵=%v，列上的=%s", keys, f.keyOf(t, "O-1"))
	}
	if f.externalOf(t, "O-1") == "" || f.statusOf(t, "O-1") != PaymentAwaitingPayment {
		t.Fatalf("列沒有寫入外部 ID 與狀態：%s %s", f.externalOf(t, "O-1"), f.statusOf(t, "O-1"))
	}
	if got := f.paymentIDs(t, kindChargeCreate); len(got) != 1 || got[0] != p.ID {
		t.Fatalf("補做 job=%v", got)
	}
	if f.jobs.outsideTx() {
		t.Fatal("job 在 transaction 外排入")
	}
	if f.changesTo(PaymentAwaitingPayment) != 1 || !f.inTx[0] {
		t.Fatalf("PaymentChanged=%+v inTx=%v", f.changes, f.inTx)
	}
}

func TestCreatePaymentWhenTheProviderFailsReturnsPendingAndTheJobRetriesWithTheSameKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-2", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("provider 暫時不可用"))
	p := f.create(t, idfixture.Buyer(11), "O-2")
	if p.Status != PaymentCreating || p.ClientSecret != "" {
		t.Fatalf("pending 的付款=%+v", p)
	}
	if got := f.paymentIDs(t, kindChargeCreate); len(got) != 1 || got[0] != p.ID {
		t.Fatalf("失敗後沒有補做 job：%v", got)
	}
	if f.fake.Intents() != 0 || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE superseded_at IS NULL AND called_at IS NOT NULL") != 1 {
		t.Fatalf("失敗的呼叫之前要先記嘗試的 called_at；PaymentIntent %d 個", f.fake.Intents())
	}
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if f.statusOf(t, "O-2") != PaymentAwaitingPayment || f.fake.Intents() != 1 {
		t.Fatalf("補做之後狀態=%s，PaymentIntent %d 個", f.statusOf(t, "O-2"), f.fake.Intents())
	}
	if keys := f.fake.CreateKeys(); len(keys) != 2 || keys[0] != keys[1] || keys[0] != f.keyOf(t, "O-2") {
		t.Fatalf("兩次呼叫的冪等鍵=%v", keys)
	}
	f.noViolations(t)
}

func TestAReplayAfterALostResponseRecoversTheSameIntent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-3", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errors.New("回應遺失"))
	p := f.create(t, idfixture.Buyer(11), "O-3")
	if p.Status != PaymentCreating || f.fake.Intents() != 1 {
		t.Fatalf("付款=%+v，PaymentIntent %d 個", p, f.fake.Intents())
	}
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if f.statusOf(t, "O-3") != PaymentAwaitingPayment || f.fake.Intents() != 1 || f.externalOf(t, "O-3") != f.fake.IntentFor("O-3")[0] {
		t.Fatalf("取回失敗：狀態=%s，PaymentIntent %d 個", f.statusOf(t, "O-3"), f.fake.Intents())
	}
}

func TestAnUnresolvedCreateIsLookedUpPastTheResendWindowAndFailsOnlyAfterTheNotFoundWait(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-4", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("逾時"))
	p := f.create(t, idfixture.Buyer(11), "O-4")
	oldKey := f.keyOf(t, "O-4")
	calls, _, _ := f.fake.Calls()
	start := f.now
	f.now = start.Add(PaymentResendWindow + time.Minute)
	if err := f.module.CreatePaymentIntent(context.Background(), p.ID, false); err == nil {
		t.Fatal("查無但還沒過最短等待，job 應回錯誤稍後再查")
	}
	if f.statusOf(t, "O-4") != PaymentCreating || f.keyOf(t, "O-4") != oldKey || f.fake.LookupCalls() != 1 {
		t.Fatalf("滿等待之前：%s，鍵 %s，查回 %d 次", f.statusOf(t, "O-4"), f.keyOf(t, "O-4"), f.fake.LookupCalls())
	}
	f.now = start.Add(PaymentNotFoundAfter + time.Minute)
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if f.statusOf(t, "O-4") != PaymentCreateFailed || f.text(t, "SELECT failure_reason FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'O-4')") != "provider_not_found" {
		t.Fatalf("終局=%s", f.statusOf(t, "O-4"))
	}
	if after, _, _ := f.fake.Calls(); after != calls {
		t.Fatalf("過了視窗仍呼叫 CreatePayment：%d → %d 次", calls, after)
	}
	f.jobs.mu.Lock()
	f.jobs.args, f.jobs.opts = nil, nil
	f.jobs.mu.Unlock()
	created, _, err := f.module.SweepPayments(context.Background())
	must(t, err)
	if created != 0 || len(f.paymentIDs(t, kindChargeCreate)) != 0 {
		t.Fatalf("終局的列又被排補做：%d", created)
	}
	again := f.create(t, idfixture.Buyer(11), "O-4")
	if again.ID != p.ID || again.Status != PaymentAwaitingPayment || f.keyOf(t, "O-4") == oldKey || f.count(t, "SELECT count(*) FROM payment.payments") != 1 {
		t.Fatalf("重設=%+v，鍵 %s → %s", again, oldKey, f.keyOf(t, "O-4"))
	}
}

func TestAPermanentRefusalPutsThePaymentInTheCreationTerminalState(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-5", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(ErrChargePermanent)
	p := f.create(t, idfixture.Buyer(11), "O-5")
	if p.Status != PaymentCreateFailed || p.ClientSecret != "" {
		t.Fatalf("付款=%+v", p)
	}
	calls, _, _ := f.fake.Calls()
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if after, _, _ := f.fake.Calls(); after != calls || f.fake.Intents() != 0 {
		t.Fatalf("終局之後仍呼叫 provider：%d → %d", calls, after)
	}
}

func TestASecondCreatePaymentForTheSameOrderProducesNoSecondIntent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-6", idfixture.Buyer(11), idfixture.Store(7), 100)
	first := f.create(t, idfixture.Buyer(11), "O-6")
	second := f.create(t, idfixture.Buyer(11), "O-6")
	if first.ID != second.ID || f.fake.Intents() != 1 || f.count(t, "SELECT count(*) FROM payment.payments") != 1 {
		t.Fatalf("第二次建立：%+v / %+v，PaymentIntent %d 個", first, second, f.fake.Intents())
	}
	if second.Status != PaymentAwaitingPayment || second.ClientSecret == "" {
		t.Fatalf("第二次沒有重新取得 client_secret：%+v", second)
	}
	f.order("O-6b", idfixture.Buyer(11), idfixture.Store(7), 100)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.pay(context.Background(), idfixture.Buyer(11), "O-6b"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := len(f.fake.IntentFor("O-6b")); got != 1 || f.count(t, "SELECT count(*) FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'O-6b')") != 1 {
		t.Fatalf("並行建立：PaymentIntent %d 個", got)
	}
	f.noViolations(t)
}

func TestAnOrderTakenByAConcurrentPaymentIsAdoptedAfterOneRetryNotReportedAsAnError(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-6c", idfixture.Buyer(11), idfixture.Store(7), 100)
	for _, stmt := range []string{
		`CREATE FUNCTION payment.rival_gate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF (SELECT description FROM payment.payments WHERE id = NEW.payment_id) <> 'rival' THEN PERFORM pg_advisory_lock(7002); PERFORM pg_advisory_unlock(7002); END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER rival_gate BEFORE INSERT ON payment.payment_orders FOR EACH ROW EXECUTE FUNCTION payment.rival_gate()`,
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	gate, err := f.db.Pool().Acquire(ctx)
	must(t, err)
	defer gate.Release()
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_lock(7002)"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		p   Payment
		err error
	}
	done := make(chan result, 1)
	go func() {
		p, err := f.pay(ctx, idfixture.Buyer(11), "O-6c")
		done <- result{p, err}
	}()
	f.awaitAdvisoryWaiter(t)
	rival := ids.New[ids.PaymentID](uuid.NewV7)
	if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.payments (id, buyer_id, amount, provider, description, created_at, updated_at, currency) VALUES ($1, '00000000-0000-7000-800b-00000000000b', 100, $2, 'rival', now(), now(), 'TWD')`, rival, ChargeFakeName); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, created_at, currency) VALUES ($1, $2, 'O-6c', '00000000-0000-7000-800c-000000000007', 100, now(), 'TWD')`, uuid.NewV7(), rival); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_unlock(7002)"); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil {
		t.Fatalf("同時有人先建立了這張訂單的付款：%v", r.err)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.payments"); n != 1 || r.p.ID != rival {
		t.Fatalf("付款列 %d 筆，回傳 %+v", n, r.p)
	}
}

func TestCreatePaymentRefusesWhatTheOrderOrTheCallerDoesNotAllow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.unpayable("O-7", idfixture.Buyer(11))
	f.orders.put(PaymentOrder{OrderNo: "O-7z", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 0, Payable: true})
	f.order("O-7o", idfixture.Buyer(12), idfixture.Store(7), 100)
	for _, c := range []struct {
		buyer ids.BuyerID
		nos   []string
		kind  apperr.Kind
	}{{idfixture.Buyer(11), []string{"O-7"}, apperr.KindFailedPrecondition}, {idfixture.Buyer(11), []string{"O-7z"}, apperr.KindFailedPrecondition}, {idfixture.Buyer(11), []string{"O-7o"}, apperr.KindNotFound}, {idfixture.Buyer(11), nil, apperr.KindInvalidInput}, {ids.BuyerID{}, []string{"O-7"}, apperr.KindInvalidInput}} {
		if _, err := f.pay(ctx, c.buyer, c.nos...); apperr.KindOf(err) != c.kind {
			t.Fatalf("buyer=%s orders=%v：%v，預期 %v", c.buyer, c.nos, err, c.kind)
		}
	}
	if f.count(t, "SELECT count(*) FROM payment.payments") != 0 || f.fake.Intents() != 0 {
		t.Fatal("被拒絕的建立寫了列或呼叫了 provider")
	}
	f.order("O-7c", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.create(t, idfixture.Buyer(11), "O-7c")
	f.order("O-7c", idfixture.Buyer(11), idfixture.Store(7), 999)
	if _, err := f.pay(ctx, idfixture.Buyer(11), "O-7c"); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("訂單金額變動之後再次建立：%v", err)
	}
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.pay(ctx, idfixture.Buyer(11), "O-7c")
		return err
	})
	if err == nil {
		t.Fatal("在 transaction 內建立付款沒有被拒絕")
	}
	f.noViolations(t)
}

func TestGetPaymentReturnsTheSecretOnlyWhileAwaitingAndOnlyToTheOwner(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-8", idfixture.Buyer(11), idfixture.Store(7), 100)
	created := f.create(t, idfixture.Buyer(11), "O-8")
	got, err := f.module.GetPayment(ctx, idfixture.Buyer(11), "O-8")
	must(t, err)
	if got.Status != PaymentAwaitingPayment || got.ClientSecret == "" || got.ClientSecret != created.ClientSecret {
		t.Fatalf("重讀=%+v", got)
	}
	if _, err := f.module.GetPayment(ctx, idfixture.Buyer(12), "O-8"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("他人的付款：%v", err)
	}
	if _, err := f.module.GetPayment(ctx, idfixture.Buyer(11), "nope"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的付款：%v", err)
	}
	f.fake.FailGet(errors.New("sk_live_provider_detail"))
	_, err = f.module.GetPayment(uitext.WithLocale(ctx, uitext.EN), idfixture.Buyer(11), "O-8")
	var unavailable *apperr.Error
	if !errors.As(err, &unavailable) || unavailable.Kind() != apperr.KindUnavailable {
		t.Fatalf("provider 讀取失敗：%v", err)
	}
	if sentence, ok := unavailable.UserSentence(); !ok || sentence.Lang() != uitext.EN || sentence.String() != text.PaymentPaymentInfoUnavailable(uitext.EN).String() {
		t.Fatalf("使用者句 = %q（%s），%v", sentence, sentence.Lang(), ok)
	}
	must(t, f.fake.Settle(f.externalOf(t, "O-8"), PaymentStateProcessing, f.now))
	before := len(f.paymentIDs(t, kindChargeSync))
	ahead, err := f.module.GetPayment(ctx, idfixture.Buyer(11), "O-8")
	must(t, err)
	if ahead.ClientSecret != "" || len(f.paymentIDs(t, kindChargeSync)) != before+1 {
		t.Fatalf("provider 已往前：%+v，同步 job %d → %d", ahead, before, len(f.paymentIDs(t, kindChargeSync)))
	}
	f.noViolations(t)
}

func TestADuplicatePaymentEventIsRecordedOnceAndPublishesOnce(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-9", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-9")
	ext := f.externalOf(t, "O-9")
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	h := http.Header{}
	h.Set(ChargeFakeEventHeader, "evt_dup")
	must(t, f.module.ReceivePaymentEvent(ctx, h, []byte(ext)))
	must(t, f.module.ReceivePaymentEvent(ctx, h, []byte(ext)))
	if f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = 'evt_dup'") != 1 || f.jobs.count("inbox.dispatch") != 1 {
		t.Fatalf("inbox %d 列，派送 job %d 個", f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = 'evt_dup'"), f.jobs.count("inbox.dispatch"))
	}
	must(t, f.inbox.Dispatch(ctx, ChargeFakeName, "evt_dup"))
	if got := f.paymentIDs(t, kindChargeSync); len(got) != 1 || got[0] != p.ID {
		t.Fatalf("handler 排的同步 job=%v", got)
	}
	if f.processed(t, "evt_dup") {
		t.Fatal("handler 不該標記已處理，由涵蓋它的同步標記")
	}
	if again := f.sync(t, p.ID); again {
		t.Fatal("沒有新事件卻要求再跑一輪")
	}
	f.sync(t, p.ID)
	f.sync(t, p.ID)
	if f.changesTo(PaymentSucceeded) != 1 || f.statusOf(t, "O-9") != PaymentSucceeded || !f.processed(t, "evt_dup") {
		t.Fatalf("PaymentChanged(SUCCEEDED) %d 次，狀態=%s，已處理=%v", f.changesTo(PaymentSucceeded), f.statusOf(t, "O-9"), f.processed(t, "evt_dup"))
	}
	last := f.changes[len(f.changes)-1]
	if last.Previous != PaymentAwaitingPayment || len(last.Orders) != 1 || last.Orders[0].OrderNo != "O-9" || last.PaidAt == nil || !last.PaidAt.Equal(f.now) || !f.inTx[len(f.inTx)-1] {
		t.Fatalf("事件=%+v inTx=%v", last, f.inTx)
	}
	if f.text(t, "SELECT external_charge_id FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'O-9')") == "" {
		t.Fatal("入帳沒有記 charge")
	}
	f.noViolations(t)
}

func (f *chargeFixture) processed(t *testing.T, eventID string) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = $1 AND processed_at IS NOT NULL", eventID) == 1
}

func TestTheEventHandlerNeverTrustsTheEventContent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-10", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-10")
	ext := f.externalOf(t, "O-10")
	f.receive(t, "evt_forged", ext+"|succeeded")
	f.sync(t, p.ID)
	if f.statusOf(t, "O-10") != PaymentAwaitingPayment || f.changesTo(PaymentSucceeded) != 0 {
		t.Fatalf("偽造的事件改了狀態：%s", f.statusOf(t, "O-10"))
	}
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	f.receive(t, "evt_real", ext+"|succeeded")
	f.sync(t, p.ID)
	if f.statusOf(t, "O-10") != PaymentSucceeded || f.changesTo(PaymentSucceeded) != 1 {
		t.Fatalf("真的入帳沒有生效：%s", f.statusOf(t, "O-10"))
	}
}

func TestSucceededIsNeverOverwrittenAndALateSuccessBeatsACancel(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-11", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-11")
	ext := f.externalOf(t, "O-11")
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	must(t, f.fake.Settle(ext, PaymentStateCanceled, f.now))
	f.sync(t, p.ID)
	must(t, f.fake.FailAttempt(ext, "card_declined"))
	f.sync(t, p.ID)
	if f.statusOf(t, "O-11") != PaymentSucceeded || f.changesTo(PaymentSucceeded) != 1 || f.changesTo(PaymentCanceled) != 0 {
		t.Fatalf("入帳被覆蓋：%s，事件 %+v", f.statusOf(t, "O-11"), f.changes)
	}
	if !strings.Contains(f.logs.String(), "conflict") {
		t.Fatal("衝突沒有記警示")
	}
	f.order("O-11b", idfixture.Buyer(11), idfixture.Store(7), 100)
	q := f.create(t, idfixture.Buyer(11), "O-11b")
	ext2 := f.externalOf(t, "O-11b")
	must(t, f.fake.Settle(ext2, PaymentStateCanceled, f.now))
	f.sync(t, q.ID)
	must(t, f.fake.Settle(ext2, PaymentStateSucceeded, f.now))
	f.sync(t, q.ID)
	if f.statusOf(t, "O-11b") != PaymentSucceeded {
		t.Fatalf("取消之後入帳：%s", f.statusOf(t, "O-11b"))
	}
}

func TestAFailedAttemptKeepsTheSameIntentAndRecordsTheReason(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-12", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-12")
	ext := f.externalOf(t, "O-12")
	must(t, f.fake.Settle(ext, PaymentStateProcessing, f.now))
	f.sync(t, p.ID)
	must(t, f.fake.FailAttempt(ext, "card_declined"))
	f.sync(t, p.ID)
	if got := f.text(t, "SELECT last_error FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'O-12')"); got != "card_declined" || f.statusOf(t, "O-12") != PaymentAwaitingPayment {
		t.Fatalf("last_error=%q 狀態=%s", got, f.statusOf(t, "O-12"))
	}
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	if f.text(t, "SELECT last_error FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'O-12')") != "" || f.fake.Intents() != 1 {
		t.Fatal("成功之後 last_error 沒有清除")
	}
}

func TestASnapshotThatDisagreesWithTheRowIsNeverWritten(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-13", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-13")
	ext := f.externalOf(t, "O-13")
	before := len(f.changes)
	must(t, f.fake.SetAmount(ext, 5))
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	if _, err := f.module.SyncPayment(ctx, p.ID); !errors.Is(err, ErrChargePermanent) {
		t.Fatalf("金額不符：%v", err)
	}
	must(t, f.fake.SetAmount(ext, 100))
	must(t, f.fake.SetState(ext, PaymentStateUnknown))
	_, err := f.module.SyncPayment(ctx, p.ID)
	if err == nil || errors.Is(err, ErrChargePermanent) {
		t.Fatalf("不認得的狀態應回一般錯誤：%v", err)
	}
	if f.statusOf(t, "O-13") != PaymentAwaitingPayment || len(f.changes) != before {
		t.Fatalf("不一致的快照被寫入：%s", f.statusOf(t, "O-13"))
	}
}

func TestOtherPaymentEventsAreIgnoredRejectedOrRecordedWithoutAJob(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	h := http.Header{}
	h.Set(ChargeFakeEventHeader, "evt_ign")
	h.Set(ChargeFakeIgnoredEventHeader, "1")
	must(t, f.module.ReceivePaymentEvent(ctx, h, []byte("fake_pi_9")))
	if f.count(t, "SELECT count(*) FROM inbox.events") != 0 {
		t.Fatal("不處理的事件寫了 inbox")
	}
	if err := f.module.ReceivePaymentEvent(ctx, http.Header{}, []byte("fake_pi_9")); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("格式不合：%v", err)
	}
	f.receive(t, "evt_unknown", "fake_pi_999")
	if !f.processed(t, "evt_unknown") || len(f.paymentIDs(t, kindChargeSync)) != 0 {
		t.Fatal("對不到本地付款的事件沒有標記已處理，或排了 job")
	}
}

func TestSweepQueuesIdleCreatesStaleReadsAndOldUnprocessedEvents(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-14a", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("逾時"))
	pending := f.create(t, idfixture.Buyer(11), "O-14a")
	f.order("O-14b", idfixture.Buyer(11), idfixture.Store(7), 100)
	open := f.create(t, idfixture.Buyer(11), "O-14b")
	f.order("O-14c", idfixture.Buyer(11), idfixture.Store(7), 100)
	done := f.create(t, idfixture.Buyer(11), "O-14c")
	extDone := f.externalOf(t, "O-14c")
	must(t, f.fake.Settle(extDone, PaymentStateSucceeded, f.now))
	f.sync(t, done.ID)
	f.jobs.mu.Lock()
	f.jobs.args, f.jobs.opts = nil, nil
	f.jobs.mu.Unlock()
	h := http.Header{}
	h.Set(ChargeFakeEventHeader, "evt_late")
	must(t, f.module.ReceivePaymentEvent(ctx, h, []byte(extDone)))
	f.now = f.now.Add(40 * time.Minute)
	created, synced, err := f.module.SweepPayments(ctx)
	must(t, err)
	if created != 1 || synced != 2 {
		t.Fatalf("排入 補做 %d 同步 %d", created, synced)
	}
	if got := f.paymentIDs(t, kindChargeCreate); len(got) != 1 || got[0] != pending.ID {
		t.Fatalf("補做 job=%v", got)
	}
	syncs := f.paymentIDs(t, kindChargeSync)
	if len(syncs) != 2 || !containsID(syncs, open.ID) || !containsID(syncs, done.ID) {
		t.Fatalf("同步 job=%v", syncs)
	}
	f.noViolations(t)
}

func containsID[I comparable](list []I, id I) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

func TestAChargeProviderNamedLikeTheAccountProviderPanicsAtAssembly(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("同名的 provider 沒有讓組裝失敗")
		}
	}()
	setupChargeWith(t, func(f *paymenttest.ChargeFake) ChargePort { return sameNameAsAccount{f} })
}

type sameNameAsAccount struct{ *paymenttest.ChargeFake }

func (sameNameAsAccount) Name() string { return FakeName }

func TestPaymentCallsWithoutAChargeProviderAreFailedPrecondition(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if _, err := f.module.CreatePayment(ctx, idfixture.Buyer(1), []PaymentOrder{{OrderNo: "O", BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(7), Amount: 100, Currency: "TWD", Payable: true}}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("CreatePayment：%v", err)
	}
	if _, err := f.module.GetPayment(ctx, idfixture.Buyer(1), "O"); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("GetPayment：%v", err)
	}
	if err := f.module.ReceivePaymentEvent(ctx, http.Header{}, nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("ReceivePaymentEvent：%v", err)
	}
	if f.module.ChargeConfigured() {
		t.Fatal("沒有 provider 卻說已設定")
	}
}

func TestTheSchemaGuardsTheMovementAndRefundInvariants(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	p := f.paidPayment(t, "O-15", 100)
	exec := func(sql string, args ...any) error {
		_, err := f.db.Conn(ctx).Exec(ctx, sql, args...)
		return err
	}
	insertTransfer := func(status string, amount int64) error {
		return exec(`INSERT INTO payment.movements (id, payment_order_id, kind, amount, destination_account_id, status, failure_reason, external_id, send_count, called_at, created_at, updated_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), 'TRANSFER', $4, 'acct_1', $3::text, CASE WHEN $3::text = 'FAILED' THEN 'THROTTLED' END,
  CASE WHEN $3::text = 'SUCCEEDED' THEN 'tr_' || $1::uuid::text END, CASE WHEN $3::text = 'CALLING' THEN 0 ELSE 1 END, CASE WHEN $3::text = 'CALLING' THEN NULL ELSE now() END, now(), now(), 'TWD')`, uuid.NewV7(), p.ID, status, amount)
	}
	must(t, insertTransfer("FAILED", 100))
	must(t, insertTransfer("CALLING", 100))
	if err := insertTransfer("CALLING", 50); err == nil {
		t.Fatal("同一張訂單有兩筆未定的移動")
	}
	if err := insertTransfer("FAILED", 100); err != nil {
		t.Fatalf("失敗的移動不該佔未定名額：%v", err)
	}
	must(t, insertTransfer("SUCCEEDED", 100))
	if err := insertTransfer("SUCCEEDED", 0); err == nil {
		t.Fatal("金額不是正數")
	}
	if err := exec(`INSERT INTO payment.movements (id, payment_order_id, kind, amount, status, send_count, created_at, updated_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), 'REVERSAL', 10, 'CALLING', 0, now(), now(), 'TWD')`, uuid.NewV7(), p.ID); err == nil {
		t.Fatal("收回沒有指定目標轉帳")
	}
	if err := exec(`INSERT INTO payment.movements (id, payment_order_id, kind, amount, status, send_count, created_at, updated_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), 'TRANSFER', 10, 'CALLING', 0, now(), now(), 'TWD')`, uuid.NewV7(), p.ID); err == nil {
		t.Fatal("轉帳沒有目的帳戶")
	}
	if err := exec("UPDATE payment.movements SET retry_approved_at = now() WHERE status = 'SUCCEEDED'"); err == nil {
		t.Fatal("只有被拒絕的列可以核准重試")
	}
	if err := exec("UPDATE payment.movements SET provider_error_code = 'x' WHERE status = 'SUCCEEDED'"); err == nil {
		t.Fatal("成功的列有錯誤碼")
	}
	if err := exec("UPDATE payment.movements SET send_count = 0 WHERE status = 'SUCCEEDED'"); err == nil {
		t.Fatal("送過的列的送出次數與呼叫時間不一致")
	}
	insertRefund := func(key, status string) error {
		return exec(`INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, status, created_at, updated_at, status_changed_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), $3, 50, $4::text, now(), now(), now(), 'TWD')`, uuid.NewV7(), p.ID, key, status)
	}
	must(t, insertRefund("k1", "PENDING"))
	if err := insertRefund("k1", "PENDING"); err == nil {
		t.Fatal("同一把退款冪等鍵寫了兩列")
	}
	if err := insertRefund("k8", "REVERSING"); err == nil {
		t.Fatal("退款狀態不再有 REVERSING")
	}
	if err := insertRefund("k9", "FAILED"); err == nil {
		t.Fatal("退款狀態不再有 FAILED")
	}
	f.order("O-15u", idfixture.Buyer(11), idfixture.Store(7), 100)
	unpaid := f.create(t, idfixture.Buyer(11), "O-15u")
	if err := exec("UPDATE payment.payments SET status = 'SUCCEEDED' WHERE id = $1", unpaid.ID); err == nil {
		t.Fatal("入帳的付款沒有 charge 與入帳時間")
	}
	if err := exec("UPDATE payment.payment_orders SET settle_blocked_reason = 'FACTS_PENDING', settle_blocked_at = now() WHERE payment_id = $1", p.ID); err == nil {
		t.Fatal("還沒放行的訂單有卡住的原因")
	}
	if err := exec("UPDATE payment.payment_orders SET settle_blocked_reason = 'nonsense', settle_blocked_at = now(), released_at = now() WHERE payment_id = $1", p.ID); err == nil {
		t.Fatal("不認得的卡住原因")
	}
	if err := exec("UPDATE payment.payment_orders SET settle_blocked_reason = 'FACTS_PENDING', released_at = now() WHERE payment_id = $1", p.ID); err == nil {
		t.Fatal("卡住的原因沒有開始時間")
	}
	if err := exec("UPDATE payment.payment_orders SET settle_retry_at = now(), released_at = now() WHERE payment_id = $1", p.ID); err == nil {
		t.Fatal("沒有原因卻有延後重送的時間")
	}
	if err := exec("UPDATE payment.payment_orders SET settle_blocked_reason = 'FACTS_PENDING', settle_blocked_at = now(), settle_retry_at = now(), released_at = now() WHERE payment_id = $1", p.ID); err == nil {
		t.Fatal("等事實的原因有延後重送的時間")
	}
	must(t, exec("UPDATE payment.payment_orders SET settle_blocked_reason = 'PLATFORM_BALANCE', settle_blocked_at = now(), settle_retry_at = now(), released_at = now() WHERE payment_id = $1", p.ID))
}

func TestTheSchemaStoresTheExternalIDOfEveryStateThatHasOne(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	p := f.paidPayment(t, "O-F1", 100)
	exec := func(sql string, args ...any) error {
		_, err := f.db.Conn(ctx).Exec(ctx, sql, args...)
		return err
	}
	ptr := func(s string) *string { return &s }
	for _, key := range []string{"r1", "r2"} {
		must(t, exec(`INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, status, created_at, updated_at, status_changed_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), $3, 50, 'PENDING', now(), now(), now(), 'TWD')`, uuid.NewV7(), p.ID, key))
	}
	insertAttempt := func(key string, external, state, reason *string, calledAt, closed bool) error {
		return exec(`INSERT INTO payment.refund_attempts (id, refund_id, external_refund_id, state, failure_reason, called_at, closed_at, created_at)
VALUES ($1, (SELECT id FROM payment.refunds WHERE request_key = $2), $3::text, $4::text, $5::text, CASE WHEN $6::bool THEN now() END, CASE WHEN $7::bool THEN now() END, now())`, uuid.NewV7(), key, external, state, reason, calledAt, closed)
	}
	if err := insertAttempt("r1", ptr("re_a1"), nil, nil, false, true); err == nil {
		t.Fatal("退款嘗試有外部 ID 卻沒有呼叫時刻")
	}
	if err := insertAttempt("r1", nil, ptr("REFUNDING"), nil, true, true); err == nil {
		t.Fatal("退款嘗試有結果卻沒有外部 ID")
	}
	if err := insertAttempt("r1", ptr("re_a2"), ptr("NONSENSE"), nil, true, true); err == nil {
		t.Fatal("退款嘗試的結果不在允許的值裡")
	}
	if err := insertAttempt("r1", nil, ptr("FAILED"), nil, true, true); err == nil {
		t.Fatal("失敗的嘗試沒有原因")
	}
	if err := insertAttempt("r1", nil, nil, ptr("x"), true, true); err == nil {
		t.Fatal("沒有結果的嘗試卻有原因")
	}
	if err := insertAttempt("r1", nil, ptr("FAILED"), ptr("x"), true, false); err == nil {
		t.Fatal("終局的嘗試沒有關閉")
	}
	must(t, insertAttempt("r1", ptr("re_a3"), ptr("REFUNDING"), nil, true, false))
	if err := insertAttempt("r1", nil, nil, nil, false, false); err == nil {
		t.Fatal("同一筆退款有兩個開著的嘗試")
	}
	if err := insertAttempt("r2", ptr("re_a3"), ptr("REFUNDING"), nil, true, true); err == nil {
		t.Fatal("同一個外部退款 ID 寫了兩列嘗試")
	}
	if f.count(t, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'payment' AND table_name = 'payment_attempts' AND column_name = 'idempotency_key'") != 0 {
		t.Fatal("付款嘗試的鍵就是列 ID，不另開鍵欄")
	}
	insertMovement := func(status string, ext *string) error {
		return exec(`INSERT INTO payment.movements (id, payment_order_id, kind, amount, destination_account_id, status, external_id, failure_reason, send_count, called_at, created_at, updated_at, currency)
VALUES ($1, (SELECT id FROM payment.payment_orders WHERE payment_id = $2), 'TRANSFER', 100, 'acct_1', $3::text, $4::text, CASE WHEN $3::text = 'FAILED' THEN 'THROTTLED' END, 1, now(), now(), now(), 'TWD')`, uuid.NewV7(), p.ID, status, ext)
	}
	if err := insertMovement("FAILED", ptr("tr_f")); err == nil {
		t.Fatal("失敗的移動有外部 ID")
	}
	if err := insertMovement("SUCCEEDED", nil); err == nil {
		t.Fatal("移動成功卻沒有外部 ID")
	}
	must(t, insertMovement("SUCCEEDED", ptr("tr_s")))
}

func TestASnapshotThatKeepsTheSucceededRowStillMarksItsEventsProcessed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-F3", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-F3")
	ext := f.externalOf(t, "O-F3")
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	must(t, f.fake.SetState(ext, PaymentStateAwaitingPayment))
	f.receive(t, "evt_keep", ext)
	if again := f.sync(t, p.ID); again {
		t.Fatal("已判斷過的快照之後仍要求再跑一輪（job 會一直 snooze）")
	}
	if !f.processed(t, "evt_keep") || f.statusOf(t, "O-F3") != PaymentSucceeded {
		t.Fatalf("事件已處理=%v，狀態=%s", f.processed(t, "evt_keep"), f.statusOf(t, "O-F3"))
	}
}

func TestTheCatchUpJobIsScheduledAfterTheInRequestCallTimeout(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-F4a", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errors.New("逾時"))
	f.create(t, idfixture.Buyer(11), "O-F4a")
	got := f.jobs.scheduledAt(kindChargeCreate)
	if len(got) != 1 || !got[0].After(f.now.Add(10*time.Second)) {
		t.Fatalf("補做 job 的 ScheduledAt=%v，現在=%v", got, f.now)
	}
	f.jobs.mu.Lock()
	f.jobs.args, f.jobs.opts = nil, nil
	f.jobs.mu.Unlock()
	f.now = f.now.Add(15 * time.Minute)
	if created, _, err := f.module.SweepPayments(context.Background()); err != nil || created != 1 {
		t.Fatalf("掃描：%d %v", created, err)
	}
	if got := f.jobs.scheduledAt(kindChargeCreate); len(got) != 1 || !got[0].IsZero() {
		t.Fatalf("掃描排的補做應立刻執行：%v", got)
	}
}

func TestACatchUpJobThatWritesFirstStillLetsTheRequestReturnTheSecret(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("O-F4b", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.OnCreate = func() {
		ids := f.paymentIDs(t, kindChargeCreate)
		if len(ids) != 1 {
			t.Errorf("補做 job=%v", ids)
			return
		}
		f.now = f.now.Add(time.Second)
		must(t, f.module.CreatePaymentIntent(ctx, ids[0], false))
	}
	p := f.create(t, idfixture.Buyer(11), "O-F4b")
	if p.Status != PaymentAwaitingPayment || p.ClientSecret == "" || f.fake.Intents() != 1 {
		t.Fatalf("付款=%+v，PaymentIntent %d 個", p, f.fake.Intents())
	}
	f.noViolations(t)
}

func TestACanceledPaymentOfAStillPayableOrderGetsANewIntentOnTheSameRow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-F5", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-F5")
	oldExt, oldKey := f.externalOf(t, "O-F5"), f.keyOf(t, "O-F5")
	must(t, f.fake.Settle(oldExt, PaymentStateCanceled, f.now))
	f.sync(t, p.ID)
	if f.statusOf(t, "O-F5") != PaymentCanceled {
		t.Fatalf("狀態=%s", f.statusOf(t, "O-F5"))
	}
	again := f.create(t, idfixture.Buyer(11), "O-F5")
	newExt := f.externalOf(t, "O-F5")
	if again.ID != p.ID || again.Status != PaymentAwaitingPayment || again.ClientSecret == "" || newExt == "" || newExt == oldExt || f.keyOf(t, "O-F5") == oldKey {
		t.Fatalf("重設=%+v，外部 ID %s → %s", again, oldExt, newExt)
	}
	if f.count(t, "SELECT count(*) FROM payment.payments") != 1 || f.fake.Intents() != 2 || f.count(t, "SELECT count(*) FROM payment.payments WHERE external_payment_id = $1", oldExt) != 0 {
		t.Fatalf("一張訂單一列：%d 列，PaymentIntent %d 個", f.count(t, "SELECT count(*) FROM payment.payments"), f.fake.Intents())
	}
	if f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 2 || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NOT NULL AND id::text = $2 AND external_payment_id = $3", p.ID, oldKey, oldExt) != 1 {
		t.Fatal("重設要關閉舊嘗試（保留舊鍵與舊外部 ID）、另寫一列")
	}
	if keys := f.fake.CreateKeys(); len(keys) != 2 || keys[0] != oldKey || keys[1] != f.keyOf(t, "O-F5") {
		t.Fatalf("重設後的呼叫沒有用新嘗試的鍵：%v", keys)
	}
	f.unpayable("O-F5", idfixture.Buyer(11))
	must(t, f.fake.Settle(newExt, PaymentStateCanceled, f.now))
	f.sync(t, p.ID)
	if _, err := f.pay(context.Background(), idfixture.Buyer(11), "O-F5"); apperr.KindOf(err) != apperr.KindFailedPrecondition || f.statusOf(t, "O-F5") != PaymentCanceled {
		t.Fatalf("訂單不可付時不能重設：%v %s", err, f.statusOf(t, "O-F5"))
	}
}

func TestAnAnomalyMarksItsEventsProcessedAndLeavesTheRowAlone(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("O-F7", idfixture.Buyer(11), idfixture.Store(7), 100)
	p := f.create(t, idfixture.Buyer(11), "O-F7")
	ext := f.externalOf(t, "O-F7")
	f.receive(t, "evt_anom", ext)
	must(t, f.fake.SetAmount(ext, 5))
	if _, err := f.module.SyncPayment(context.Background(), p.ID); !errors.Is(err, ErrChargePermanent) {
		t.Fatalf("金額不符：%v", err)
	}
	if !f.processed(t, "evt_anom") || f.statusOf(t, "O-F7") != PaymentAwaitingPayment || !strings.Contains(f.logs.String(), "payment.sync_snapshot_inconsistent") {
		t.Fatalf("事件已處理=%v 狀態=%s", f.processed(t, "evt_anom"), f.statusOf(t, "O-F7"))
	}
}

func TestThePaymentDescriptionIsStoredAndSentUnchangedOnReplay(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.orders.put(PaymentOrder{OrderNo: "O-F8", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 100, Payable: true, Description: "  藍色 T 恤  "})
	f.fake.FailCreate(errors.New("逾時"))
	p := f.create(t, idfixture.Buyer(11), "O-F8")
	f.orders.put(PaymentOrder{OrderNo: "O-F8", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 100, Payable: true, Description: "改名了"})
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if got := f.fake.CreateDescriptions(); len(got) != 2 || got[0] != "藍色 T 恤" || got[1] != "藍色 T 恤" {
		t.Fatalf("送出的說明=%q", got)
	}
	f.orders.put(PaymentOrder{OrderNo: "O-F8b", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 100, Payable: true})
	f.create(t, idfixture.Buyer(11), "O-F8b")
	f.orders.put(PaymentOrder{OrderNo: "O-F8c", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(7), Amount: 100, Payable: true, Description: strings.Repeat("長", 300)})
	f.create(t, idfixture.Buyer(11), "O-F8c")
	got := f.fake.CreateDescriptions()
	if len(got) != 4 || got[2] != "O-F8b" || len([]rune(got[3])) != 200 {
		t.Fatalf("送出的說明=%q", got)
	}
}

func TestThePaymentsTableRefusesACurrencyOutsideThePlatformTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupCharge(t)
	for _, currency := range []string{"USD", "XXX"} {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.payments (id, buyer_id, amount, provider, description, created_at, updated_at, currency) VALUES ($1, '00000000-0000-7000-800b-00000000000b', 100, $2, 'off-table', now(), now(), $3)`, uuid.NewV7(), ChargeFakeName, currency)
		if err == nil || !strings.Contains(err.Error(), "payments_currency_check") {
			t.Fatalf("currency %s: err = %v, want payments_currency_check violation", currency, err)
		}
	}
}
