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
)

var errLost = errors.New("回應逾時")

func (f *chargeFixture) admin() AdminActor {
	return AdminActor{AdminID: 5, Action: "/hawkr.admin.v1alpha1.PaymentAdminService/ResolveAnomaly"}
}

func (f *chargeFixture) auditCount(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM adminaudit.records")
}

func (f *chargeFixture) pastResendWindow() { f.now = f.now.Add(PaymentResendWindow + time.Minute) }

func TestAnUnknownCreateFoundByLookupCreatesNoSecondIntent(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.order("C-10", 11, 7, 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, 11, "C-10")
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
	f.order("C-11", 11, 7, 100)
	f.fake.FailCreate(fmt.Errorf("%w：429", ErrChargeRetryableRefusal))
	p := f.create(t, 11, "C-11")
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
	f.order("C-12", 11, 7, 100)
	f.fake.FailCreate(errLost)
	p := f.create(t, 11, "C-12")
	f.pastResendWindow()
	boom := errors.New("查回逾時")
	for i := 0; i < PaymentLookupFailureLimit; i++ {
		f.fake.FailLookup(boom)
		_ = f.module.CreatePaymentIntent(ctx, p.ID, false)
	}
	if f.statusOf(t, "C-12") != PaymentAnomaly || !strings.Contains(f.logs.String(), "付款進 ANOMALY") {
		t.Fatalf("狀態=%s，log %s", f.statusOf(t, "C-12"), f.logs.String())
	}
	key := f.keyOf(t, "C-12")
	calls, _, _ := f.fake.Calls()
	again := f.create(t, 11, "C-12")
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
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, p.ID, AnomalyFailed, ResolutionProviderNotExecuted, "核對 provider 之後確認沒有執行", ""))
	if f.statusOf(t, "C-12") != PaymentCreateFailed || f.auditCount(t) != 1 {
		t.Fatalf("失敗結案：%s", f.statusOf(t, "C-12"))
	}

	f.order("C-13", 11, 7, 100)
	f.fake.FailCreateAfterCreate(errLost)
	q := f.create(t, 11, "C-13")
	must(t, f.fake.SetAmount(f.fake.IntentFor("C-13")[0], 1))
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, q.ID, false))
	if f.statusOf(t, "C-13") != PaymentAnomaly || !strings.HasPrefix(f.text(t, "SELECT failure_reason FROM payment.payments WHERE id = (SELECT payment_id FROM payment.payment_orders WHERE order_no = 'C-13')"), "reply_mismatch") || f.externalOf(t, "C-13") != "" {
		t.Fatalf("金額不符：%s", f.statusOf(t, "C-13"))
	}
	evidence := f.fake.IntentFor("C-13")[0]
	must(t, f.fake.SetAmount(evidence, 100))
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, q.ID, AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", evidence))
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
		"movement": func(ctx context.Context) error { return f.module.SendMovement(ctx, uuid.NewV7(), false) },
		"create":   func(ctx context.Context) error { return f.module.CreatePaymentIntent(ctx, uuid.NewV7(), false) },
		"sync": func(ctx context.Context) error {
			_, err := f.module.SyncPayment(ctx, uuid.NewV7())
			return err
		},
		"cancel": func(ctx context.Context) error { return f.module.CancelPaymentAttempt(ctx, uuid.NewV7()) },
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
