//go:build integration

package catalogtest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type Notifier struct{}

func (Notifier) NotifyRestocked(context.Context, catalog.RestockedSKU) error { return nil }

func (Notifier) PurgeSKUSubscriptions(context.Context, []uuid.UUID) error {
	return nil
}
func (Notifier) SubscribedSKUs(context.Context, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

type World struct {
	T      *testing.T
	DB     *db.DB
	Module *catalog.Module
	Idem   *idempotency.Store
	Media  *sellerfixture.FakeMedia
	Bus    *events.Bus
	mu     sync.Mutex
	now    time.Time
	seq    int64
}

func New(t *testing.T, pg *testdb.Server) *World {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	return NewWithDB(t, d)
}

type noCandidates struct{}

func (noCandidates) Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error) {
	return nil, nil
}

func WithScreenStubs(d catalog.Ports) catalog.Ports {
	if fr, ok := d.Media.(catalog.FingerprintReader); ok && d.Fingerprints == nil {
		d.Fingerprints = fr
	}
	if d.MatchCandidates == nil {
		d.MatchCandidates = noCandidates{}
	}
	if d.ShippingProfileInStore == nil {
		d.ShippingProfileInStore = func(context.Context, int64, int64) (bool, error) { return true, nil }
	}
	if d.StoreCurrency == nil {
		d.StoreCurrency = func(context.Context, int64) (string, error) { return "TWD", nil }
	}
	if d.LockStoreNotRetired == nil {
		d.LockStoreNotRetired = func(context.Context, int64) error { return nil }
	}
	if d.StoreAccount == nil {
		d.StoreAccount = func(context.Context, int64) (int64, error) { return 0, nil }
	}
	if d.AssessRepost == nil {
		d.AssessRepost = func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
			return seller.AssessRepostResult{}, nil
		}
	}
	return d
}

func NewWithDB(t *testing.T, d *db.DB) *World {
	t.Helper()
	w := &World{T: t, DB: d, Media: sellerfixture.NewFakeMedia(), Bus: events.NewBus(), now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	w.Module = catalog.NewWithPorts(WithScreenStubs(catalog.Ports{StoreAccounts: partyfixture.DB(d).Stores, DB: d, NewID: uuid.NewV7, Now: w.Now, Media: w.Media, Events: w.Bus, Restock: Notifier{}, Jobs: Jobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }}))
	w.Idem = idempotency.NewStore(idempotency.Deps{DB: d, Now: w.Now})
	return w
}

func (w *World) Now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *World) Exec(sql string, args ...any) {
	w.T.Helper()
	if _, err := w.DB.Pool().Exec(context.Background(), sql, args...); err != nil {
		w.T.Fatalf("%v\n%s", err, sql)
	}
}

func (w *World) Store() (storeID, accountID int64) {
	w.T.Helper()
	ctx := context.Background()
	w.mu.Lock()
	w.seq++
	w.mu.Unlock()
	var err error
	if accountID, err = sellerfixture.NewAccount(ctx, w.DB, w.Now()); err != nil {
		w.T.Fatal(err)
	}
	if storeID, err = sellerfixture.ExposableStoreNamed(ctx, w.DB, accountID, w.Now(), "測試店"); err != nil {
		w.T.Fatal(err)
	}
	return storeID, accountID
}

func (w *World) SetExposable(storeID int64, ok bool) {
	w.T.Helper()
	if err := sellerfixture.SetPayoutCapability(context.Background(), w.DB, storeID, w.Now(), ok); err != nil {
		w.T.Fatal(err)
	}
}

func (w *World) Leaf() uuid.UUID {
	w.T.Helper()
	var id uuid.UUID
	if err := w.DB.Pool().QueryRow(context.Background(), `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		w.T.Fatal(err)
	}
	return id
}

func (w *World) Input(title string, stock int32) catalog.ProductInput {
	w.mu.Lock()
	w.seq++
	token := fmt.Sprintf("handler-image-%d", w.seq)
	w.mu.Unlock()
	return catalog.ProductInput{Title: title, CategoryID: w.Leaf(), Skus: []catalog.SkuInput{{Price: 100, Currency: "TWD", StockQty: stock}}, Gallery: []catalog.Image{{Token: token}}}
}

func (w *World) Create(storeID, accountID int64, in catalog.ProductInput) catalog.Product {
	w.T.Helper()
	p, err := w.Module.CreateProduct(context.Background(), storeID, media.Uploader{ID: accountID}, in, nil)
	if err != nil {
		w.T.Fatal(err)
	}
	return p
}

func (w *World) SetStatus(storeID int64, id uuid.UUID, to catalog.ProductStatus) {
	w.T.Helper()
	cur, err := w.Module.Product(context.Background(), storeID, id)
	if err != nil {
		w.T.Fatal(err)
	}
	if _, err := w.Module.SetProductStatus(context.Background(), storeID, id, cur.Version, to, nil); err != nil {
		w.T.Fatal(err)
	}
}

func (w *World) Active(storeID, accountID int64, in catalog.ProductInput) catalog.Product {
	w.T.Helper()
	p := w.Create(storeID, accountID, in)
	w.SetStatus(storeID, p.ID, catalog.StatusActive)
	got, err := w.Module.Product(context.Background(), storeID, p.ID)
	if err != nil {
		w.T.Fatal(err)
	}
	return got
}

type Jobs struct{}

func (Jobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }
