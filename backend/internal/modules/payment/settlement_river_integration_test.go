//go:build integration

package payment_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/riverqueue/river"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func setupChargeOnRiver(t *testing.T) *chargeFixture {
	t.Helper()
	steps := []testdb.Step{testdb.Migrations(migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()}, migrate.Module{Name: "payment", Dir: Migrations()}, migrate.Module{Name: "preservation", Dir: preservation.Migrations()})}
	f := &chargeFixture{db: pg.NewDB(t, steps...), jobs: &queue{}, fake: paymenttest.NewChargeFake(), orders: &chargeOrders{orders: map[string]PaymentOrder{}}, now: time.Now().UTC()}
	must(t, jobs.Migrate(context.Background(), f.db))
	insert, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	must(t, err)
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	clock := func() time.Time { return time.Now().UTC() }
	f.inbox = inbox.New(inbox.Deps{DB: f.db, Jobs: insert, Now: clock, Logger: log})
	f.accountFake, f.owners = paymenttest.NewFake(), &owners{emails: map[ids.StoreID]string{}}
	f.module = NewForTest(Ports{
		Preservation: preservation.New(preservation.Deps{DB: f.db, Now: clock}),
		DB:           f.db, Events: events.NewBus(), Jobs: insert, Inbox: f.inbox, Audit: adminaudit.New(f.db, clock), Provider: f.accountFake, Identity: f.owners,
		Charge: f.fake, Now: clock, Logger: log,
	})
	workers := river.NewWorkers()
	f.module.AddWorkers(workers)
	runner, err := jobs.NewWorker(f.db, workers, map[string]int{river.QueueDefault: 4}, nil, slog.New(slog.DiscardHandler))
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return f
}

func (f *chargeFixture) riverJobs(t *testing.T, kind, state string) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM river.river_job WHERE kind = $1 AND state = $2", kind, state)
}

func eventually(t *testing.T, what string, within time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("等了 %v 還是沒有：%s", within, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestOnRealRiverAChargeUpdatedEventWritesTheFactsWhileTheSettlementReadIsScheduledAnHourOut(t *testing.T) {
	t.Parallel()
	f := setupChargeOnRiver(t)
	ctx := context.Background()
	f.crossCurrency(feeOfExample)
	f.fake.HoldSettlement(true)
	f.order("X-30", idfixture.Buyer(11), idfixture.Store(7), 333)
	p := f.create(t, idfixture.Buyer(11), "X-30")
	ext := f.externalOf(t, "X-30")
	must(t, f.fake.Settle(ext, PaymentStateSucceeded, time.Now().UTC().Add(-25*time.Hour)))
	f.sync(t, p.ID)
	if f.statusOf(t, "X-30") != PaymentSucceeded {
		t.Fatalf("付款沒有入帳：%s", f.statusOf(t, "X-30"))
	}
	f.enableAccount(t, idfixture.Store(7), "acct_7", true)
	f.release(t, "X-30")
	must(t, f.module.RunSettle(ctx))

	f.receive(t, "evt_first", ext)
	eventually(t, "滿 24 小時沒有入帳事實時排出一小時後的重讀 job", 20*time.Second, func() bool {
		return f.riverJobs(t, "payment.charge_settlement_read", "scheduled") == 1
	})
	eventually(t, "第一個同步 job 不再執行中（完成或被延後）", 20*time.Second, func() bool {
		return f.count(t, "SELECT count(*) FROM river.river_job WHERE kind = $1 AND state IN ('available', 'running', 'retryable')", kindChargeSync) == 0
	})
	if got := f.count(t, "SELECT count(*) FROM river.river_job WHERE kind = 'payment.charge_settlement_read' AND scheduled_at > now() + interval '50 minutes'"); got != 1 {
		t.Fatalf("重讀 job 沒有排在約一小時之後：%d", got)
	}

	f.fake.HoldSettlement(false)
	must(t, f.fake.ReleaseSettlement(ext))
	f.receive(t, "evt_charge_updated", ext)
	eventually(t, "charge.updated 之後入帳事實立刻寫入", 20*time.Second, func() bool {
		return f.text(t, "SELECT COALESCE(settlement_currency, '') FROM payment.payments WHERE id = $1", p.ID) == "USD"
	})
	eventually(t, "入帳事實寫入後轉帳送出", 30*time.Second, func() bool {
		must(t, f.module.RunSettle(ctx))
		m := f.movements(t, "X-30")
		return len(m) == 1 && m[0].Kind == "TRANSFER" && m[0].Status == "SUCCEEDED" && m[0].Amount == 936
	})
	if f.riverJobs(t, "payment.charge_settlement_read", "scheduled") != 1 {
		t.Fatal("測試不該把時間推過排定的重讀")
	}
}
