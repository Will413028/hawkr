//go:build integration

package buyer_test

import (
	"context"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"sync"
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
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type restrictionEvents struct {
	mu         sync.Mutex
	restricted []BuyerRestricted
	lifted     []BuyerRestrictionLifted
}

func (e *restrictionEvents) counts() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.restricted), len(e.lifted)
}

func recordRestrictions(f *fixture) *restrictionEvents {
	got := &restrictionEvents{}
	events.Subscribe(f.bus, func(_ context.Context, e BuyerRestricted) error {
		got.mu.Lock()
		defer got.mu.Unlock()
		got.restricted = append(got.restricted, e)
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e BuyerRestrictionLifted) error {
		got.mu.Lock()
		defer got.mu.Unlock()
		got.lifted = append(got.lifted, e)
		return nil
	})
	return got
}

func restrictInput(buyerID int64, source string) RestrictInput {
	return RestrictInput{BuyerID: buyerID, Category: policy.Fraud, Reason: "理由 " + source, SourceRef: source}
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

func TestEachSourceRestrictsUntilEveryOneIsLifted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	got := recordRestrictions(f)
	b, other := profile(t, f, 1), profile(t, f, 2)
	wantRestricted(t, f, b, false)

	first, created, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "case:1"))
	must(t, err)
	if !created || first.SourceRef != "case:1" || !first.RestrictedAt.Equal(f.now) {
		t.Fatalf("第一筆：%+v created=%v", first, created)
	}
	again := restrictInput(b.BuyerID, "case:1")
	again.Reason = "改過的理由"
	same, created, err := f.module.RestrictBuyer(ctx, again)
	must(t, err)
	if created || same.ID != first.ID || same.Reason != first.Reason {
		t.Fatalf("重送同一來源要回既有紀錄：%+v created=%v", same, created)
	}
	_, created, err = f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "case:2"))
	must(t, err)
	if !created {
		t.Fatal("第二個來源要另記一列")
	}
	wantRestricted(t, f, b, true)
	wantRestricted(t, f, other, false)
	if r, l := got.counts(); r != 1 || l != 0 {
		t.Fatalf("事件 restricted=%d lifted=%d", r, l)
	}
	if e := got.restricted[0]; e.BuyerID != b.BuyerID || e.AccountID != b.AccountID || e.RestrictionID != first.ID || e.Category != policy.Fraud || !e.OccurredAt.Equal(f.now) {
		t.Fatalf("事件內容 %+v", e)
	}

	_, released, err := f.module.LiftRestriction(ctx, b.BuyerID, "case:1", "申覆成立")
	must(t, err)
	if !released {
		t.Fatal("要解除第一個來源")
	}
	wantRestricted(t, f, b, true)
	if _, l := got.counts(); l != 0 {
		t.Fatalf("還有來源未解除就發了解除事件 %d", l)
	}
	if _, released, err := f.module.LiftRestriction(ctx, b.BuyerID, "case:1", "再送"); err != nil || released {
		t.Fatalf("沒有未解除紀錄的來源：released=%v err=%v", released, err)
	}
	second, released, err := f.module.LiftRestriction(ctx, b.BuyerID, "case:2", "申覆成立")
	must(t, err)
	if !released || second.ReleaseReason != "申覆成立" || second.ReleasedAt == nil {
		t.Fatalf("第二個來源：%+v %v", second, released)
	}
	wantRestricted(t, f, b, false)
	if r, l := got.counts(); r != 1 || l != 1 {
		t.Fatalf("事件 restricted=%d lifted=%d", r, l)
	}
	if e := got.lifted[0]; e.RestrictionID != second.ID || e.AccountID != b.AccountID {
		t.Fatalf("解除事件 %+v", e)
	}
	if _, created, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "case:1")); err != nil || !created {
		t.Fatalf("解除後可以再限制：%v %v", created, err)
	}
	if r, _ := got.counts(); r != 2 {
		t.Fatalf("再次成立要再發事件：%d", r)
	}
}

