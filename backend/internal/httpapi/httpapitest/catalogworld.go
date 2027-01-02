//go:build integration

package httpapitest

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type CatalogWorld struct {
	T       *testing.T
	DB      *db.DB
	Module  *catalog.Module
	Seller  *seller.Module
	Stack   *Modules
	Uploads *Uploads
	Idem    *idempotency.Store
	Bus     *events.Bus
	mu      sync.Mutex
	clock   func() time.Time
	seq     int64
}

func NewCatalogWorld(t *testing.T, d *db.DB) *CatalogWorld {
	t.Helper()
	return NewCatalogWorldWith(t, d, Options{Logger: slog.New(slog.DiscardHandler)})
}

func NewCatalogWorldWith(t *testing.T, d *db.DB, options Options) *CatalogWorld {
	t.Helper()
	if options.Now == nil {
		fixed := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		options.Now = func() time.Time { return fixed }
	}
	w := &CatalogWorld{T: t, DB: d, Bus: events.NewBus(), clock: options.Now}
	w.Stack = New(t, d, w.Bus, options)
	w.Module, w.Seller, w.Idem = w.Stack.Catalog, w.Stack.Seller, w.Stack.Idempotency
	w.Uploads = NewUploads(d, w.Stack.Media)
	return w
}

func (w *CatalogWorld) Now() time.Time {
	return w.clock()
}

func (w *CatalogWorld) Exec(sql string, args ...any) {
	w.T.Helper()
	if _, err := w.DB.Pool().Exec(context.Background(), sql, args...); err != nil {
		w.T.Fatalf("%v\n%s", err, sql)
	}
}

func (w *CatalogWorld) Store() (storeID ids.StoreID, accountID ids.AccountID) {
	w.T.Helper()
	ctx := context.Background()
	w.mu.Lock()
	w.seq++
	w.mu.Unlock()
	var err error
	if accountID, err = sellerfixture.NewAccount(ctx, w.DB, w.Now()); err != nil {
		w.T.Fatal(err)
	}
	return SellingStore(w.T, w.DB, accountID, w.Now()), accountID
}

func (w *CatalogWorld) SetExposable(storeID ids.StoreID, ok bool) {
	w.T.Helper()
	if err := sellerfixture.SetPayoutCapability(context.Background(), w.DB, storeID, w.Now(), ok); err != nil {
		w.T.Fatal(err)
	}
}

func (w *CatalogWorld) Leaf() ids.CategoryID {
	w.T.Helper()
	var id ids.CategoryID
	if err := w.DB.Pool().QueryRow(context.Background(), `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		w.T.Fatal(err)
	}
	return id
}

func (w *CatalogWorld) Input(accountID ids.AccountID, title string, stock int32) catalog.ProductInput {
	w.T.Helper()
	w.mu.Lock()
	w.seq++
	name := fmt.Sprintf("handler-image-%d", w.seq)
	w.mu.Unlock()
	token := w.Uploads.Public(w.T, media.Uploader{AccountID: accountID}, name).Token
	return catalog.ProductInput{Title: title, CategoryID: w.Leaf(), Skus: []catalog.SkuInput{{Price: 100, Currency: "TWD", StockQty: stock}}, Gallery: []catalog.Image{{Token: token}}}
}

func (w *CatalogWorld) Create(storeID ids.StoreID, accountID ids.AccountID, in catalog.ProductInput) catalog.Product {
	w.T.Helper()
	p, err := w.Module.CreateProduct(context.Background(), storeID, media.Uploader{AccountID: accountID}, in, nil)
	if err != nil {
		w.T.Fatal(err)
	}
	return p
}

func (w *CatalogWorld) SetStatus(storeID ids.StoreID, id ids.ProductID, to catalog.ProductStatus) {
	w.T.Helper()
	cur, err := w.Module.Product(context.Background(), storeID, id)
	if err != nil {
		w.T.Fatal(err)
	}
	if _, err := w.Module.SetProductStatus(context.Background(), storeID, id, cur.Version, to, nil); err != nil {
		w.T.Fatal(err)
	}
}

func (w *CatalogWorld) Active(storeID ids.StoreID, accountID ids.AccountID, in catalog.ProductInput) catalog.Product {
	w.T.Helper()
	p := w.Create(storeID, accountID, in)
	w.SetStatus(storeID, p.ID, catalog.StatusActive)
	got, err := w.Module.Product(context.Background(), storeID, p.ID)
	if err != nil {
		w.T.Fatal(err)
	}
	return got
}
