//go:build integration

package payment_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var errCachedRefusal = fmt.Errorf("%w：balance_insufficient", ErrChargeRetryableRefusal)

func TestARetryableRefusalOnAResendOfAnUnknownCreateKeepsTheKey(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("R1-C", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "R1-C")
	key := f.keyOf(t, "R1-C")
	f.fake.FailCreate(errCachedRefusal)
	if err := f.module.CreatePaymentIntent(ctx, p.ID, false); !errors.Is(err, ErrChargeRetryableRefusal) {
		t.Fatalf("重送被拒絕：%v", err)
	}
	if f.keyOf(t, "R1-C") != key || f.count(t, "SELECT count(*) FROM payment.payment_attempts WHERE payment_id = $1", p.ID) != 1 {
		t.Fatal("重送被可重試拒絕之後換了鍵或寫了新嘗試")
	}
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if f.statusOf(t, "R1-C") != PaymentAwaitingPayment || f.fake.Intents() != 1 || f.keyOf(t, "R1-C") != key {
		t.Fatalf("查回之後：%s，PaymentIntent %d 個", f.statusOf(t, "R1-C"), f.fake.Intents())
	}
}

func TestResolvingAPaymentAnomalyAsSucceededRequiresTheProviderToConfirmTheEvidence(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("R3-P", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "R3-P")
	own := f.fake.IntentFor("R3-P")[0]
	must(t, f.fake.SetAmount(own, 1))
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if f.statusOf(t, "R3-P") != PaymentAnomaly {
		t.Fatalf("狀態=%s", f.statusOf(t, "R3-P"))
	}
	f.order("R3-other", idfixture.Buyer(12), idfixture.Store(7), 100)
	f.create(t, idfixture.Buyer(12), "R3-other")
	other := f.fake.IntentFor("R3-other")[0]
	must(t, f.fake.SetAmount(own, 100))
	if err := f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, p.ID.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", other); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("別張訂單的 PaymentIntent：%v", err)
	}
	must(t, f.fake.SetAmount(own, 1))
	if err := f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, p.ID.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", own); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("金額不符：%v", err)
	}
	if f.statusOf(t, "R3-P") != PaymentAnomaly || f.externalOf(t, "R3-P") != "" || f.auditCount(t) != 0 {
		t.Fatalf("被擋下的結案改動了列：%s", f.statusOf(t, "R3-P"))
	}
	must(t, f.fake.SetAmount(own, 100))
	must(t, f.module.ResolveAnomaly(ctx, f.admin(), AnomalyPayment, p.ID.UUID(), AnomalySucceeded, ResolutionProviderExecutedNotRecorded, "核對 provider 之後確認已執行", own))
	if f.externalOf(t, "R3-P") != own || f.auditCount(t) != 1 {
		t.Fatalf("相符之後：%s", f.externalOf(t, "R3-P"))
	}
}

func TestAnAnomalousPaymentThatReceivesASnapshotWithAnExternalIDLogsAnError(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.order("R4", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.fake.FailCreateAfterCreate(errLost)
	p := f.create(t, idfixture.Buyer(11), "R4")
	ext := f.fake.IntentFor("R4")[0]
	must(t, f.fake.SetAmount(ext, 1))
	f.pastResendWindow()
	must(t, f.module.CreatePaymentIntent(ctx, p.ID, false))
	if f.statusOf(t, "R4") != PaymentAnomaly || !strings.Contains(f.logs.String(), "payment.anomaly") {
		t.Fatalf("狀態=%s，log %s", f.statusOf(t, "R4"), f.logs.String())
	}
	must(t, f.fake.SetAmount(ext, 100))
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, f.now))
	f.exec(t, "UPDATE payment.payment_attempts SET external_payment_id = $1 WHERE payment_id = $2 AND superseded_at IS NULL", ext, p.ID)
	f.sync(t, p.ID)
	if f.statusOf(t, "R4") != PaymentAnomaly || !strings.Contains(f.logs.String(), "payment.anomaly_snapshot_received") || !strings.Contains(f.logs.String(), ext) {
		t.Fatalf("狀態=%s，log %s", f.statusOf(t, "R4"), f.logs.String())
	}
}
