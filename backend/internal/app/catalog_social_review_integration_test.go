//go:build integration

package app

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type catalogSocialReviewFixture struct {
	t       *testing.T
	d       *db.DB
	bus     *events.Bus
	accts   *identity.Module
	buyers  *buyer.Module
	sellers *seller.Module
	media   *media.Module
	catalog *catalog.Module
	social  *social.Module
	review  *review.Module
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
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	f := &catalogSocialReviewFixture{t: t, d: d, bus: bus, now: now}
	m := assembly.New(clockedResources(t, d, bus, clock))
	subscribeRepostQueue(bus, m.RepostQueue)
	f.accts, f.buyers = m.Identity, m.Buyer
	subscribeBuyerLifecycle(bus, f.buyers)
	f.sellers, f.media, f.catalog = m.Seller, m.Media, m.Catalog
	f.social, f.review = m.Social, m.Review
	subscribeSocial(bus, f.social)

	return f
}

func (f *catalogSocialReviewFixture) order(ctx context.Context, orderNo string, buyerID, storeID int64, itemID, productID uuid.UUID) {
	f.t.Helper()
	id, err := orderfixture.Insert(ctx, f.d, orderfixture.Order{BuyerID: buyerID, StoreID: storeID, Payable: 120, CompletedAt: f.now})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET order_no = $2 WHERE id = $1`, id, orderNo); err != nil {
		f.t.Fatal(err)
	}
	if err := orderfixture.Item(ctx, f.d, id, itemID, productID, "預設", 120); err != nil {
		f.t.Fatal(err)
	}
}

func (f *catalogSocialReviewFixture) seedStore(ctx context.Context, suffix int64) int64 {
	f.t.Helper()
	accountID, err := sellerfixture.NewAccount(ctx, f.d, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, f.d, accountID, f.now, fmt.Sprintf("店%d", suffix), shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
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
		Gallery:    []catalog.Image{{Token: stagedImage(f.t, f.media, accountID)}},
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

	f.order(ctx, "ORD-1", b1, store1, reviewItemID(1), prod.ID)
	f.order(ctx, "ORD-2", b2, store1, reviewItemID(2), prod.ID)
	f.order(ctx, "ORD-MISSING", b2, store1, reviewItemID(3), uuid.NewV7())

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

	var author int64
	if err := f.d.Pool().QueryRow(ctx, "SELECT buyer_id FROM review.reviews WHERE id = $1", r1.ID).Scan(&author); err != nil {
		t.Fatal(err)
	}
	measure, body := uuid.NewV7(), []contentkind.ContentRef{{Kind: contentkind.Review, ID: r1.ID}}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		_, err := f.review.ApplyTakedown(ctx, contentaction.Takedown{MeasureID: measure, BuyerID: author, OccurredAt: time.Now(), Contents: body})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.0 || got.ReviewCount != 1 {
		t.Fatalf("下架後評分應為 (4.0, 1)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
	}

	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.review.ReleaseTakedown(ctx, contentaction.Release{MeasureID: measure, Contents: body})
	}); err != nil {
		t.Fatal(err)
	}
	f.runRatings(ctx)
	got, err = f.catalog.Product(ctx, store1, prod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatingAverage != 4.5 || got.ReviewCount != 2 {
		t.Fatalf("解除下架後評分應為 (4.5, 2)：avg=%v count=%d", got.RatingAverage, got.ReviewCount)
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

	f.order(ctx, "CONC-1", b1, store1, reviewItemID(11), prod.ID)
	f.order(ctx, "CONC-2", b2, store1, reviewItemID(12), prod.ID)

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
