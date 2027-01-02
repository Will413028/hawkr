//go:build integration

package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/hashtag"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type productFixture struct {
	t       *testing.T
	d       *db.DB
	m       *Module
	rn      *restockRecorder
	buyers  *buyer.Module
	bus     *events.Bus
	media   *mediatest.Fake
	ct      context.Context
	mu      sync.Mutex
	now     time.Time
	seq     int64
	jobs    *recordedJobs
	content *contentLog
	noFee   map[ids.StoreID]bool
}

func newProductFixture(t *testing.T) *productFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		shippingfixture.Migration(),
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: viewerkey.Schema, Dir: viewerkey.Migrations()},
		migrate.Module{Name: "catalog", Dir: Migrations()},
	))
	f := &productFixture{t: t, d: d, ct: context.Background(), media: mediatest.NewFake(), now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	f.rn = &restockRecorder{}
	f.jobs = &recordedJobs{}
	f.content = &contentLog{}
	f.noFee = map[ids.StoreID]bool{}
	f.bus = events.NewBus()
	events.Subscribe(f.bus, f.rn.handle)
	events.SubscribeNamed(f.bus, ContentSubscriber, f.content.contentChanged)
	f.buyers = buyer.New(buyer.Deps{NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: f.clock}), DB: d, Events: f.bus, Media: &media.Module{}, Jobs: jobs.NewDiscard(), Now: f.clock})
	f.m = newModule(f.deps(d, f.media))
	return f
}

func (f *productFixture) deps(d *db.DB, m Media) ports {
	sellers, err := sellerfixture.NewModule(d, f.clock)
	if err != nil {
		f.t.Fatal(err)
	}
	return withMatchStubs(ports{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: f.clock}), StoreAccounts: partyfixture.DB(d).Stores, ShippingProfileInStore: shipping.New(shipping.Deps{DB: d, Events: f.bus, Stores: sellers, NewID: uuid.NewV7, Now: f.clock}).ShippingProfileInStore, RequireStoreNotRetired: sellers.RequireNotRetired, StoreCurrency: sellers.StoreCurrency, DB: d, NewID: uuid.NewV7, Now: f.clock, Media: m, Events: f.bus, BuyerAccounts: partyfixture.DB(d).Buyers, BuyerNotClosed: f.buyerNotClosed, Jobs: f.jobs, ShippingFeeConfigured: f.shippingFeeConfigured})
}

func (f *productFixture) buyerNotClosed(ctx context.Context, buyerID ids.BuyerID) error {
	_, err := f.buyers.ProfileByBuyerID(ctx, buyerID)
	return err
}

func (f *productFixture) shippingFeeConfigured(_ context.Context, storeID ids.StoreID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.noFee[storeID], nil
}

func (f *productFixture) clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *productFixture) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *productFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Pool().Exec(f.ct, sql, args...); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
}

