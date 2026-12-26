//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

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
	storeID   int64
	accountID int64
	accts     *identity.Module
	seq       int
	logins    int
}

func newCatalogBuyerFixture(t *testing.T) *catalogBuyerFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := &catalogBuyerFixture{t: t, d: d, bus: bus}
	now := func() time.Time { return catalogBuyerNow().Add(time.Duration(f.advanced.Load())) }
	f.accts = identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: now, Logger: logger})
	f.buyers = buyer.New(buyer.Deps{Media: &media.Module{}, Jobs: jobs.NewDiscard(), DB: d, Events: bus, SKUs: catalogSKUGuard{catalog.NewReader(d, now)}, Now: now, Logger: logger})
	subscribeBuyerLifecycle(bus, f.buyers)
	stack := newCatalogStack(t, d, bus, f.buyers, now)
	f.catalog, f.media, f.jobs = stack.catalog, stack.media, stack.queue
	subscribeCatalogFavorites(bus, f.catalog)
	f.storeID = f.seedExposableStore()
	return f
}

func (f *catalogBuyerFixture) seedExposableStore() int64 {
	f.t.Helper()
	ctx := context.Background()
	now := catalogBuyerNow()
	accountID, err := sellerfixture.NewAccount(ctx, f.d, now)
	if err != nil {
		f.t.Fatal(err)
	}
	f.accountID = accountID
	storeID, err := sellerfixture.ExposableStore(ctx, f.d, accountID, now)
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

func (f *catalogBuyerFixture) newBuyer(ctx context.Context) int64 {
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
	profile, err := f.buyers.Profile(ctx, authenticated.Principal.ID)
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
	var leaf uuid.UUID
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
	p, err := f.catalog.CreateProduct(ctx, f.storeID, media.Uploader{ID: f.accountID}, input, nil)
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

func (f *catalogBuyerFixture) favoriteCount(ctx context.Context, product uuid.UUID) int32 {
	f.t.Helper()
	var n int32
	if err := f.d.Pool().QueryRow(ctx, `SELECT favorite_count FROM catalog.products WHERE id = $1`, product).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *catalogBuyerFixture) subscriptions(ctx context.Context, sku uuid.UUID) int64 {
	f.t.Helper()
	var n int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM buyer.restock_subscriptions WHERE sku_id = $1`, sku).Scan(&n); err != nil {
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
	unknown := uuid.NewV7()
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
		buyer int64
		sku   uuid.UUID
	}{{first, skuA}, {first, skuB}, {second, skuB}} {
		if err := f.buyers.SubscribeRestock(ctx, sub.buyer, product.ID, sub.sku); err != nil {
			t.Fatal(err)
		}
	}
	var targeted []buyer.RestockTargeted
	events.Subscribe(f.bus, func(_ context.Context, e buyer.RestockTargeted) error {
		targeted = append(targeted, e)
		return nil
	})
	if _, err := f.d.Pool().Exec(ctx, `DELETE FROM catalog.restock_queue`); err != nil {
		t.Fatal(err)
	}
	occurred := catalogBuyerNow().Add(15 * time.Minute)
	for round := range 2 {
		if round > 0 {
			if err := f.catalog.AdjustStock(ctx, f.storeID, skuA, -5, nil); err != nil {
				t.Fatal(err)
			}
		}
		f.advanced.Store(int64(5 * time.Minute))
		if err := f.catalog.AdjustStock(ctx, f.storeID, skuA, 5, nil); err != nil {
			t.Fatal(err)
		}
		if got := f.queuedRestocks(ctx); got != 1 {
			t.Fatalf("round %d: restock queue rows = %d, want 1", round, got)
		}
		f.advanced.Store(int64(15 * time.Minute))
		if err := f.d.InTx(ctx, func(ctx context.Context) error { return f.jobs.Enqueue(ctx, restockRun{}, nil) }); err != nil {
			t.Fatal(err)
		}
		f.runWorkersUntil(ctx, func() bool { return f.queuedRestocks(ctx) == 0 })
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
	f.runWorkersUntil(ctx, func() bool { return f.subscriptions(ctx, skuB) == 0 })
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
		sku   uuid.UUID
		found bool
		want  catalog.Availability
	}{"in stock": {inStock, true, catalog.AvailabilityInStock}, "sold out": {soldOut, true, catalog.AvailabilityOutOfStock}, "unknown": {uuid.NewV7(), false, ""}} {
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
	got, err := cards.Cards(ctx, []uuid.UUID{product.ID}, true)
	if err != nil || !got[product.ID].Available {
		t.Fatalf("exposable store: card=%+v err=%v, want available", got[product.ID], err)
	}
	if err := sellerfixture.SetPayoutCapability(ctx, f.d, f.storeID, catalogBuyerNow(), false); err != nil {
		t.Fatal(err)
	}
	got, err = cards.Cards(ctx, []uuid.UUID{product.ID}, true)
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
	for _, sku := range []uuid.UUID{product.Skus[0].ID, product.Skus[1].ID} {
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

func TestSubscribeHoldingTheSKULockBlocksTheDeleteAndThePurgeThenRemovesTheSubscription(t *testing.T) {
	ctx := context.Background()
	f := newCatalogBuyerFixture(t)
	buyerID := f.newBuyer(ctx)
	product := f.product(ctx, 0)
	sku := product.Skus[0].ID

	locked, release := make(chan struct{}), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	subscribed := make(chan error, 1)
	go func() {
		subscribed <- f.d.InTx(ctx, func(ctx context.Context) error {
			if err := f.buyers.SubscribeRestock(ctx, buyerID, product.ID, sku); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-subscribed:
		t.Fatalf("subscribe ended before it held the lock: %v", err)
	}

	deleted := make(chan error, 1)
	go func() { deleted <- f.catalog.DeleteProduct(ctx, f.storeID, product.ID, 0, nil) }()
	f.waitForLockWaiter()
	select {
	case err := <-deleted:
		t.Fatalf("the delete finished while the subscribe held the SKU lock: %v", err)
	default:
	}
	releaseOnce()
	if err := <-subscribed; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if got := f.subscriptions(ctx, sku); got != 1 {
		t.Fatalf("the subscription committed before the delete is purged only afterwards, got %d", got)
	}

	f.runWorkersUntil(ctx, func() bool { return f.subscriptions(ctx, sku) == 0 })
}

func TestSubscribeAfterTheDeleteCommitsIsRejectedAndLeavesNoSubscription(t *testing.T) {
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
	go func() { subscribed <- f.buyers.SubscribeRestock(ctx, buyerID, product.ID, sku) }()
	f.waitForLockWaiter()
	select {
	case err := <-subscribed:
		t.Fatalf("the subscribe finished while the delete held the SKU row: %v", err)
	default:
	}
	releaseOnce()
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if err := <-subscribed; apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("subscribe after the delete committed = %v, want not found", err)
	}
	if got := f.subscriptions(ctx, sku); got != 0 {
		t.Fatalf("a rejected subscribe leaves no row, got %d", got)
	}
}
