//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type catalogBuyerFixture struct {
	t         *testing.T
	d         *db.DB
	bus       *events.Bus
	buyers    *buyer.Module
	catalog   *catalog.Module
	media     *media.Module
	jobs      *jobs.Client
	advanced  atomic.Int64
	storeID   ids.StoreID
	accountID ids.AccountID
	accts     *identity.Module
	seq       int
	logins    int
}

func newCatalogBuyerFixture(t *testing.T) *catalogBuyerFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	f := &catalogBuyerFixture{t: t, d: d, bus: bus}
	now := func() time.Time { return catalogBuyerNow().Add(time.Duration(f.advanced.Load())) }
	m := assembly.New(clockedResources(t, d, bus, now))
	subscribeRepostQueue(bus, m.RepostQueue)
	f.accts, f.buyers = m.Identity, m.Buyer
	subscribeBuyerLifecycle(bus, f.buyers)
	f.catalog, f.media, f.jobs = m.Catalog, m.Media, m.Jobs
	subscribeCatalogFavorites(bus, f.catalog)
	subscribeCatalogBuyerErasure(bus, f.catalog)
	f.storeID = f.seedExposableStore()
	return f
}

func (f *catalogBuyerFixture) seedExposableStore() ids.StoreID {
	f.t.Helper()
	ctx := context.Background()
	now := catalogBuyerNow()
	accountID, err := sellerfixture.NewAccount(ctx, f.d, now)
	if err != nil {
		f.t.Fatal(err)
	}
	f.accountID = accountID
	storeID, err := sellerfixture.ExposableStore(ctx, f.d, accountID, now, shippingfixture.DefaultProfile(f.d, func() time.Time { return now }))
	if err != nil {
		f.t.Fatal(err)
	}
	return storeID
}

type restockRun struct{}

func (restockRun) Kind() string { return "catalog.restock_run" }

func (f *catalogBuyerFixture) queuedRestocks(ctx context.Context) int {
	f.t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM catalog.restock_queue`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *catalogBuyerFixture) runRestockJob(ctx context.Context) {
	f.t.Helper()
	completed := func() int {
		var n int
		if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE kind = 'catalog.restock_run' AND state = 'completed'`).Scan(&n); err != nil {
			f.t.Fatal(err)
		}
		return n
	}
	before := completed()
	if err := f.d.InTx(ctx, func(ctx context.Context) error { return f.jobs.Enqueue(ctx, restockRun{}, nil) }); err != nil {
		f.t.Fatal(err)
	}
	f.runWorkersUntil(ctx, func() bool { return completed() > before })
}

