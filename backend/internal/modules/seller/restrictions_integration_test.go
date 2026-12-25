//go:build integration

package seller_test

import (
	"context"
	"errors"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) restrictionMismatches(t *testing.T) int64 {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM seller.measures m
		FULL JOIN seller.restrictions r ON r.source_id = m.id::text
		WHERE (m.kind IN ('SUSPENSION', 'TERMINATION') OR m.id IS NULL)
		  AND (r.id IS NULL OR m.id IS NULL OR r.starts_at IS DISTINCT FROM m.starts_at
		       OR r.ends_at IS DISTINCT FROM m.ends_at OR r.lifted_at IS DISTINCT FROM m.revoked_at)`)
}

func (f *fixture) restrictionsInForce(t *testing.T, accountID int64) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.effective_restrictions($2::timestamptz) WHERE account_id = $1", accountID, f.now)
}

func TestRevokingOneOfTwoOverlappingMeasuresKeepsTheRestrictionAndTheEventID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	suspended := record[StoreSuspended](f)
	unsuspended := record[StoreUnsuspended](f)
	accountID, s := f.open(t)
	first := f.riskSuspend(t, s.StoreID)
	second := f.riskSuspend(t, s.StoreID)
	f.afterCreation(second)

	f.revoke(t, first)
	f.wantSuspended(t, "撤銷一個", accountID, s.StoreID, true)
	if n := f.restrictionsInForce(t, accountID); n != 1 {
		t.Fatalf("撤銷一個之後生效中的限制=%d", n)
	}
	if len(unsuspended.all()) != 0 {
		t.Fatalf("還有限制就發了解除：%+v", unsuspended.all())
	}

	f.revoke(t, second)
	f.wantSuspended(t, "兩個都撤銷", accountID, s.StoreID, false)
	got := unsuspended.all()
	if len(got) != 1 || len(suspended.all()) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID {
		t.Fatalf("解除要發一次、沿用停權的 ID：suspended=%+v unsuspended=%+v", suspended.all(), got)
	}
}

func TestRestrictionTimesFollowTheMeasureThroughEveryWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	ends := f.now.Add(48 * time.Hour)
	m := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	open := f.riskSuspend(t, s.StoreID)
	check := func(step string) {
		t.Helper()
		if n := f.restrictionMismatches(t); n != 0 {
			t.Fatalf("%s：處分與限制不一致 %d 筆", step, n)
		}
	}
	check("建立")
	f.afterCreation(open)
	shorter := f.now.Add(24 * time.Hour)
	cur := f.measureOf(t, m.ID)
	_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: m.ID, AdminID: 7, ExpectedVersion: cur.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	check("改期")
	f.endRisk(t, f.measureOf(t, open.ID))
	check("結束")
	f.revoke(t, m)
	check("撤銷")

	accountID, closing := f.open(t)
	notice := f.terminate(t, closing.StoreID, GroundNotice)
	check("預告終止")
	f.afterCreation(notice)
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if f.measureOf(t, notice.ID).EndsAt == nil {
		t.Fatal("關店要結束預告終止")
	}
	check("隨關店結束")
}

func TestNoticeTerminationRestrictsOnlyOnceItStarts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.open(t)
	m := f.terminate(t, s.StoreID, GroundNotice)
	f.wantSuspended(t, "預告期內", accountID, s.StoreID, false)
	if n := f.restrictionsInForce(t, accountID); n != 0 {
		t.Fatalf("預告期內生效中的限制=%d", n)
	}
	f.now = m.StartsAt
	f.wantSuspended(t, "到期", accountID, s.StoreID, true)
}

func TestAnAccountWithoutAStoreThatIsTerminatedCannotOpenOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID := f.account(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.restrictions (id, account_id, kind, source_kind, source_id, affects_identity, starts_at)
		VALUES (uuidv7(), $1, 'TERMINATED', 'MEASURE', uuidv7()::text, TRUE, $2)`, accountID, f.now)
	must(t, err)
	_, err = f.module.Apply(ctx, validApply(accountID))
	var refused *apperr.Error
	if !errors.As(err, &refused) || refused.Reason != apperr.ReasonStoreOpeningTerminated {
		t.Fatalf("Apply=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.stores WHERE account_id = $1", accountID); n != 0 {
		t.Fatalf("被終止的帳號開了店：%d", n)
	}
}

func TestANewRestrictionWaitsForTheAccountLockThatOpeningHolds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, old := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)

	opening, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = opening.Rollback(ctx) }()
	_, err = opening.Exec(ctx, "SELECT 1 FROM identity.accounts WHERE id = $1 FOR UPDATE", accountID)
	must(t, err)

	done := make(chan error, 1)
	go func() {
		_, err := f.createTermination(old.StoreID, GroundCeasedBusiness, nil)
		done <- err
	}()
	deadline := time.Now().Add(15 * time.Second)
	for f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < 1 {
		select {
		case err := <-done:
			t.Fatalf("新增限制沒有等開店持有的帳號鎖：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("新增限制既沒有完成、也沒有等鎖")
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, err = opening.Exec(ctx, `INSERT INTO seller.stores (store_code, account_id, store_name, currency, created_at, updated_at)
		VALUES (2700000001, $1, 'x', 'TWD', $2, $2)`, accountID, f.now)
	must(t, err)
	must(t, opening.Commit(ctx))
	if err := <-done; apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("開店先成立時，對舊店的終止要被拒絕：%v", err)
	}
	if n := f.restrictionsInForce(t, accountID); n != 0 {
		t.Fatalf("開店與終止兩邊都成立：限制=%d", n)
	}
}

func TestIdentityHitsStopWhenTheRestrictionLapses(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, _ := f.submittedCompany(t, taxIDOne)
	ends := f.now.Add(time.Hour)
	f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	hits := func() int64 {
		return f.count(t, "SELECT count(*) FROM seller.measure_identity_sources($1::timestamptz)", f.now)
	}
	if hits() == 0 {
		t.Fatal("生效中的限制要參與身分比對")
	}
	f.now = ends
	if n := hits(); n != 0 {
		t.Fatalf("限制到期後仍命中：%d", n)
	}
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.restrictions SET ends_at = NULL, lifted_at = $1", f.now)
	must(t, err)
	if n := hits(); n != 0 {
		t.Fatalf("限制解除後仍命中：%d", n)
	}
}

func TestReconcileContinuesPastAFailingAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	failing, first := f.open(t)
	_, second := f.open(t)
	ends := f.now.Add(time.Hour)
	f.violate(t, first.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.violate(t, second.StoreID, SeverityHigh, MeasureSuspension, &ends)
	boom := errors.New("subscriber failed")
	events.Subscribe(f.bus, func(_ context.Context, e StoreUnsuspended) error {
		if e.AccountID == failing {
			return boom
		}
		return nil
	})
	f.now = ends.Add(time.Hour)
	if _, err := f.module.ReconcileSuspensions(ctx); !errors.Is(err, boom) {
		t.Fatalf("錯誤要回傳：%v", err)
	}
	marked := func(storeID int64) int64 {
		return f.count(t, "SELECT count(*) FROM seller.stores WHERE store_id = $1 AND suspension_id IS NOT NULL", storeID)
	}
	if marked(first.StoreID) != 1 || marked(second.StoreID) != 0 {
		t.Fatalf("失敗的帳號保留、其他照做：first=%d second=%d", marked(first.StoreID), marked(second.StoreID))
	}
}