func (f *productFixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(f.ct, sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

func (f *productFixture) leaf() ids.CategoryID {
	f.t.Helper()
	var id ids.CategoryID
	if err := f.d.Pool().QueryRow(f.ct, `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *productFixture) store() (storeID ids.StoreID, accountID ids.AccountID) {
	f.t.Helper()
	f.seq++
	var err error
	accountID, err = sellerfixture.NewAccount(f.ct, f.d, f.clock())
	if err != nil {
		f.t.Fatal(err)
	}
	storeID, err = sellerfixture.ExposableStore(f.ct, f.d, accountID, f.clock(), shippingfixture.DefaultProfile(f.d, func() time.Time { return f.clock() }))
	if err != nil {
		f.t.Fatal(err)
	}
	return storeID, accountID
}

func (f *productFixture) setExposable(storeID ids.StoreID, ok bool) {
	f.t.Helper()
	if err := sellerfixture.SetPayoutCapability(f.ct, f.d, storeID, f.clock(), ok); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) input(title string) ProductInput {
	f.mu.Lock()
	f.seq++
	token := fmt.Sprintf("input-image-%d", f.seq)
	f.mu.Unlock()
	return ProductInput{Title: title, CategoryID: f.leaf(), Skus: []SkuInput{{Currency: "TWD", Price: 100}}, Gallery: []Image{{Token: token}}}
}

func (f *productFixture) create(storeID ids.StoreID, accountID ids.AccountID, in ProductInput) Product {
	f.t.Helper()
	p, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: accountID}, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func createP(m *Module, ct context.Context, storeID ids.StoreID, up media.Uploader, in ProductInput) (Product, error) {
	return m.CreateProduct(ct, storeID, up, in, nil)
}

func updateP(m *Module, ct context.Context, storeID ids.StoreID, up media.Uploader, id ids.ProductID, in ProductInput) (Product, error) {
	for range 50 {
		cur, err := m.Product(ct, storeID, id)
		if err != nil {
			return Product{}, err
		}
		p, err := m.UpdateProduct(ct, storeID, up, id, cur.Version, in, nil)
		if !errors.Is(err, ErrVersionConflict) {
			return p, err
		}
	}
	return Product{}, ErrVersionConflict
}

func setStatusP(m *Module, ct context.Context, storeID ids.StoreID, id ids.ProductID, to ProductStatus) error {
	for range 50 {
		cur, err := m.Product(ct, storeID, id)
		if err != nil {
			return err
		}
		_, err = m.SetProductStatus(ct, storeID, id, cur.Version, to, nil)
		if !errors.Is(err, ErrVersionConflict) {
			return err
		}
	}
	return ErrVersionConflict
}

func (f *productFixture) activate(storeID ids.StoreID, id ids.ProductID) {
	f.t.Helper()
	if err := setStatusP(f.m, f.ct, storeID, id, StatusActive); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) ids(page ProductPage) []ids.ProductID {
	var out []ids.ProductID
	for _, it := range page.Items {
		out = append(out, it.ID)
	}
	return out
}

func colorSize() []Axis {
	return []Axis{{Name: "顏色", Values: []string{"紅", "藍"}}, {Name: "尺寸", Values: []string{"S", "M"}}}
}

func TestProductLifecycleAndFirstPublishedAt(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("蘋果"))
	if p.Status != StatusDraft || p.FirstPublishedAt != nil {
		t.Fatalf("a new product is a draft without first_published_at: %+v", p)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
		t.Fatalf("DRAFT to ARCHIVED is allowed: %v", err)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, ProductStatus("")); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty status must not be valid: %v", err)
	}
	if got, _ := f.m.Product(f.ct, storeID, p.ID); got.FirstPublishedAt != nil {
		t.Fatalf("archiving a draft does not set first_published_at: %+v", got)
	}
	f.activate(storeID, p.ID)
	first := f.clock()
	got, _ := f.m.Product(f.ct, storeID, p.ID)
	if got.Status != StatusActive || got.FirstPublishedAt == nil || !got.FirstPublishedAt.Equal(first) {
		t.Fatalf("ACTIVE sets first_published_at: %+v", got)
	}
	f.advance(time.Hour)
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusDraft); err != nil {
		t.Fatalf("ACTIVE to DRAFT is allowed: %v", err)
	}
	got, _ = f.m.Product(f.ct, storeID, p.ID)
	if got.Status != StatusDraft || got.FirstPublishedAt == nil || !got.FirstPublishedAt.Equal(first) {
		t.Fatalf("going back to DRAFT keeps first_published_at: %+v (want %v)", got, first)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
		t.Fatalf("DRAFT to ARCHIVED: %v", err)
	}
	f.advance(time.Hour)
	f.activate(storeID, p.ID)
	got, _ = f.m.Product(f.ct, storeID, p.ID)
	if got.Status != StatusActive || !got.FirstPublishedAt.Equal(first) {
		t.Fatalf("re-activating keeps the first publish time: %+v (want %v)", got.FirstPublishedAt, first)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); err != nil {
		t.Fatalf("same status is a no-op: %v", err)
	}
}

func TestActiveProductNeedsAGalleryImageOnEveryWrite(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	bare := f.input("沒圖")
	bare.Gallery = nil
	p := f.create(storeID, acct, bare)
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); !errors.Is(err, ErrActiveRequiresGalleryImage) {
		t.Fatalf("activating without a gallery image: %v", err)
	}
	if got, _ := f.m.Product(f.ct, storeID, p.ID); got.Status != StatusDraft || got.FirstPublishedAt != nil {
		t.Fatalf("a rejected activation changes nothing: %+v", got)
	}
	withDescImage := bare
	withDescImage.Description = []Block{{Kind: BlockImage, Image: &Image{Token: "only-description"}}}
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, withDescImage); err != nil {
		t.Fatal(err)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); !errors.Is(err, ErrActiveRequiresGalleryImage) {
		t.Fatalf("a description image is not a gallery image: %v", err)
	}
	withImage := f.input("有圖")
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, withImage); err != nil {
		t.Fatal(err)
	}
	f.activate(storeID, p.ID)
	bare.Title = "改名"
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, bare); !errors.Is(err, ErrActiveRequiresGalleryImage) {
		t.Fatalf("updating an ACTIVE product without a gallery image: %v", err)
	}
	got, _ := f.m.Product(f.ct, storeID, p.ID)
	if got.Status != StatusActive || got.Title != "有圖" || len(got.Gallery) != 1 {
		t.Fatalf("a rejected update changes nothing and does not demote: %+v", got)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, bare); err != nil {
		t.Fatalf("an ARCHIVED product may be saved without a gallery image: %v", err)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); !errors.Is(err, ErrActiveRequiresGalleryImage) {
		t.Fatalf("re-activating without a gallery image: %v", err)
	}
}

func TestDeleteKeepsTheRowAndIsIrreversible(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	other, _ := f.store()
	p := f.create(storeID, acct, f.input("x"))
	if err := f.m.DeleteProduct(f.ct, other, p.ID, 0, nil); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("another store must not delete it: %v", err)
	}
	if err := f.m.DeleteProduct(f.ct, storeID, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE id = $1 AND deleted_at IS NOT NULL`, p.ID); n != 1 {
		t.Fatalf("the row stays with deleted_at: %d", n)
	}
	if _, err := f.m.Product(f.ct, storeID, p.ID); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("read after delete: %v", err)
	}
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("a deleted product cannot come back: %v", err)
	}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, f.input("y")); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("update after delete: %v", err)
	}
	if page, _ := f.m.ListSellerProducts(f.ct, storeID, SellerFilter{}, nil, 10); len(page.Items) != 0 {
		t.Fatalf("deleted products leave the seller list: %+v", page.Items)
	}
}

