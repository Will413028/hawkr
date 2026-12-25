//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type testSocialSellers struct {
	*seller.Reader
}

func (testSocialSellers) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (testSocialSellers) MeasureLinkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) {
	return nil, nil
}

type fakeReviewOrders struct {
	byNo map[string]review.OrderForReview
}

func (o *fakeReviewOrders) OrderForReview(_ context.Context, orderNo string) (review.OrderForReview, error) {
	v, ok := o.byNo[orderNo]
	if !ok {
		return review.OrderForReview{}, review.ErrOrderNotFound
	}
	return v, nil
}

type gatedCatalog struct {
	review.Catalog
	mu              sync.Mutex
	armed           bool
	locks, sets     int
	secondLock      chan struct{}
	firstSetEntered chan struct{}
	releaseFirstSet chan struct{}
}

func (g *gatedCatalog) arm() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.armed = true
	g.secondLock, g.firstSetEntered, g.releaseFirstSet = make(chan struct{}), make(chan struct{}), make(chan struct{})
}

func (g *gatedCatalog) LockProduct(ctx context.Context, productID uuid.UUID) (catalog.Rating, error) {
	g.mu.Lock()
	if g.armed {
		if g.locks++; g.locks == 2 {
			close(g.secondLock)
		}
	}
	g.mu.Unlock()
	return g.Catalog.LockProduct(ctx, productID)
}

func (g *gatedCatalog) SetRating(ctx context.Context, productID uuid.UUID, average float64, count int32) error {
	g.mu.Lock()
	first := false
	if g.armed {
		g.sets++
		first = g.sets == 1
	}
	entered, release := g.firstSetEntered, g.releaseFirstSet
	g.mu.Unlock()
	if first {
		close(entered)
		<-release
	}
	return g.Catalog.SetRating(ctx, productID, average, count)
}

type catalogSocialReviewFixture struct {
	t       *testing.T
	d       *db.DB
	bus     *events.Bus
	accts   *identity.Module
	buyers  *buyer.Module
	sellers *seller.Reader
	catalog *catalog.Module
	social  *social.Module
	review  *review.Module
	gate    *gatedCatalog
	orders  *fakeReviewOrders
	now     time.Time
	seq     int
}

func (f *catalogSocialReviewFixture) runRatings(ctx context.Context) {
	f.t.Helper()
	for range 5 {
		if err := f.review.RunRatingProjection(ctx); err != nil {
			f.t.Fatal(err)
		}
		if f.pendingRatingRows(ctx) == 0 {
			return
		}
	}
}

