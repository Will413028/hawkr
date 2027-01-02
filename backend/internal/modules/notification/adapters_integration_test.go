//go:build integration

package notification

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestAdaptersSkipMissingRowsAndReportReadFailures(t *testing.T) {
	f := setupGovernance(t, nil)
	coupons := coupon.New(coupon.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	)), Now: time.Now}), Events: events.NewBus(), Jobs: jobs.NewDiscard(), DB: pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	)), Stores: f.sellerMod, Buyers: f.buyer, NewID: uuid.NewV7, Now: time.Now})
	direct := newResolver(f.buyer, f.sellerMod, &fakeReporters{})
	retained := direct.(interface{ Retained() registry.Resolver }).Retained()
	validity := newValidity(coupons)
	erasable := erasableBy(f.identity)
	var missing = idfixture.Buyer(987654321)
	missingAccount := idfixture.Account(987654321)
	reads := map[string]func(context.Context) (int, error){
		"店家帳號": func(ctx context.Context) (int, error) {
			m, err := direct.StoreAccounts(ctx, []ids.StoreID{ids.From[ids.StoreID](missing.UUID())})
			return len(m), err
		},
		"停用店家的帳號": func(ctx context.Context) (int, error) {
			m, err := retained.StoreAccounts(ctx, []ids.StoreID{ids.From[ids.StoreID](missing.UUID())})
			return len(m), err
		},
		"停用買家的帳號": func(ctx context.Context) (int, error) {
			m, err := retained.BuyerAccounts(ctx, []ids.BuyerID{missing})
			return len(m), err
		},
		"票券": func(ctx context.Context) (int, error) {
			ok, err := validity.VoucherAvailable(ctx, missing, ids.New[ids.VoucherID](uuid.NewV4))
			return boolCount(ok), err
		},
		"可抹除帳號": func(ctx context.Context) (int, error) {
			ok, err := erasable(ctx, missingAccount)
			return boolCount(ok), err
		},
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, read := range reads {
		if n, err := read(context.Background()); n != 0 || err != nil {
			t.Errorf("%s 查不到：n=%d err=%v，預期略過", name, n, err)
		}
		if _, err := read(cancelled); err == nil {
			t.Errorf("%s 讀取失敗：沒有回錯誤", name)
		}
	}
}

func boolCount(ok bool) int {
	if ok {
		return 1
	}
	return 0
}