func TestSkuCombinationsMustBeUniqueAndWithinOptionValues(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("T 恤")
	in.Axes = colorSize()
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 100}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 200}}
	p := f.create(storeID, acct, in)
	if len(p.Axes) != 2 || len(p.Skus) != 2 || p.Axes[1].Values[1] != "M" {
		t.Fatalf("%+v", p)
	}

	bad := in
	bad.Skus = []SkuInput{{Currency: "TWD", Option1: "綠", Option2: "S", Price: 1}}
	if _, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a combination outside the option values: %v", err)
	}
	dup := in
	dup.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 1}, {Currency: "TWD", Option1: "紅", Option2: "S", Price: 2}}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, dup); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a duplicate combination: %v", err)
	}
	flat := f.input("單一規格")
	flat.Skus = []SkuInput{{Currency: "TWD", Price: 1}, {Currency: "TWD", Option1: "紅", Price: 1}}
	if _, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, flat); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a product without axes has exactly one default sku: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE title IN ('單一規格')`); n != 0 {
		t.Fatalf("a rejected create leaves nothing behind: %d", n)
	}
	if got, _ := f.m.Product(f.ct, storeID, p.ID); len(got.Skus) != 2 {
		t.Fatalf("%+v", got.Skus)
	}
}

func TestPriceRangeFollowsSkuChanges(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	in := f.input("T 恤")
	in.Axes = colorSize()
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 100, StockQty: 5}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 200}}
	p := f.create(storeID, acct, in)
	if p.MinPrice != 100 || p.MaxPrice != 200 {
		t.Fatalf("create: %d..%d", p.MinPrice, p.MaxPrice)
	}

	f.exec(`UPDATE catalog.product_skus SET stock_qty = 7 WHERE product_id = $1 AND option1_value = '紅'`, p.ID)
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 50, StockQty: 99}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 300}}
	p, err := updateP(f.m, f.ct, storeID, up, p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p.MinPrice != 50 || p.MaxPrice != 300 {
		t.Fatalf("update prices: %d..%d", p.MinPrice, p.MaxPrice)
	}
	for _, s := range p.Skus {
		if s.Option1 == "紅" && s.StockQty != 7 {
			t.Fatalf("an existing combination keeps its stock (only stock operations change it): %d", s.StockQty)
		}
	}

	in.Skus = []SkuInput{{Currency: "TWD", Option1: "藍", Option2: "M", Price: 300}, {Currency: "TWD", Option1: "藍", Option2: "S", Price: 120, StockQty: 4}}
	p, err = updateP(f.m, f.ct, storeID, up, p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p.MinPrice != 120 || p.MaxPrice != 300 || len(p.Skus) != 2 {
		t.Fatalf("removed and added combinations: %d..%d %+v", p.MinPrice, p.MaxPrice, p.Skus)
	}
	if n := f.count(`SELECT count(*) FROM catalog.product_skus WHERE product_id = $1 AND deleted_at IS NOT NULL`, p.ID); n != 1 {
		t.Fatalf("a removed combination is soft deleted: %d", n)
	}
	var lo, hi int64
	if err := f.d.Pool().QueryRow(f.ct, `SELECT min_price, max_price FROM catalog.products WHERE id = $1`, p.ID).Scan(&lo, &hi); err != nil || lo != 120 || hi != 300 {
		t.Fatalf("stored range %d..%d %v", lo, hi, err)
	}
}

func TestImagesConfirmedInTheWriteAndMarkedDeletedWhenRemoved(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	in := f.input("圖")
	in.Gallery = []Image{{Token: "g1", Alt: "正面"}, {Token: "g2"}}
	in.Description = []Block{
		{Kind: BlockParagraph, Text: "說明"},
		{Kind: BlockImage, Image: &Image{Token: "d1", Alt: "細節"}},
	}
	p := f.create(storeID, acct, in)
	g1, g2, d1 := mediatest.AssetFor("g1"), mediatest.AssetFor("g2"), mediatest.AssetFor("d1")
	if len(p.Gallery) != 2 || p.Gallery[0].AssetID != g1 || p.Description[1].Image.AssetID != d1 || p.Description[1].Image.Alt != "細節" {
		t.Fatalf("%+v", p)
	}
	if !f.media.IsConfirmed(g1) || !f.media.IsConfirmed(d1) {
		t.Fatal("new images are confirmed")
	}
	if n := f.count(`SELECT count(*) FROM catalog.product_images WHERE product_id = $1`, p.ID); n != 3 {
		t.Fatalf("image references: %d", n)
	}

	in.Gallery = []Image{{AssetID: g1, Alt: "正面"}}
	in.Description = []Block{{Kind: BlockImage, Image: &Image{AssetID: d1, Alt: "細節"}}}
	p, err := updateP(f.m, f.ct, storeID, up, p.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if !f.media.IsDeleted(g2) {
		t.Fatal("a removed image is marked deleted")
	}
	if f.media.IsDeleted(g1) || f.media.IsDeleted(d1) {
		t.Fatal("kept images are not marked deleted")
	}
	if len(p.Gallery) != 1 || p.Gallery[0].ObjectKey == "" {
		t.Fatalf("%+v", p.Gallery)
	}

	fresh := in
	fresh.Gallery, fresh.Description = []Image{{AssetID: p.Gallery[0].AssetID}}, nil
	if _, err := createP(f.m, f.ct, storeID, up, fresh); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a new product cannot take an existing asset: %v", err)
	}
	in.Gallery = []Image{{AssetID: ids.New[ids.AssetID](uuid.NewV7)}}
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a foreign asset: %v", err)
	}
	in.Gallery, in.Description = nil, nil
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, in); err != nil {
		t.Fatal(err)
	}
	if !f.media.IsDeleted(g1) || !f.media.IsDeleted(d1) {
		t.Fatal("all removed images are marked deleted")
	}
}

func TestMediaFailuresRollBackTheProductWrite(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	in := f.input("回滾")
	in.Gallery = []Image{{Token: "g1"}}

	f.media.FailConfirm = errors.New("confirm down")
	if _, err := createP(f.m, f.ct, storeID, up, in); err == nil {
		t.Fatal("a Confirm error fails the create")
	}
	if n := f.count(`SELECT count(*) FROM catalog.products WHERE title = '回滾'`); n != 0 {
		t.Fatalf("the product write rolled back with the Confirm error: %d", n)
	}
	f.media.FailConfirm = nil

	p := f.create(storeID, acct, in)
	in.Title = "新名稱"
	in.Gallery = nil
	f.media.FailMarkDeleted = errors.New("mark down")
	if _, err := updateP(f.m, f.ct, storeID, up, p.ID, in); err == nil {
		t.Fatal("a MarkDeleted error fails the update")
	}
	got, _ := f.m.Product(f.ct, storeID, p.ID)
	if got.Title != "回滾" || len(got.Gallery) != 1 {
		t.Fatalf("the update rolled back with the MarkDeleted error: %+v", got)
	}
}

func TestHashtagsUseThePlatformNormalization(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("標籤")
	in.Hashtags = []string{"  #Fruit ", "FRUIT", "有機", "Org"}
	p := f.create(storeID, acct, in)
	wantTags, err := hashtag.RequireSet(in.Hashtags)
	if err != nil {
		t.Fatal(err)
	}
	var got []hashtag.Tag
	for _, h := range p.Hashtags {
		got = append(got, hashtag.Tag{Name: h.Name, Display: h.Display})
	}
	if !slices.Equal(got, wantTags) || got[0].Name != "fruit" || got[0].Display != "Fruit" {
		t.Fatalf("got %+v want %+v", got, wantTags)
	}
	var names []string
	rows, err := f.d.Pool().Query(f.ct, `SELECT name FROM catalog.product_hashtags WHERE product_id = $1 ORDER BY position`, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if !slices.Equal(names, []string{"fruit", "有機", "org"}) {
		t.Fatalf("%v", names)
	}
	in.Hashtags = []string{"a b"}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, in); !errors.Is(err, ErrInvalidInput) || !errors.Is(err, hashtag.ErrInvalidChars) {
		t.Fatalf("an invalid tag: %v", err)
	}
}

func TestSearchableTextAssembly(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("山藥")
	in.Description = []Block{
		{Kind: BlockParagraph, Text: "產地直送"},
		{Kind: BlockList, Items: []string{"無農藥"}},
		{Kind: BlockTable, Rows: [][]string{{"重量", "600g"}}},
	}
	in.Hashtags = []string{"#Yam"}
	p := f.create(storeID, acct, in)
	var text, catName string
	if err := f.d.Pool().QueryRow(f.ct, `SELECT p.searchable_text, COALESCE(c.name ->> 'en', c.name ->> 'zh-TW') FROM catalog.products p JOIN catalog.categories c ON c.id = p.category_id WHERE p.id = $1`, p.ID).Scan(&text, &catName); err != nil {
		t.Fatal(err)
	}
	want := "山藥 產地直送 無農藥 重量 600g yam " + catName
	if text != want {
		t.Fatalf("searchable_text = %q, want %q", text, want)
	}
}

func TestPublicListOnlyActiveProductsOfExposableStores(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	okStore, okAcct := f.store()
	badStore, badAcct := f.store()

	visible := f.create(okStore, okAcct, f.input("可見"))
	f.activate(okStore, visible.ID)
	draft := f.create(okStore, okAcct, f.input("草稿"))
	archived := f.create(okStore, okAcct, f.input("下架"))
	f.activate(okStore, archived.ID)
	if err := setStatusP(f.m, f.ct, okStore, archived.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	deleted := f.create(okStore, okAcct, f.input("已刪除"))
	f.activate(okStore, deleted.ID)
	if err := f.m.DeleteProduct(f.ct, okStore, deleted.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	suspended := f.create(badStore, badAcct, f.input("停權店商品"))
	f.activate(badStore, suspended.ID)
	f.setExposable(badStore, false)

	page, err := f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{}, "", nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.ids(page); !slices.Equal(got, []ids.ProductID{visible.ID}) {
		t.Fatalf("public list must hold only ACTIVE products of exposable stores, got %v (visible %v)", got, visible.ID)
	}
	if _, err := f.m.PublicProduct(f.ct, suspended.ID, f.clock()); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("a suspended store's product is not publicly readable: %v", err)
	}
	if _, err := f.m.PublicProduct(f.ct, draft.ID, f.clock()); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("a draft is not publicly readable: %v", err)
	}
	if got, err := f.m.PublicProduct(f.ct, visible.ID, f.clock()); err != nil || got.ID != visible.ID {
		t.Fatalf("%v", err)
	}

	f.setExposable(badStore, true)
	page, _ = f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{}, "", nil, 50)
	if len(page.Items) != 2 {
		t.Fatalf("an exposable store's active product appears again: %v", f.ids(page))
	}
	cat := f.leaf()
	page, _ = f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{CategoryIDs: []ids.CategoryID{cat}}, "", nil, 50)
	if len(page.Items) != 2 {
		t.Fatalf("category filter: %v", f.ids(page))
	}
	other := ids.New[ids.CategoryID](uuid.NewV7)
	if page, _ = f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{CategoryIDs: []ids.CategoryID{other}}, "", nil, 50); len(page.Items) != 0 {
		t.Fatalf("another category: %v", f.ids(page))
	}
}

func TestSellerListIsUnfilteredByStatusAndExposure(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	other, otherAcct := f.store()
	a := f.create(storeID, acct, f.input("草稿"))
	b := f.create(storeID, acct, f.input("上架"))
	f.activate(storeID, b.ID)
	c := f.create(storeID, acct, f.input("下架"))
	f.activate(storeID, c.ID)
	if err := setStatusP(f.m, f.ct, storeID, c.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	gone := f.create(storeID, acct, f.input("刪除"))
	if err := f.m.DeleteProduct(f.ct, storeID, gone.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	foreign := f.create(other, otherAcct, f.input("別家"))
	f.setExposable(storeID, false)

	page, err := f.m.ListSellerProducts(f.ct, storeID, SellerFilter{}, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	got := f.ids(page)
	if len(got) != 3 || !slices.Contains(got, a.ID) || !slices.Contains(got, b.ID) || !slices.Contains(got, c.ID) || slices.Contains(got, foreign.ID) {
		t.Fatalf("the seller sees all of their non-deleted products, whatever the status or exposure: %v", got)
	}
	if _, err := f.m.Product(f.ct, storeID, foreign.ID); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("another store's product: %v", err)
	}
}

func TestListPaginationWalksEveryProductOnce(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	var all []ids.ProductID
	for i := range 5 {
		p := f.create(storeID, acct, f.input("p"+string(rune('a'+i))))
		f.activate(storeID, p.ID)
		all = append(all, p.ID)
		f.advance(time.Minute)
	}
	walk := func(list func(after *ListCursor) (ProductPage, error)) []ids.ProductID {
		var seen []ids.ProductID
		var after *ListCursor
		for range 10 {
			page, err := list(after)
			if err != nil {
				t.Fatal(err)
			}
			seen = append(seen, f.ids(page)...)
			if page.Next == nil {
				return seen
			}
			after = page.Next
		}
		t.Fatal("pagination did not end")
		return nil
	}
	pub := walk(func(after *ListCursor) (ProductPage, error) {
		return f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{}, "", after, 2)
	})
	own := walk(func(after *ListCursor) (ProductPage, error) {
		return f.m.ListSellerProducts(f.ct, storeID, SellerFilter{}, after, 2)
	})
	for name, seen := range map[string][]ids.ProductID{"public": pub, "seller": own} {
		if len(seen) != len(all) {
			t.Fatalf("%s: %d of %d", name, len(seen), len(all))
		}
		for _, id := range all {
			if !slices.Contains(seen, id) {
				t.Fatalf("%s misses %v", name, id)
			}
		}
		if seen[0] != all[len(all)-1] {
			t.Fatalf("%s: newest first", name)
		}
	}
}

func TestOnlyLeafCategoriesAcceptedOnWrite(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	var top ids.CategoryID
	if err := f.d.Pool().QueryRow(f.ct, `SELECT id FROM catalog.categories WHERE parent_id IS NULL LIMIT 1`).Scan(&top); err != nil {
		t.Fatal(err)
	}
	in := f.input("分類")
	in.CategoryID = top
	if _, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a top-level group takes no products: %v", err)
	}
}

func (f *productFixture) waitBlockedBy(pid int, done <-chan error) {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			f.t.Fatalf("the call finished (err=%v) without waiting for the lock held by backend %d", err, pid)
		default:
		}
		if f.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid))`, pid) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("no session blocked on a lock held by backend %d", pid)
}

func (f *productFixture) lockedNow(query string, args ...any) bool {
	f.t.Helper()
	tx, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.ct) }()
	_, err = tx.Exec(f.ct, query, args...)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return false
}

func TestUpdateLocksExistingSkusInAscendingIdOrderWhateverTheInputOrder(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("鎖順序")
	in.Axes = colorSize()
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 100}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 200}}
	p := f.create(storeID, acct, in)
	lo, hi := p.Skus[0], p.Skus[1]
	if lo.ID.String() > hi.ID.String() {
		lo, hi = hi, lo
	}
	holder, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(f.ct) }()
	if _, err := holder.Exec(f.ct, `SELECT id FROM catalog.product_skus WHERE id = $1 FOR UPDATE`, lo.ID); err != nil {
		t.Fatal(err)
	}
	var holderPID int
	if err := holder.QueryRow(f.ct, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatal(err)
	}
	reversed := f.input("鎖順序")
	reversed.Axes = colorSize()
	reversed.Skus = nil
	byID := map[ids.SkuID]Sku{lo.ID: lo, hi.ID: hi}
	for _, id := range []ids.SkuID{hi.ID, lo.ID} {
		k := byID[id]
		reversed.Skus = append(reversed.Skus, SkuInput{Currency: "TWD", Option1: k.Option1, Option2: k.Option2, Price: k.Price + 1})
	}
	done := make(chan error, 1)
	go func() {
		_, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, reversed)
		done <- err
	}()
	f.waitBlockedBy(holderPID, done)
	if f.lockedNow(`SELECT id FROM catalog.product_skus WHERE id = $1 FOR UPDATE NOWAIT`, hi.ID) {
		t.Error("Update locked the larger sku id before the smaller one")
	}
	if err := holder.Rollback(f.ct); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got, err := f.m.Product(f.ct, storeID, p.ID)
	if err != nil || len(got.Skus) != 2 {
		t.Fatalf("%v %+v", err, got.Skus)
	}
}