func (f *catalogSocialReviewFixture) pendingRatingRows(ctx context.Context) int64 {
	f.t.Helper()
	var n int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM review.rating_recompute_queue`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func newCatalogSocialReviewFixture(t *testing.T) *catalogSocialReviewFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		migrate.Module{Name: "social", Dir: social.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
	))
	bus := events.NewBus()
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	f := &catalogSocialReviewFixture{
		t: t, d: d, bus: bus, now: now,
		orders: &fakeReviewOrders{byNo: map[string]review.OrderForReview{}},
	}
	f.accts = identity.New(identity.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	f.buyers = buyer.New(buyer.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	subscribeBuyerLifecycle(bus, f.buyers)
	f.sellers = seller.NewReader(d, clock)
	med := mediatest.NewFake()
	f.catalog = newCatalogWithoutSeller(d, bus, med, f.buyers, jc, clock)
	stores := testSocialSellers{f.sellers}
	socialPorts := social.PortsOf(social.Deps{DB: d, Events: bus, Jobs: jc, Buyers: f.buyers, Catalog: f.catalog, NewID: uuid.NewV7, Now: time.Now, Logger: logger})
	socialPorts.Media, socialPorts.Fingerprints = med, med
	socialPorts.Stores, socialPorts.StoreBlocks = stores, stores
	socialPorts.MeasureLinkedAccountIDs, socialPorts.AssessRepost = stores.MeasureLinkedAccountIDs, stores.AssessRepostInTx
	socialPorts.HasOpenMatchReview = func(ctx context.Context, postID uuid.UUID) (bool, error) {
		return stores.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentPost, ID: postID})
	}
	socialPorts.StoreAccount = func(ctx context.Context, storeID int64) (int64, error) {
		st, err := stores.Store(ctx, storeID)
		return st.AccountID, err
	}
	f.social = social.NewWithPorts(socialPorts)
	subscribeSocial(bus, f.social)
	f.gate = &gatedCatalog{Catalog: f.catalog}
	ports := review.PortsOf(review.Deps{DB: d, Events: bus, Buyers: f.buyers, NewID: uuid.NewV7, Now: clock, Logger: logger})
	ports.Media, ports.Jobs, ports.Stores, ports.Orders, ports.Catalog, ports.Parties = med, jc, f.sellers, f.orders, f.gate, partyfixture.DB(d)
	f.review = review.NewWithPorts(ports)

	return f
}

func (f *catalogSocialReviewFixture) seedStore(ctx context.Context, suffix int64) int64 {
	f.t.Helper()
	accountID, err := sellerfixture.NewAccount(ctx, f.d, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, f.d, accountID, f.now, fmt.Sprintf("店%d", suffix))
	if err != nil {
		f.t.Fatal(err)
	}
	return storeID
}

func (f *catalogSocialReviewFixture) newBuyer(ctx context.Context, subject string) int64 {
	f.t.Helper()
	login, err := f.accts.Login(ctx, identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: subject, Name: subject},
		Client:   identity.ClientApp,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	auth, err := f.accts.Authenticate(ctx, login.Token)
	if err != nil {
		f.t.Fatal(err)
	}
	p, err := f.buyers.Profile(ctx, auth.Principal.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return p.BuyerID
}

func (f *catalogSocialReviewFixture) createProduct(ctx context.Context, storeID, accountID int64, status catalog.ProductStatus) catalog.Product {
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
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{ID: accountID}, catalog.ProductInput{
		Title:      fmt.Sprintf("商品 %d", f.seq),
		CategoryID: leaf,
		Gallery:    []catalog.Image{{Token: fmt.Sprintf("img-%d", f.seq)}},
		Skus:       []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}},
	}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if status != catalog.StatusDraft {
		if _, err := f.catalog.SetProductStatus(ctx, storeID, p.ID, p.Version, status, nil); err != nil {
			f.t.Fatal(err)
		}
		p, err = f.catalog.Product(ctx, storeID, p.ID)
		if err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

func TestSocialProductsVerifiesCatalogProductAndStoreOwnership(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newCatalogSocialReviewFixture(t)

	store1 := f.seedStore(ctx, 3001)
	store2 := f.seedStore(ctx, 3002)
	active := f.createProduct(ctx, store1, 3001, catalog.StatusActive)
	draft := f.createProduct(ctx, store1, 3001, catalog.StatusDraft)
	archived := f.createProduct(ctx, store1, 3001, catalog.StatusArchived)
	otherActive := f.createProduct(ctx, store2, 3002, catalog.StatusActive)

	st1, err := f.sellers.Store(ctx, store1)
	if err != nil {
		t.Fatal(err)
	}

	missing := uuid.NewV7()
	for name, badID := range map[string]uuid.UUID{
		"不存在":  missing,
		"草稿":   draft.ID,
		"已下架":  archived.ID,
		"他店商品": otherActive.ID,
	} {
		pid := badID
		if _, err := f.social.CreatePost(ctx, st1, social.CreatePostInput{Body: "貼文", ProductID: &pid}, nil); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s 應回 InvalidInput：%v", name, err)
		}
	}

	pid := active.ID
	post, err := f.social.CreatePost(ctx, st1, social.CreatePostInput{Body: "貼文", ProductID: &pid}, nil)
	if err != nil {
		t.Fatalf("同店上架商品應通過：%v", err)
	}
	if post.ProductID == nil || *post.ProductID != active.ID {
		t.Fatalf("貼文商品 ID 不符：%+v", post.ProductID)
	}

	cards := socialCards{catalog: f.catalog}
	pubCards, err := cards.Cards(ctx, []uuid.UUID{active.ID, draft.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubCards) != 1 || pubCards[active.ID].Name != active.Title || !pubCards[active.ID].Available {
		t.Fatalf("公開卡片應只回上架商品：%+v", pubCards)
	}
	ownCards, err := cards.Cards(ctx, []uuid.UUID{active.ID, draft.ID}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(ownCards) != 2 || ownCards[draft.ID].Available {
		t.Fatalf("含下架/草稿卡片應回兩筆且草稿 available=false：%+v", ownCards)
	}
}

func reviewItemID(n int) uuid.UUID { return uuid.UUID{15: byte(n)} }

func TestReviewProjectsRatingToCatalogAsynchronouslyAndToleratesMissingProduct(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newCatalogSocialReviewFixture(t)

	store1 := f.seedStore(ctx, 4001)
	prod := f.createProduct(ctx, store1, 4001, catalog.StatusActive)
	b1 := f.newBuyer(ctx, "g-b1")
	b2 := f.newBuyer(ctx, "g-b2")

	f.orders.byNo["ORD-1"] = review.OrderForReview{
		OrderNo: "ORD-1", BuyerID: b1, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
		Items: []review.OrderItem{{OrderItemID: reviewItemID(1), ProductID: prod.ID, SkuName: "預設", Price: 120}},
	}
	f.orders.byNo["ORD-2"] = review.OrderForReview{
		OrderNo: "ORD-2", BuyerID: b2, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
		Items: []review.OrderItem{{OrderItemID: reviewItemID(2), ProductID: prod.ID, SkuName: "預設", Price: 120}},
	}
	f.orders.byNo["ORD-MISSING"] = review.OrderForReview{
		OrderNo: "ORD-MISSING", BuyerID: b2, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
		Items: []review.OrderItem{{OrderItemID: reviewItemID(3), ProductID: uuid.NewV7(), SkuName: "預設", Price: 120}},
	}

	r1, err := f.review.Submit(ctx, review.SubmitInput{BuyerID: b1, OrderNo: "ORD-1", OrderItemID: reviewItemID(1), Rating: 5, Content: "很棒"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.review.Submit(ctx, review.SubmitInput{BuyerID: b2, OrderNo: "ORD-2", OrderItemID: reviewItemID(2), Rating: 4, Content: "不錯"}); err != nil {
		t.Fatal(err)
	}

	got, err := f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 0 || got.ReviewCount != 0 {
		t.Fatalf("評分由 worker 非同步寫入，worker 跑之前 catalog 不變：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.5 || got.ReviewCount != 2 {
		t.Fatalf("Submit 後評分應為 (4.5, 2)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}

	if _, err := f.review.Hide(ctx, review.HideInput{ReviewID: r1.ID, AdminID: 9, Category: "SPAM", Text: "垃圾訊息"}); err != nil {
		t.Fatal(err)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.0 || got.ReviewCount != 1 {
		t.Fatalf("Hide 後評分應為 (4.0, 1)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}

	if _, err := f.review.Restore(ctx, review.RestoreInput{ReviewID: r1.ID, AdminID: 9, Reason: "誤判"}); err != nil {
		t.Fatal(err)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.5 || got.ReviewCount != 2 {
		t.Fatalf("Restore 後評分應為 (4.5, 2)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}

	if _, err := f.review.Submit(ctx, review.SubmitInput{BuyerID: b2, OrderNo: "ORD-MISSING", OrderItemID: reviewItemID(3), Rating: 5, Content: "不存在商品"}); err != nil {
		t.Fatalf("商品不存在不影響評價：%v", err)
	}
	var cnt int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM review.reviews WHERE order_no = 'ORD-MISSING'`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 1 {
		t.Fatalf("評價要保留：count=%d", cnt)
	}
	f.runRatings(ctx)
	if n := f.pendingRatingRows(ctx); n != 0 {
		t.Fatalf("商品不存在：待重算列要被刪掉而不是留著重試：%d", n)
	}

	if err := f.buyers.BeginDeletion(ctx, b1); err != nil {
		t.Fatal(err)
	}
	if err := f.review.PurgeAuthor(ctx, b1); err != nil {
		t.Fatal(err)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.0 || got.ReviewCount != 1 {
		t.Fatalf("PurgeAuthor 後評分應為 (4.0, 1)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}
}

func TestReviewRatingProjectionConvergesAfterConcurrentSubmits(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newCatalogSocialReviewFixture(t)

	store1 := f.seedStore(ctx, 5001)
	prod := f.createProduct(ctx, store1, 5001, catalog.StatusActive)
	b1 := f.newBuyer(ctx, "g-conc-1")
	b2 := f.newBuyer(ctx, "g-conc-2")

	f.orders.byNo["CONC-1"] = review.OrderForReview{
		OrderNo: "CONC-1", BuyerID: b1, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
		Items: []review.OrderItem{{OrderItemID: reviewItemID(11), ProductID: prod.ID, SkuName: "預設", Price: 120}},
	}
	f.orders.byNo["CONC-2"] = review.OrderForReview{
		OrderNo: "CONC-2", BuyerID: b2, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
		Items: []review.OrderItem{{OrderItemID: reviewItemID(12), ProductID: prod.ID, SkuName: "預設", Price: 120}},
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, tc := range []struct {
		buyerID int64
		orderNo string
		itemID  uuid.UUID
		rating  int
	}{
		{b1, "CONC-1", reviewItemID(11), 5},
		{b2, "CONC-2", reviewItemID(12), 3},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.review.Submit(ctx, review.SubmitInput{
				BuyerID: tc.buyerID, OrderNo: tc.orderNo, OrderItemID: tc.itemID, Rating: tc.rating, Content: "併發評價",
			})
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	f.runRatings(ctx)
	got, err := f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.0 || got.ReviewCount != 2 {
		t.Fatalf("並發 Submit 後評分應為 (4.0, 2)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}
}

func TestRatingProjectionIsSerializedByCatalogLockAgainstStaleLeaseOwner(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newCatalogSocialReviewFixture(t)

	store1 := f.seedStore(ctx, 5101)
	prod := f.createProduct(ctx, store1, 5101, catalog.StatusActive)
	b1 := f.newBuyer(ctx, "g-lease-1")
	b2 := f.newBuyer(ctx, "g-lease-2")
	for i, o := range []struct {
		no    string
		buyer int64
	}{{"LEASE-1", b1}, {"LEASE-2", b2}} {
		f.orders.byNo[o.no] = review.OrderForReview{
			OrderNo: o.no, BuyerID: o.buyer, StoreID: store1, Status: review.OrderStatusCompleted, CompletedAt: f.now,
			Items: []review.OrderItem{{OrderItemID: reviewItemID(21 + i), ProductID: prod.ID, SkuName: "預設", Price: 120}},
		}
	}
	if _, err := f.review.Submit(ctx, review.SubmitInput{BuyerID: b1, OrderNo: "LEASE-1", OrderItemID: reviewItemID(21), Rating: 5, Content: "第一則"}); err != nil {
		t.Fatal(err)
	}

	f.gate.arm()
	aDone, bDone := make(chan error, 1), make(chan error, 1)
	go func() { aDone <- f.review.RunRatingProjection(ctx) }()
	<-f.gate.firstSetEntered

	if _, err := f.review.Submit(ctx, review.SubmitInput{BuyerID: b2, OrderNo: "LEASE-2", OrderItemID: reviewItemID(22), Rating: 1, Content: "第二則"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE review.rating_recompute_queue SET claimed_until = '2000-01-01'`); err != nil {
		t.Fatal(err)
	}
	go func() { bDone <- f.review.RunRatingProjection(ctx) }()

	var bErr error
	bFinished := false
	select {
	case <-f.gate.secondLock:
	case bErr = <-bDone:
		bFinished = true
	}
	close(f.gate.releaseFirstSet)
	if err := <-aDone; err != nil {
		t.Fatal(err)
	}
	if !bFinished {
		bErr = <-bDone
	}
	if bErr != nil {
		t.Fatal(bErr)
	}

	f.runRatings(ctx)
	got, err := f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 3.0 || got.ReviewCount != 2 {
		t.Fatalf("最終要是最新的評分 (3.0, 2)，不被舊值覆蓋：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}
}

func (testSocialSellers) HasOpenMatchReview(context.Context, seller.ContentRef) (bool, error) {
	return false, nil
}

func (testSocialSellers) AssessRepostInTx(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	return seller.AssessRepostResult{}, errors.New("此測試組裝不做重刊比對")
}