func (f *catalogBuyerFixture) runWorkersUntil(ctx context.Context, done func() bool) {
	f.t.Helper()
	workers := river.NewWorkers()
	f.catalog.AddWorkers(workers)
	worker, err := jobs.NewWorker(f.d, workers, map[string]int{river.QueueDefault: 2}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		f.t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(runCtx) }()
	deadline := time.Now().Add(30 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			cancel()
			if err := <-stopped; err != nil {
				f.t.Error(err)
			}
			f.t.Fatal("the worker never finished the expected job")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-stopped; err != nil {
		f.t.Fatal(err)
	}
}

func catalogBuyerNow() time.Time {
	return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
}

func (f *catalogBuyerFixture) newBuyer(ctx context.Context) ids.BuyerID {
	f.t.Helper()
	f.logins++
	login, err := f.accts.Login(ctx, identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: fmt.Sprintf("google-%d", f.logins), Name: "買家"},
		Client:   identity.ClientApp,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	authenticated, err := f.accts.Authenticate(ctx, login.Token)
	if err != nil {
		f.t.Fatal(err)
	}
	profile, err := f.buyers.Profile(ctx, authenticated.Principal.AccountID)
	if err != nil {
		f.t.Fatal(err)
	}
	return profile.BuyerID
}

func (f *catalogBuyerFixture) product(ctx context.Context, stocks ...int32) catalog.Product {
	f.t.Helper()
	f.seq++
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	var leaf ids.CategoryID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	skus := make([]catalog.SkuInput, len(stocks))
	for i, stock := range stocks {
		skus[i] = catalog.SkuInput{Currency: "TWD", Price: 120, StockQty: stock}
	}
	input := catalog.ProductInput{Title: fmt.Sprintf("商品 %d", f.seq), CategoryID: leaf, Gallery: []catalog.Image{{Token: stagedImage(f.t, f.media, f.accountID)}}, Skus: skus}
	if len(stocks) > 1 {
		values := axisValues(len(stocks))
		input.Axes = []catalog.Axis{{Name: "規格", Values: values}}
		for i := range skus {
			skus[i].Option1 = values[i]
		}
	}
	p, err := f.catalog.CreateProduct(ctx, f.storeID, media.Uploader{AccountID: f.accountID}, input, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, f.storeID, p.ID, p.Version, catalog.StatusActive, nil); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func axisValues(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("款式%d", i+1)
	}
	return out
}

func (f *catalogBuyerFixture) favoriteCount(ctx context.Context, product ids.ProductID) int32 {
	f.t.Helper()
	var n int32
	if err := f.d.Pool().QueryRow(ctx, `SELECT favorite_count FROM catalog.products WHERE id = $1`, product).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *catalogBuyerFixture) subscriptions(ctx context.Context, sku ids.SkuID) int64 {
	f.t.Helper()
	var n int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM catalog.restock_subscriptions WHERE sku_id = $1`, sku).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestFavoriteCountFollowsTheFavoriteRowInTheSameTransaction(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	buyerID := f.newBuyer(ctx)
	product := f.product(ctx, 5)

	for range 2 {
		if err := f.buyers.AddFavorite(ctx, buyerID, product.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.favoriteCount(ctx, product.ID); got != 1 {
		t.Fatalf("favorite_count = %d, want 1 (重複收藏不重複計數)", got)
	}

	second := f.newBuyer(ctx)
	failure := errors.New("later subscriber failed")
	events.Subscribe(f.bus, func(context.Context, buyer.FavoriteAdded) error { return failure })
	if err := f.buyers.AddFavorite(ctx, second, product.ID); !errors.Is(err, failure) {
		t.Fatalf("AddFavorite = %v, want the later subscriber's error", err)
	}
	if got := f.favoriteCount(ctx, product.ID); got != 1 {
		t.Fatalf("favorite_count = %d after a rolled-back favorite, want 1", got)
	}
	if ok, err := f.buyers.CheckFavorite(ctx, second, product.ID); err != nil || ok {
		t.Fatalf("rolled-back favorite row exists=%v err=%v", ok, err)
	}

	for range 2 {
		if err := f.buyers.RemoveFavorite(ctx, buyerID, product.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.favoriteCount(ctx, product.ID); got != 0 {
		t.Fatalf("favorite_count = %d after the unfavorite, want 0", got)
	}
}

func TestFavoritingAnUnknownProductIsRejected(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	buyerID := f.newBuyer(ctx)
	unknown := ids.New[ids.ProductID](uuid.NewV7)
	if err := f.buyers.AddFavorite(ctx, buyerID, unknown); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("favoriting a product that does not exist: %v, want not found", err)
	}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.catalog.OnFavoriteRemoved(ctx, buyer.FavoriteRemoved{ProductID: unknown})
	}); err != nil {
		t.Fatalf("unfavoriting a product that does not exist: %v", err)
	}
	if ok, err := f.buyers.CheckFavorite(ctx, buyerID, unknown); err != nil || ok {
		t.Fatalf("favorite row exists=%v err=%v", ok, err)
	}
}

func TestCatalogRestockNotifiesOnlyTheSKUAndPurgesSubscriptions(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	first, second := f.newBuyer(ctx), f.newBuyer(ctx)
	product := f.product(ctx, 0, 0)
	skuA, skuB := product.Skus[0].ID, product.Skus[1].ID
	for _, sub := range []struct {
		buyer ids.BuyerID
		sku   ids.SkuID
	}{{first, skuA}, {first, skuB}, {second, skuB}} {
		if err := f.catalog.SubscribeRestock(ctx, sub.buyer, product.ID, sub.sku); err != nil {
			t.Fatal(err)
		}
	}
	var targeted []catalog.RestockTargeted
	events.Subscribe(f.bus, func(_ context.Context, e catalog.RestockTargeted) error {
		targeted = append(targeted, e)
		return nil
	})
	occurred := catalogBuyerNow().Add(15 * time.Minute)
	f.advanced.Store(int64(5 * time.Minute))
	if err := f.catalog.AdjustStock(ctx, f.storeID, skuA, 5, nil); err != nil {
		t.Fatal(err)
	}
	f.runRestockJob(ctx)
	if got := f.queuedRestocks(ctx); got != 1 {
		t.Fatalf("restock queue rows = %d, want 1", got)
	}
	f.advanced.Store(int64(15 * time.Minute))
	f.runRestockJob(ctx)
	for _, delta := range []int32{-5, 5} {
		if err := f.catalog.AdjustStock(ctx, f.storeID, skuA, delta, nil); err != nil {
			t.Fatal(err)
		}
	}
	f.runRestockJob(ctx)
	if got := f.queuedRestocks(ctx); got != 0 {
		t.Fatalf("a consumed subscription queues nothing, rows = %d", got)
	}
	if len(targeted) != 1 || targeted[0].BuyerID != first || targeted[0].SKUID != skuA || targeted[0].ProductID != product.ID ||
		targeted[0].ProductName != product.Title || targeted[0].ImageKey != product.Gallery[0].ObjectKey || !targeted[0].OccurredAt.Equal(occurred) {
		t.Fatalf("targeted=%+v, want only the first buyer for SKU A", targeted)
	}
	if f.subscriptions(ctx, skuA) != 0 || f.subscriptions(ctx, skuB) != 2 {
		t.Fatalf("subscriptions A=%d B=%d, want 0 and 2 (同商品其他 SKU 不被通知也不被刪)", f.subscriptions(ctx, skuA), f.subscriptions(ctx, skuB))
	}

	if err := f.catalog.DeleteProduct(ctx, f.storeID, product.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if swept, err := f.catalog.SweepDeletedSKUs(ctx); err != nil || swept != 2 {
		t.Fatalf("swept=%d err=%v", swept, err)
	}
	if f.subscriptions(ctx, skuB) != 0 || len(targeted) != 1 {
		t.Fatalf("after purge: B=%d targeted=%d, want 0 subscriptions and no new notification", f.subscriptions(ctx, skuB), len(targeted))
	}
}

func TestBuyerSkusReportsStockFromTheCatalogSnapshot(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	product := f.product(ctx, 3, 0)
	inStock, soldOut := product.Skus[0].ID, product.Skus[1].ID
	skus := buyerSkus{catalog: f.catalog}
	for name, c := range map[string]struct {
		sku   ids.SkuID
		found bool
		want  catalog.Availability
	}{"in stock": {inStock, true, catalog.AvailabilityInStock}, "sold out": {soldOut, true, catalog.AvailabilityOutOfStock}, "unknown": {ids.New[ids.SkuID](uuid.NewV7), false, ""}} {
		got, found, err := skus.RestockSku(ctx, c.sku)
		if err != nil || found != c.found || got.Availability != c.want || (found && got.ProductID != product.ID) {
			t.Fatalf("%s: sku=%+v found=%v err=%v", name, got, found, err)
		}
	}
	if err := f.catalog.DeleteProduct(ctx, f.storeID, product.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, found, err := skus.RestockSku(ctx, soldOut); err != nil || found {
		t.Fatalf("deleted product's SKU found=%v err=%v, want not found", found, err)
	}
}

func TestBuyerSkusDoesNotFindTheSKUOfAnUnexposableStore(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	product := f.product(ctx, 3)
	sku := product.Skus[0].ID
	skus := buyerSkus{catalog: f.catalog}
	if got, found, err := skus.RestockSku(ctx, sku); err != nil || !found || got.Availability != catalog.AvailabilityInStock {
		t.Fatalf("exposable store: sku=%+v found=%v err=%v, want in stock", got, found, err)
	}
	if err := sellerfixture.SetPayoutCapability(ctx, f.d, f.storeID, catalogBuyerNow(), false); err != nil {
		t.Fatal(err)
	}
	if got, found, err := skus.RestockSku(ctx, sku); err != nil || found {
		t.Fatalf("unexposable store: sku=%+v found=%v err=%v, want not found", got, found, err)
	}
}

func TestSocialCardsAreNotAvailableWhenTheProductIsNotBuyerVisible(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	product := f.product(ctx, 3)
	cards := socialCards{catalog: f.catalog}
	got, err := cards.Cards(ctx, []ids.ProductID{product.ID}, true)
	if err != nil || !got[product.ID].Available {
		t.Fatalf("exposable store: card=%+v err=%v, want available", got[product.ID], err)
	}
	if err := sellerfixture.SetPayoutCapability(ctx, f.d, f.storeID, catalogBuyerNow(), false); err != nil {
		t.Fatal(err)
	}
	got, err = cards.Cards(ctx, []ids.ProductID{product.ID}, true)
	if err != nil || len(got) != 1 || got[product.ID].Available {
		t.Fatalf("unexposable store: cards=%+v err=%v, want the card present and not available", got, err)
	}
}

func TestBuyerSkusReportsAnArchivedProductAsDiscontinued(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	product := f.product(ctx, 3, 0)
	current, err := f.catalog.Product(ctx, f.storeID, product.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, f.storeID, product.ID, current.Version, catalog.StatusArchived, nil); err != nil {
		t.Fatal(err)
	}
	skus := buyerSkus{catalog: f.catalog}
	for _, sku := range []ids.SkuID{product.Skus[0].ID, product.Skus[1].ID} {
		got, found, err := skus.RestockSku(ctx, sku)
		if err != nil || !found || got.Availability != catalog.AvailabilityDiscontinued {
			t.Fatalf("archived sku=%+v found=%v err=%v, want discontinued", got, found, err)
		}
	}
}

func (f *catalogBuyerFixture) waitForLockWaiter() {
	f.t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var n int64
		if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			f.t.Fatal(err)
		}
		if n > 0 {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatal("the second transaction never waited on the SKU row lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestASubscriptionThatRacesTheSKUDeleteIsHiddenAndSwept(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	buyerID := f.newBuyer(ctx)
	product := f.product(ctx, 0)
	sku := product.Skus[0].ID

	deleting, release := make(chan struct{}), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	deleted := make(chan error, 1)
	go func() {
		deleted <- f.d.InTx(ctx, func(ctx context.Context) error {
			if err := f.catalog.DeleteProduct(ctx, f.storeID, product.ID, 0, nil); err != nil {
				return err
			}
			close(deleting)
			<-release
			return nil
		})
	}()
	select {
	case <-deleting:
	case err := <-deleted:
		t.Fatalf("delete ended before it held the lock: %v", err)
	}

	subscribed := make(chan error, 1)
	go func() { subscribed <- f.catalog.SubscribeRestock(ctx, buyerID, product.ID, sku) }()
	f.waitForLockWaiter()
	releaseOnce()
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if err := <-subscribed; err != nil {
		t.Fatal(err)
	}
	page, err := f.catalog.ListRestock(ctx, catalog.RestockListInput{BuyerID: buyerID})
	if err != nil || len(page.Items) != 0 || f.subscriptions(ctx, sku) != 1 {
		t.Fatalf("the left-over row is hidden before the sweep: items=%+v err=%v rows=%d", page.Items, err, f.subscriptions(ctx, sku))
	}
	if swept, err := f.catalog.SweepDeletedSKUs(ctx); err != nil || swept != 1 || f.subscriptions(ctx, sku) != 0 {
		t.Fatalf("swept=%d err=%v rows=%d", swept, err, f.subscriptions(ctx, sku))
	}
}

func TestReleasingADeletedBuyerPurgesTheirRestockSubscriptions(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	buyerID := f.newBuyer(ctx)
	product := f.product(ctx, 0)
	sku := product.Skus[0].ID
	if err := f.catalog.SubscribeRestock(ctx, buyerID, product.ID, sku); err != nil {
		t.Fatal(err)
	}
	profile, err := f.buyers.ProfileByBuyerID(ctx, buyerID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.buyers.CloseForDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, identity.AccountErasable{AccountID: profile.AccountID, ErasableAt: catalogBuyerNow()})
	}); err != nil {
		t.Fatal(err)
	}
	f.runWorkersUntil(ctx, func() bool { return f.subscriptions(ctx, sku) == 0 })
}