func TestUpdateAndMultiSkuDeductDoNotDeadlock(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("並行")
	in.Axes = colorSize()
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "紅", Option2: "S", Price: 100, StockQty: 1000}, {Currency: "TWD", Option1: "藍", Option2: "M", Price: 200, StockQty: 1000}}
	p := f.create(storeID, acct, in)
	f.activate(storeID, p.ID)
	a, b := p.Skus[0], p.Skus[1]
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			up := f.input("並行")
			up.Axes = colorSize()
			up.Skus = []SkuInput{{Currency: "TWD", Option1: b.Option1, Option2: b.Option2, Price: int64(300 + i)}, {Currency: "TWD", Option1: a.Option1, Option2: a.Option2, Price: int64(100 + i)}}
			if i%2 == 1 {
				up.Skus[0], up.Skus[1] = up.Skus[1], up.Skus[0]
			}
			if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, up); err != nil {
				t.Errorf("update: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := f.m.DeductStock(f.ct, fmt.Sprintf("d%d", i), items(b.ID, 1, items(a.ID, 1)...)); err != nil {
				t.Errorf("deduct: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestReadIsOneSnapshotWhileAWriteCommitsBetweenItsParts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("快照")
	in.Description = []Block{{Kind: BlockParagraph, Text: "說明"}, {Kind: BlockImage, Image: &Image{Token: "snap-d1"}}}
	p := f.create(storeID, acct, in)
	gate := &readGate{reached: make(chan struct{}), release: make(chan struct{})}
	defer gate.open()
	d2, err := db.Open(f.ct, db.Config{URL: f.d.Pool().Config().ConnConfig.ConnString(), MaxConns: 2, ConnectRetryBudget: 10 * time.Second, Tracer: gate})
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	reader := newModule(f.deps(d2, f.media))
	type result struct {
		p   Product
		err error
	}
	done := make(chan result, 1)
	go func() {
		got, err := reader.Product(f.ct, storeID, p.ID)
		done <- result{got, err}
	}()
	select {
	case <-gate.reached:
	case r := <-done:
		t.Fatalf("the read finished without passing the gate: %v", r.err)
	case <-time.After(30 * time.Second):
		t.Fatal("the read never reached the gate")
	}
	w, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Rollback(f.ct) }()
	if _, err := w.Exec(f.ct, `DELETE FROM catalog.product_images WHERE product_id = $1`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Exec(f.ct, `UPDATE catalog.products SET description = '[]'::jsonb WHERE id = $1`, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(f.ct); err != nil {
		t.Fatal(err)
	}
	gate.open()
	r := <-done
	if r.err != nil {
		t.Fatalf("a read overlapping a write must see one version: %v", r.err)
	}
	if len(r.p.Description) != 2 || len(r.p.Gallery) != 1 {
		t.Fatalf("the read began before the write committed, want the whole old version: description=%d gallery=%d", len(r.p.Description), len(r.p.Gallery))
	}
}

type readGate struct {
	reached chan struct{}
	release chan struct{}
	once    sync.Once
	opened  sync.Once
}

type gateKey struct{}

func (g *readGate) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "name: GetOwnProduct") {
		return context.WithValue(ctx, gateKey{}, true)
	}
	return ctx
}

func (g *readGate) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if ctx.Value(gateKey{}) == nil {
		return
	}
	g.once.Do(func() { close(g.reached) })
	<-g.release
}

