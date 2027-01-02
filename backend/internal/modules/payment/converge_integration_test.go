//go:build integration

package payment_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var errLost = errors.New("回應逾時")

func (f *chargeFixture) admin() AdminActor {
	return AdminActor{AdminID: idfixture.Admin(5), Action: "/hawkr.admin.v1.PaymentAdminService/ResolveAnomaly"}
}

func (f *chargeFixture) auditCount(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM adminaudit.records")
}

func (f *chargeFixture) pastResendWindow() { f.now = f.now.Add(PaymentResendWindow + time.Minute) }

func TestAnUnknownCreateFoundByLookupCreatesNoSecondIntent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("C-10", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "C-10")
	if p.Status != PaymentCreating {
		t.Fatalf("回應遺失應回 pending：%+v", p)
	}
	key := f.keyOf(t, "C-10")
	calls, _, _ := f.fake.Calls()
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if after, _, _ := f.fake.Calls(); f.statusOf(t, "C-10") != PaymentAwaitingPayment || f.fake.Intents() != 1 || after != calls || f.keyOf(t, "C-10") != key || f.externalOf(t, "C-10") != f.fake.IntentFor("C-10")[0] {
		t.Fatalf("查回沒有收下：%s，PaymentIntent %d 個，呼叫 %d → %d", f.statusOf(t, "C-10"), f.fake.Intents(), calls, after)
	}
	f.noViolations(t)
}

func TestARetryableRefusalOfTheCreateRotatesTheKeyAndTheAttemptAndIsNeverCounted(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("C-11", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(fmt.Errorf("%w：balance_insufficient", ErrChargeRetryableRefusal))
	p := f.create(t, idfixture.Buyer(11), "C-11")
	refusedKey := f.fake.CreateKeys()[0]
	if f.keyOf(t, "C-11") == refusedKey {
		t.Fatal("可重試拒絕之後列上還是被拒絕的那把鍵")
	}
	f.now = f.now.Add(40 * time.Hour)
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if keys := f.fake.CreateKeys(); len(keys) != 2 || keys[1] == refusedKey || f.statusOf(t, "C-11") != PaymentAwaitingPayment || f.fake.LookupCalls() != 0 || f.fake.Intents() != 1 {
		t.Fatalf("狀態=%s，查回 %d 次", f.statusOf(t, "C-11"), f.fake.LookupCalls())
	}
	if f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 2 || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NOT NULL", p.ID) != 1 {
		t.Fatal("舊嘗試應記為被取代、新嘗試另寫一列")
	}
}

func TestACreateAnomalyHoldsTheOrderAndIsResolvedByAnAdmin(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("C-12", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "C-12")
	f.pastResendWindow()
	boom := errors.New("查回逾時")
	for i := 0; i < PaymentLookupFailureLimit; i++ {
		f.fake.FailLookup(boom)
		_ = f.module.CreatePaymentIntent(ctx, p.ID, false)
	}
	if f.statusOf(t, "C-12") != PaymentAnomaly || !strings.Contains(f.logs.String(), "payment.anomaly") {
		t.Fatalf("狀態=%s，log %s", f.statusOf(t, "C-12"), f.logs.String())
	}
	key := f.keyOf(t, "C-12")
	calls, _, _ := f.fake.Calls()
	again := f.create(t, idfixture.Buyer(11), "C-12")
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if after, _, _ := f.fake.Calls(); again.Status != PaymentAnomaly || f.keyOf(t, "C-12") != key || after != calls {
		t.Fatalf("ANOMALY 沒有佔住：%+v，呼叫 %d → %d", again, calls, after)
	}
	f.jobs.mu.Lock()
	f.jobs.args, f.jobs.opts = nil, nil
	f.jobs.mu.Unlock()
	f.now = f.now.Add(72 * time.Hour)
	_, _, err := f.module.SweepPayments(ctx)
	must(t, err)
	if len(f.paymentIDs(t, kindChargeCreate)) != 0 {
		t.Fatal("ANOMALY 的付款被補掃重排")
	}
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, p.ID.UUID(), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if f.statusOf(t, "C-12") != PaymentCreateFailed || f.auditCount(t) != 1 {
		t.Fatalf("失敗結案：%s", f.statusOf(t, "C-12"))
	}

	f.order("C-13", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	q := f.create(t, idfixture.Buyer(11), "C-13")
	must(t, f.fake.SetAmount(f.fake.IntentFor("C-13")[0], 1))
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, q.ID, false))
	if f.statusOf(t, "C-13") != PaymentAnomaly || !strings.HasPrefix(f.text(t, "SELECT failure_reason FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'C-13')"), "reply_mismatch") || f.externalOf(t, "C-13") != "" {
		t.Fatalf("金額不符：%s", f.statusOf(t, "C-13"))
	}
	evidence := f.fake.IntentFor("C-13")[0]
	must(t, f.fake.SetAmount(evidence, 100))
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, q.ID.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", evidence))
	if f.statusOf(t, "C-13") != PaymentAwaitingPayment || f.externalOf(t, "C-13") != evidence || !containsID(f.paymentIDs(t, kindChargeSync), q.ID) {
		t.Fatalf("成功結案：%s", f.statusOf(t, "C-13"))
	}
	must(t, f.fake.Settle(evidence, PaymentStateSucceeded, f.now))
	f.sync(t, q.ID)
	if f.statusOf(t, "C-13") != PaymentSucceeded || f.auditCount(t) != 2 {
		t.Fatalf("同步之後：%s，稽核 %d 筆", f.statusOf(t, "C-13"), f.auditCount(t))
	}
}

