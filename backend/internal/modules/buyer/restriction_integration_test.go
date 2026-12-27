//go:build integration

package buyer_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func restrictInput(f *fixture, buyerID int64, endsAt *time.Time) RestrictInput {
	return RestrictInput{MeasureID: uuid.New(), BuyerID: buyerID, At: f.now.Add(-2 * time.Hour), EndsAt: endsAt}
}

func wantRestricted(t *testing.T, f *fixture, b Profile, want bool) {
	t.Helper()
	ctx := context.Background()
	for name, err := range map[string]error{
		"依買家": f.module.RequireUnrestricted(ctx, b.BuyerID),
		"依帳號": f.module.RequireAccountUnrestricted(ctx, b.AccountID),
	} {
		if want && apperr.KindOf(err) != apperr.KindPermissionDenied {
			t.Fatalf("%s：%v，預期受限", name, err)
		}
		if !want && err != nil {
			t.Fatalf("%s：%v，預期不受限", name, err)
		}
	}
}

func TestARestrictionHoldsUntilItIsLiftedOrItsEndPasses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b, other := profile(t, f, 1), profile(t, f, 2)
	wantRestricted(t, f, b, false)

	past, future := f.now.Add(-time.Hour), f.now.Add(time.Hour)
	expired := restrictInput(f, b.BuyerID, &past)
	must(t, f.module.RestrictBuyer(ctx, expired))
	wantRestricted(t, f, b, false)

	dated, open := restrictInput(f, b.BuyerID, &future), restrictInput(f, b.BuyerID, nil)
	must(t, f.module.RestrictBuyer(ctx, dated))
	must(t, f.module.RestrictBuyer(ctx, open))
	must(t, f.module.RestrictBuyer(ctx, open))
	if n := count(t, f, "SELECT count(*) FROM buyer.restrictions WHERE buyer_id=$1", b.BuyerID); n != 3 {
		t.Fatalf("重送同一筆措施不另寫一列：%d", n)
	}
	wantRestricted(t, f, b, true)
	wantRestricted(t, f, other, false)

	must(t, f.module.LiftRestriction(ctx, b.BuyerID, open.MeasureID, f.now))
	wantRestricted(t, f, b, true)
	start := f.now
	f.now = future
	wantRestricted(t, f, b, false)
	f.now = start

	later := start.Add(3 * time.Hour)
	must(t, f.module.RescheduleRestriction(ctx, b.BuyerID, dated.MeasureID, &later))
	f.now = future
	wantRestricted(t, f, b, true)
	f.now = start
	must(t, f.module.RescheduleRestriction(ctx, b.BuyerID, dated.MeasureID, &future))
	f.now = future
	wantRestricted(t, f, b, false)
	f.now = start
	must(t, f.module.RescheduleRestriction(ctx, b.BuyerID, dated.MeasureID, nil))
	f.now = start.AddDate(10, 0, 0)
	wantRestricted(t, f, b, true)
}

func TestLockAnyStintLocksAClosedBuyer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b := profile(t, f, 1)
	must(t, f.module.BeginDeletion(ctx, b.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, b.BuyerID))
	erase(t, f, b)

	lock := func(id int64) error {
		return f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockAnyStint(ctx, id) })
	}
	if err := lock(b.BuyerID); err != nil {
		t.Fatalf("已關閉並清除的買家仍可鎖：%v", err)
	}
	if err := lock(b.BuyerID + 1000); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的買家：%v", err)
	}
}

func TestRestrictionInputsAndBuyerStates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b := profile(t, f, 1)
	if err := f.module.RestrictBuyer(ctx, restrictInput(f, b.BuyerID+1000, nil)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的買家：%v", err)
	}

	must(t, f.module.BeginDeletion(ctx, b.BuyerID))
	pending := restrictInput(f, b.BuyerID, nil)
	if err := f.module.RestrictBuyer(ctx, pending); err != nil {
		t.Fatalf("刪除中的買家照常可限制：%v", err)
	}
	must(t, f.module.CloseForDeletion(ctx, b.BuyerID))
	if n := count(t, f, "SELECT count(*) FROM buyer.restrictions WHERE buyer_id=$1 AND released_at IS NOT NULL", b.BuyerID); n != 1 {
		t.Fatalf("關閉要解除限制：%d", n)
	}
	if err := f.module.RestrictBuyer(ctx, restrictInput(f, b.BuyerID, nil)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家不能限制：%v", err)
	}
	if err := f.module.LiftRestriction(ctx, b.BuyerID, pending.MeasureID, f.now); err != nil {
		t.Fatalf("已關閉的買家仍可撤銷措施：%v", err)
	}
	erase(t, f, b)
	if n := count(t, f, "SELECT count(*) FROM buyer.restrictions WHERE buyer_id=$1", b.BuyerID); n != 1 {
		t.Fatalf("清除個資不刪限制紀錄：%d", n)
	}
}

