//go:build integration

package shipping_test

import (
	"uuid"

	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	. "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	db      *db.DB
	bus     *events.Bus
	module  *Module
	sellers *seller.Module
	now     time.Time
}

type recorded[T any] struct {
	mu    sync.Mutex
	items []T
}

func (r *recorded[T]) all() []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]T(nil), r.items...)
}

func migrations() []testdb.Step {
	return []testdb.Step{testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		sellerfixture.IdentityMigration(),
		sellerfixture.PaymentMigration(),
		sellerfixture.MediaMigration(),
		sellerfixture.BuyerMigration(),
		sellerfixture.PreservationMigration(),
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		shippingfixture.Migration(),
	)}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, migrations()...)
	f := &fixture{db: d, bus: events.NewBus(), now: time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return f.now }
	sellers, err := sellerfixture.NewModuleWithEvents(d, f.bus, clock)
	must(t, err)
	f.sellers = sellers
	f.module = New(Deps{DB: d, Events: f.bus, Stores: sellers, Now: clock, NewID: uuid.NewV7})
	events.SubscribeNamed(f.bus, seller.StoreOpenedShippingSubscriber, f.module.OnStoreOpened)
	_, err = d.Pool().Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series('2026-01-01'::date, '2026-12-31'::date, '1 day'::interval) AS d`)
	must(t, err)
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func apperrOf(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("不是 apperr：%v", err)
	}
	return e
}

func (f *fixture) account(t *testing.T) ids.AccountID {
	t.Helper()
	return sellerfixture.NewSellerAccount(t, f.db)
}

func (f *fixture) store(t *testing.T, storeID ids.StoreID) seller.Store {
	t.Helper()
	s, err := f.sellers.Store(context.Background(), storeID)
	must(t, err)
	return s
}

func (f *fixture) open(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID := f.account(t)
	s, err := f.sellers.Apply(context.Background(), seller.ApplyInput{
		AccountID: accountID, StoreName: "範例小農", ContactPhone: "0912345678",
		Address:            &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
		AcceptedAgreements: seller.CurrentApplyAcceptances(),
	})
	must(t, err)
	return accountID, f.store(t, s.StoreID)
}

func (f *fixture) exposable(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID := f.account(t)
	storeID, err := sellerfixture.ExposableStore(context.Background(), f.db, accountID, f.now, shippingfixture.DefaultOption(f.db, func() time.Time { return f.now }))
	must(t, err)
	return accountID, f.store(t, storeID)
}

func (f *fixture) suspend(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	must(t, sellerfixture.Suspend(context.Background(), f.db, f.sellers, storeID, f.now))
}

func (f *fixture) beginDeletion(t *testing.T, accountID ids.AccountID, storeID ids.StoreID) {
	t.Helper()
	accounts := sellerfixture.NewIdentity(f.db, events.NewBus(), jobs.NewDiscard(), func() time.Time { return f.now }, slog.New(slog.DiscardHandler))
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := accounts.LockAccount(ctx, accountID); err != nil {
			return err
		}
		return f.sellers.BeginDeletion(ctx, storeID)
	}))
}