func TestRestrictionInputsAndBuyerStates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b := profile(t, f, 1)
	for name, in := range map[string]RestrictInput{
		"類別": {BuyerID: b.BuyerID, Category: "NOPE", SourceRef: "x"},
		"來源": {BuyerID: b.BuyerID, Category: policy.Fraud, SourceRef: "  "},
	} {
		if _, _, err := f.module.RestrictBuyer(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if _, _, err := f.module.LiftRestriction(ctx, b.BuyerID, "x", RestrictionReleaseReasonAccountDeleted); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("保留的解除原因：%v", err)
	}
	if _, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID+1000, "x")); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的買家：%v", err)
	}

	must(t, f.module.BeginDeletion(ctx, b.BuyerID))
	if _, created, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "pending")); err != nil || !created {
		t.Fatalf("刪除中的買家照常可限制：%v %v", created, err)
	}
	got := recordRestrictions(f)
	must(t, f.module.CloseForDeletion(ctx, b.BuyerID))
	if n := count(t, f, "SELECT count(*) FROM buyer.restrictions WHERE buyer_id=$1 AND released_at IS NOT NULL AND release_reason='ACCOUNT_DELETED'", b.BuyerID); n != 1 {
		t.Fatalf("關閉要以帳號刪除解除限制：%d", n)
	}
	if _, l := got.counts(); l != 0 {
		t.Fatalf("關閉不發解除事件：%d", l)
	}
	if _, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "closed")); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家不能限制：%v", err)
	}
	if _, _, err := f.module.LiftRestriction(ctx, b.BuyerID, "pending", "理由"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家不能解除：%v", err)
	}
	erase(t, f, b)
	if n := count(t, f, "SELECT count(*) FROM buyer.restrictions WHERE buyer_id=$1 AND reason_text='理由 pending'", b.BuyerID); n != 1 {
		t.Fatalf("清除個資不清限制理由：%d", n)
	}
}

func TestRestrictionAndItsEventRollBackTogether(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b := profile(t, f, 1)
	events.Subscribe(f.bus, func(context.Context, BuyerRestricted) error { return context.Canceled })
	if _, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "a")); err == nil {
		t.Fatal("事件失敗被吞掉")
	}
	if count(t, f, "SELECT count(*) FROM buyer.restrictions") != 0 {
		t.Fatal("事件失敗後限制仍存在")
	}
}

func TestConcurrentLiftsPublishOnce(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := setup(t)
	got := recordRestrictions(f)
	b := profile(t, f, 1)
	for round := range 5 {
		sources := []string{"a", "b", "c"}
		for _, s := range sources {
			_, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, s))
			must(t, err)
		}
		var wg sync.WaitGroup
		errs := make(chan error, len(sources))
		for _, s := range sources {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, err := f.module.LiftRestriction(ctx, b.BuyerID, s, "解除")
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			must(t, err)
		}
		wantRestricted(t, f, b, false)
		if r, l := got.counts(); r != round+1 || l != round+1 {
			t.Fatalf("第 %d 輪事件 restricted=%d lifted=%d", round, r, l)
		}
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
			_, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "a"))
			done <- err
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
	_, _, err = module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "a"))
	must(t, err)
	if v := checker.Violations(); len(v) != 0 {
		t.Fatalf("限制本身的鎖順序違規：%v", v)
	}
	events.Subscribe(bus, func(ctx context.Context, _ BuyerRestrictionLifted) error {
		_, err := database.Conn(ctx).Exec(ctx, "SELECT 1 FROM media.assets WHERE false FOR UPDATE")
		return err
	})
	_, _, err = module.LiftRestriction(ctx, b.BuyerID, "a", "解除")
	must(t, err)
	if len(checker.Violations()) == 0 {
		t.Fatal("鎖順序檢查沒有看到解除限制的 transaction")
	}
}

func TestRestrictionChecksMatchGo(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var def string
	must(t, f.database.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='buyer.restrictions'::regclass AND conname='restrictions_reason_category_check'").Scan(&def))
	var got, want []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
		got = append(got, m[1])
	}
	for _, c := range policy.Values() {
		want = append(want, string(c))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("DB=%v Go=%v", got, want)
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
	if _, _, err := f.module.RestrictBuyer(ctx, restrictInput(b.BuyerID, "case:1")); err != nil {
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