func TestRestrictionWaitsForClosingAndIsRejected(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f := setup(t)
	b := profile(t, f, 1)
	done := make(chan error, 1)
	must(t, f.database.InTx(ctx, func(tx context.Context) error {
		if err := f.module.CloseForDeletion(tx, b.BuyerID); err != nil {
			return err
		}
		go func() {
			done <- f.module.RestrictBuyer(ctx, restrictInput(f, b.BuyerID, nil))
		}()
		return waitForAnyLock(ctx, f)
	}))
	select {
	case err := <-done:
		if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("關閉之後的限制 = %v，預期 NotFound", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if count(t, f, "SELECT count(*) FROM buyer.restrictions") != 0 {
		t.Fatal("關閉的買家留下限制")
	}
}

func TestLockOrderCheckerObservesTheRestrictionTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	url := pg.NewURL(t, testdb.Migrations(migrate.Module{Name: "media", Dir: media.Migrations()}, migrate.Module{Name: "preservation", Dir: preservation.Migrations()}, migrate.Module{Name: "buyer", Dir: Migrations()}))
	checker := lockorder.NewChecker()
	database, err := db.Open(ctx, db.Config{URL: url, MaxConns: 4, ConnectRetryBudget: 10 * time.Second, Tracer: checker})
	must(t, err)
	t.Cleanup(database.Close)
	bus := events.NewBus()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC) }
	mediaModule := media.New(media.Deps{DB: database, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: testKeyring(t), NewID: uuid.NewV7, Now: now, Logger: quiet})
	module := NewForTest(Ports{DB: database, Events: bus, Media: mediaModule, Jobs: &queue{}, Now: now, NicknameNumber: func() int { return 1 }, Logger: quiet})
	b := profile(t, &fixture{database: database, module: module, bus: bus}, 1)
	in := RestrictInput{MeasureID: uuid.New(), BuyerID: b.BuyerID, At: now()}
	must(t, module.RestrictBuyer(ctx, in))
	if v := checker.Violations(); len(v) != 0 {
		t.Fatalf("限制本身的鎖順序違規：%v", v)
	}
	must(t, database.InTx(ctx, func(ctx context.Context) error {
		if err := module.LiftRestriction(ctx, b.BuyerID, in.MeasureID, now()); err != nil {
			return err
		}
		_, err := database.Conn(ctx).Exec(ctx, "SELECT 1 FROM media.assets WHERE false FOR UPDATE")
		return err
	}))
	if len(checker.Violations()) == 0 {
		t.Fatal("鎖順序檢查沒有看到解除限制的 transaction")
	}
}

func waitForAnyLock(ctx context.Context, f *fixture) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		if err := f.database.Conn(context.Background()).QueryRow(context.Background(),
			"SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')").Scan(&waiting); err != nil {
			return err
		}
		if waiting {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func TestARestrictedBuyerCanRepeatAFollowButNotStartOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	b := profile(t, f, 1)
	if err := f.module.Follow(ctx, b.BuyerID, 11); err != nil {
		t.Fatal(err)
	}
	if err := f.module.RestrictBuyer(ctx, restrictInput(f, b.BuyerID, nil)); err != nil {
		t.Fatal(err)
	}
	if err := f.module.Follow(ctx, b.BuyerID, 11); err != nil {
		t.Fatalf("受限買家重送追蹤要成功：%v", err)
	}
	if err := f.module.Follow(ctx, b.BuyerID, 12); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("受限買家追蹤新店要被拒：%v", err)
	}
	following, err := f.module.CheckFollow(ctx, b.BuyerID, 12)
	if err != nil || following {
		t.Fatalf("被拒的追蹤留下了列：%v, %v", following, err)
	}
}