func TestProviderCallingJobMethodsRefuseToRunInsideATransaction(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	for name, call := range map[string]func(context.Context) error{
		"movement": func(ctx context.Context) error {
			return f.module.SendMovement(ctx, ids.New[ids.MovementID](uuid.NewV7), false)
		},
		"create": func(ctx context.Context) error {
			return f.module.CreatePaymentIntent(ctx, ids.New[ids.PaymentID](uuid.NewV7), false)
		},
		"sync": func(ctx context.Context) error {
			_, err := f.module.SyncPayment(ctx, ids.New[ids.PaymentID](uuid.NewV7))
			return err
		},
		"cancel": func(ctx context.Context) error {
			return f.module.CancelPaymentAttempt(ctx, ids.New[ids.PaymentAttemptID](uuid.NewV7))
		},
		"sweep": func(ctx context.Context) error {
			_, _, err := f.module.SweepPayments(ctx)
			return err
		},
		"resolve": func(ctx context.Context) error {
			return f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, uuid.NewV7(), AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", "")
		},
	} {
		err := f.db.InTx(ctx, func(ctx context.Context) error { return call(ctx) })
		if err == nil || !strings.Contains(err.Error(), "transaction 內呼叫") {
			t.Fatalf("%s 在 transaction 內沒有被擋下：%v", name, err)
		}
	}
	f.noViolations(t)
}

func TestSweepQueriesHavePartialIndexes(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	for name, want := range map[string]string{"movements_calling": "CALLING"} {
		def := f.text(t, "SELECT indexdef FROM pg_indexes WHERE schemaname = 'payment' AND indexname = $1", name)
		if !strings.Contains(def, "updated_at") || !strings.Contains(def, "'"+want+"'") {
			t.Errorf("%s：%q", name, def)
		}
	}
}

func TestAThrottledCreateKeepsTheKeyAndTheAttemptAndIsRetriedWithThem(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("C-13", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errThrottled)
	p := f.create(t, idfixture.Buyer(11), "C-13")
	key := f.keyOf(t, "C-13")
	if p.Status != PaymentCreating || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 1 {
		t.Fatalf("被限流之後：%+v", p)
	}
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	if keys := f.fake.CreateKeys(); len(keys) != 2 || keys[0] != key || keys[1] != key || f.keyOf(t, "C-13") != key || f.statusOf(t, "C-13") != PaymentAwaitingPayment || f.fake.Intents() != 1 {
		t.Fatalf("限流之後用同一把鍵重試：%v，狀態=%s", f.fake.CreateKeys(), f.statusOf(t, "C-13"))
	}
	if f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 1 {
		t.Fatal("被限流不應寫新的嘗試")
	}
}

