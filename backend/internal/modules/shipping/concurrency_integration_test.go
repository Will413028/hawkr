//go:build integration

package shipping_test

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	. "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) behind(t *testing.T, first func(context.Context) error, second func(context.Context) error) error {
	t.Helper()
	ctx := context.Background()
	done := make(chan error, 1)
	must(t, f.db.InTx(ctx, func(txCtx context.Context) error {
		if err := first(txCtx); err != nil {
			return err
		}
		go func() { done <- second(ctx) }()
		f.awaitAdvisoryWaiter(t, done)
		return nil
	}))
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("提交後第二個寫入仍卡住")
		return nil
	}
}

func (f *fixture) awaitAdvisoryWaiter(t *testing.T, done chan error) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		var waiting bool
		must(t, f.db.Pool().QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_database d ON d.oid = l.database WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted)`).Scan(&waiting))
		if waiting {
			return
		}
		select {
		case err := <-done:
			done <- err
			t.Error("第二個寫入沒有等第一個的 advisory lock")
			return
		case <-deadline:
			t.Error("第二個寫入沒有停在 advisory lock 上")
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (f *fixture) createProfile(t *testing.T, storeID ids.StoreID, name string, isDefault bool) func(context.Context) error {
	t.Helper()
	in := f.profileInput(t, storeID, name, isDefault, twZone("台灣", 60))
	return func(ctx context.Context) error {
		_, err := f.module.CreateShippingProfile(ctx, in)
		return err
	}
}

func (f *fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	must(t, f.db.Pool().QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func TestConcurrentProfileCreatesCannotExceedTheStoreLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	must(t, f.createProfile(t, s.StoreID, "預設", true)(ctx))
	for i := 1; i < 19; i++ {
		must(t, f.createProfile(t, s.StoreID, "設定檔"+strconv.Itoa(i), false)(ctx))
	}
	err := f.behind(t, f.createProfile(t, s.StoreID, "甲", false), f.createProfile(t, s.StoreID, "乙", false))
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Errorf("超過上限要被拒：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM shipping.shipping_profiles WHERE store_id = $1", s.StoreID); n != 20 {
		t.Errorf("設定檔 = %d，預期 20", n)
	}
}

func TestConcurrentOptionCreatesCannotExceedTheStoreLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	for i := 1; i < MaxOptionsPerStore-1; i++ {
		f.newOption(t, s.StoreID, "選項"+strconv.Itoa(i))
	}
	create := func(name string) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := f.module.CreateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, Name: name})
			return err
		}
	}
	if err := f.behind(t, create("甲"), create("乙")); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Errorf("超過上限要被拒：%v", err)
	}
	options, err := f.module.ShippingOptions(ctx, s.StoreID)
	must(t, err)
	if len(options) != MaxOptionsPerStore {
		t.Errorf("選項 = %d", len(options))
	}
}

func TestConcurrentDefaultCreatesLeaveExactlyOneDefault(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	must(t, f.behind(t, f.createProfile(t, s.StoreID, "甲", true), f.createProfile(t, s.StoreID, "乙", true)))
	if n := f.count(t, "SELECT count(*) FROM shipping.shipping_profiles WHERE store_id = $1 AND is_default", s.StoreID); n != 1 {
		t.Errorf("預設檔 = %d", n)
	}
}

func TestDeletingAnOptionWhileAProfileStopsUsingTheOtherCannotEmptyAZone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	express := f.newOption(t, s.StoreID, "快遞")
	profile, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twoOptionZone("台灣", 60, 150, express.ID)))
	must(t, err)
	onlyExpress := f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 150))
	onlyExpress.Zones[0].Rates[0].OptionID = express.ID
	onlyExpress.ProfileID, onlyExpress.ExpectedVersion = profile.ID, profile.Version
	err = f.behind(t, func(ctx context.Context) error {
		_, err := f.module.UpdateShippingProfile(ctx, onlyExpress)
		return err
	}, func(ctx context.Context) error {
		return f.module.DeleteShippingOption(ctx, s.StoreID, express.ID, express.Version)
	})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Errorf("刪掉唯一費率的選項要被拒：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM shipping.shipping_zones z WHERE NOT EXISTS (SELECT 1 FROM shipping.shipping_rates r WHERE r.zone_id = z.zone_id)"); n != 0 {
		t.Errorf("沒有費率的區域 = %d", n)
	}
}

type queryCounter struct{ queries atomic.Int32 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.queries.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestAQuoteIsReadWithOneStatement(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	must(t, f.createProfile(t, s.StoreID, "一般", true)(ctx))
	big, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)
	counter := &queryCounter{}
	cfg := f.db.Pool().Config()
	traced, err := db.Open(ctx, db.Config{URL: cfg.ConnString(), MaxConns: 2, ConnectRetryBudget: 10 * time.Second, Tracer: counter})
	must(t, err)
	t.Cleanup(traced.Close)
	quoting := New(Deps{DB: traced, Events: f.bus, Stores: f.sellers, NewID: uuid.NewV7, Now: func() time.Time { return f.now }})
	counter.queries.Store(0)
	q, err := quoting.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{{Quantity: 1, Subtotal: 100}, {ShippingProfileID: &big.ID, Quantity: 1, Subtotal: 100}}, taipei)
	must(t, err)
	if len(q.Options) != 1 || q.Options[0].Fee != 360 {
		t.Fatalf("quote = %+v", q)
	}
	if got := counter.queries.Load(); got != 1 {
		t.Errorf("報價發出 %d 句 SQL，預期 1", got)
	}
}

func TestAQuoteDuringAnUncommittedSaveReadsTheCommittedVersionWithoutWaiting(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	saved, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	edit := f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 80))
	edit.ProfileID, edit.ExpectedVersion = saved.ID, saved.Version
	quote := func(ctx context.Context) (int64, int64, error) {
		limited, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		q, err := f.module.QuoteStoreShippingFee(limited, s.StoreID, []ShippingQuoteLine{{Quantity: 1, Subtotal: 100}}, taipei)
		if err != nil {
			return 0, 0, err
		}
		return q.Options[0].Fee, q.Options[0].Profiles[0].ProfileVersion, nil
	}
	must(t, f.db.InTx(ctx, func(txCtx context.Context) error {
		if _, err := f.module.UpdateShippingProfile(txCtx, edit); err != nil {
			return err
		}
		if fee, version, err := quote(ctx); err != nil || fee != 60 || version != saved.Version {
			t.Errorf("未提交時報價 = %d v%d %v，預期舊版", fee, version, err)
		}
		return f.db.InTx(ctx, func(other context.Context) error {
			fee, _, err := quote(other)
			if err == nil && fee != 60 {
				t.Errorf("另一個交易裡的報價 = %d，預期舊版", fee)
			}
			return err
		})
	}))
	if fee, version, err := quote(ctx); err != nil || fee != 80 || version != saved.Version+1 {
		t.Errorf("提交後報價 = %d v%d %v，預期新版", fee, version, err)
	}
}