func (g *readGate) open() { g.opened.Do(func() { close(g.release) }) }

func TestDeleteProductMakesItsSkusUndeductibleButRestorable(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("刪除庫存")
	in.Skus = []SkuInput{{Currency: "TWD", Price: 100, StockQty: 10}}
	p := f.create(storeID, acct, in)
	f.activate(storeID, p.ID)
	sku := p.Skus[0].ID
	if err := f.m.DeductStock(f.ct, "before-delete", items(sku, 3)); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteProduct(f.ct, storeID, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeductStock(f.ct, "after-delete", items(sku, 1)); !errors.Is(err, ErrSkuNotFound) {
		t.Fatalf("deduct after the product was deleted: %v", err)
	}
	if err := f.m.AdjustStock(f.ct, storeID, sku, 1, nil); !errors.Is(err, ErrSkuNotFound) {
		t.Fatalf("adjust after the product was deleted: %v", err)
	}
	if err := f.m.RestoreStock(f.ct, "restore", "before-delete", nil); err != nil {
		t.Fatalf("restoring an earlier deduction still works: %v", err)
	}
	var qty int
	if err := f.d.Pool().QueryRow(f.ct, `SELECT stock_qty FROM catalog.product_skus WHERE id = $1`, sku).Scan(&qty); err != nil || qty != 10 {
		t.Fatalf("qty=%d err=%v", qty, err)
	}
}

type confirmProbe struct {
	*mediatest.Fake
	f         *productFixture
	productID ids.ProductID
	calls     int
	lockedAt  int
}

func (c *confirmProbe) Confirm(ctx context.Context, u media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error) {
	c.calls++
	if c.f.lockedNow(`SELECT id FROM catalog.products WHERE id = $1 FOR UPDATE NOWAIT`, c.productID) {
		c.lockedAt++
	}
	return c.Fake.Confirm(ctx, u, token, want)
}

func TestUpdateConfirmsNewImagesBeforeLockingTheProductRow(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("確認順序"))
	probe := &confirmProbe{Fake: f.media, f: f, productID: p.ID}
	m := newModule(f.deps(f.d, probe))
	in := f.input("確認順序")
	in.Gallery = []Image{{Token: "probe-new"}}
	if _, err := updateP(m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, in); err != nil {
		t.Fatal(err)
	}
	if probe.calls != 1 || probe.lockedAt != 0 {
		t.Fatalf("confirm calls=%d, of which with the product row already locked=%d", probe.calls, probe.lockedAt)
	}
}