func TestARepeatedlyThrottledFirstCreateKeepsItsCallTimeAndKeyAndIsNeverLookedUpOrFailed(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("C-15", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errThrottled)
	p := f.create(t, idfixture.Buyer(11), "C-15")
	key := f.keyOf(t, "C-15")
	calledSQL := "SELECT coalesce(called_at::text, '') FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NULL"
	called := f.text(t, calledSQL, p.ID)
	if called == "" {
		t.Fatal("第一次呼叫被限流之後 called_at 仍要保留")
	}
	for range 2 {
		f.now = f.now.Add(time.Hour)
		f.fake.FailCreate(errThrottled)
		if err := f.module.CreatePaymentIntent(ctx, p.ID, false); !errors.Is(err, ErrChargeThrottled) {
			t.Fatalf("持續限流：%v", err)
		}
		if f.statusOf(t, "C-15") != PaymentCreating || f.keyOf(t, "C-15") != key || f.fake.LookupCalls() != 0 || f.text(t, calledSQL, p.ID) != called {
			t.Fatalf("持續限流之後：%s，查回 %d 次，called_at=%q", f.statusOf(t, "C-15"), f.fake.LookupCalls(), f.text(t, calledSQL, p.ID))
		}
		if !strings.Contains(f.logs.String(), "payment.intent_throttled") {
			t.Fatalf("限流沒有寫出限流 WARN log：%s", f.logs.String())
		}
	}
	f.now = f.now.Add(time.Hour)
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	keys := f.fake.CreateKeys()
	if f.statusOf(t, "C-15") != PaymentAwaitingPayment || f.fake.Intents() != 1 || f.fake.LookupCalls() != 0 || len(keys) != 4 || keys[0] != key || keys[3] != key || f.text(t, calledSQL, p.ID) != called {
		t.Fatalf("限流結束之後：%s，PaymentIntent %d 個，鍵 %v", f.statusOf(t, "C-15"), f.fake.Intents(), keys)
	}
}

func TestAThrottledFirstCreatePastTheResendWindowIsLookedUpAndNotFailedBeforeTheNotFoundWait(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("C-17", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errThrottled)
	p := f.create(t, idfixture.Buyer(11), "C-17")
	key := f.keyOf(t, "C-17")
	f.pastResendWindow()
	f.fake.FailCreate(errThrottled)
	if err := f.module.CreatePaymentIntent(ctx, p.ID, false); err == nil {
		t.Fatal("查無但還沒滿等待時間應回錯誤")
	}
	if f.statusOf(t, "C-17") != PaymentCreating || f.keyOf(t, "C-17") != key || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 1 || len(f.fake.CreateKeys()) != 1 {
		t.Fatalf("過視窗之後：%s，呼叫 %d 次", f.statusOf(t, "C-17"), len(f.fake.CreateKeys()))
	}
}

func TestAThrottledResendOfAnUnknownCreateKeepsItsCallTimeAndIsLookedUpAfterTheWindow(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("C-16", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "C-16")
	called := f.text(t, "SELECT called_at::text FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NULL", p.ID)
	f.fake.FailCreate(errThrottled)
	if err := f.module.CreatePaymentIntent(ctx, p.ID, false); !errors.Is(err, ErrChargeThrottled) {
		t.Fatalf("重送被限流：%v", err)
	}
	if f.text(t, "SELECT called_at::text FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NULL", p.ID) != called {
		t.Fatal("重送被限流不應動第一次呼叫的時刻")
	}
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if f.statusOf(t, "C-16") != PaymentAwaitingPayment || f.fake.Intents() != 1 || f.fake.LookupCalls() != 1 {
		t.Fatalf("過視窗之後：%s，PaymentIntent %d 個，查回 %d 次", f.statusOf(t, "C-16"), f.fake.Intents(), f.fake.LookupCalls())
	}
}

func TestALostCreateAfterACachedRefusalIsLookedUpWithTheCurrentAttemptKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("C-14", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreate(errCachedRefusal)
	p := f.create(t, idfixture.Buyer(11), "C-14")
	f.fake.FailCreateAfterCreate(errLost)
	_ = f.module.CreatePaymentIntent(context.Background(), p.ID, false)
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(context.Background(), p.ID, false))
	keys := f.fake.CreateKeys()
	if len(keys) != 2 || keys[0] == keys[1] || f.statusOf(t, "C-14") != PaymentAwaitingPayment || f.fake.Intents() != 1 || f.fake.LookupCalls() != 1 || f.keyOf(t, "C-14") != keys[1] {
		t.Fatalf("鍵 %v，狀態=%s，PaymentIntent %d 個，查回 %d 次", keys, f.statusOf(t, "C-14"), f.fake.Intents(), f.fake.LookupCalls())
	}
	if f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1 AND superseded_at IS NOT NULL AND id::text = $2", p.ID, keys[0]) != 1 {
		t.Fatal("被快取的拒絕要關閉舊嘗試")
	}
}