func TestPublicSummaryCarriesTheSkuOnlyForSingleSkuProducts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	single := f.create(storeID, acct, f.input("單一規格"))
	f.activate(storeID, single.ID)
	multiIn := f.input("兩個規格")
	multiIn.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M"}}}
	multiIn.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 120}}
	multi := f.create(storeID, acct, multiIn)
	f.activate(storeID, multi.ID)
	shrinkIn := f.input("縮成一個規格")
	shrinkIn.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M"}}}
	shrinkIn.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 100}}
	shrink := f.create(storeID, acct, shrinkIn)
	kept := shrink.Skus[0]
	shrunk := f.input("縮成一個規格")
	shrunk.Axes = []Axis{{Name: "尺寸", Values: []string{kept.Option1}}}
	shrunk.Skus = []SkuInput{{Currency: "TWD", Option1: kept.Option1, Price: 100}}
	shrunk.Gallery = nil
	for _, g := range shrink.Gallery {
		shrunk.Gallery = append(shrunk.Gallery, Image{AssetID: g.AssetID, Alt: g.Alt})
	}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, shrink.ID, shrunk); err != nil {
		t.Fatal(err)
	}
	f.activate(storeID, shrink.ID)
	want := map[ids.ProductID]*ids.SkuID{single.ID: &single.Skus[0].ID, multi.ID: nil, shrink.ID: &kept.ID}

	check := func(source string, got map[ids.ProductID]*ids.SkuID) {
		t.Helper()
		for id, w := range want {
			g, ok := got[id]
			if !ok {
				t.Fatalf("%s: product %v missing", source, id)
			}
			if (g == nil) != (w == nil) || (g != nil && *g != *w) {
				t.Fatalf("%s: product %v single SKU = %v, want %v", source, id, g, w)
			}
		}
	}
	page, err := f.m.ListPublicProducts(f.ct, f.clock(), PublicFilter{}, "", nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[ids.ProductID]*ids.SkuID{}
	for _, s := range page.Items {
		listed[s.ID] = s.SingleSkuID
	}
	check("ListPublicProducts", listed)
	cards, err := f.m.ProductCards(f.ct, f.clock(), []ids.ProductID{single.ID, multi.ID, shrink.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	carded := map[ids.ProductID]*ids.SkuID{}
	for id, c := range cards {
		carded[id] = c.SingleSkuID
	}
	check("ProductCards", carded)
}
