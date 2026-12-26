//go:build integration

package catalog

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
)

func (f *productFixture) view(productID uuid.UUID, v ProductViewer) {
	f.t.Helper()
	if err := f.m.RecordProductView(f.ct, productID, v); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) views(storeID int64) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM catalog.product_views WHERE store_id = $1`, storeID)
}

func (f *productFixture) activeProduct(storeID, accountID int64, title string) Product {
	f.t.Helper()
	p := f.create(storeID, accountID, f.input(title))
	if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusActive); err != nil {
		f.t.Fatal(err)
	}
	return p
}

var browser = ProductViewer{IP: "203.0.113.7", UserAgent: "Mozilla/5.0"}

func TestRecordProductViewCountsOncePerVisitorPerProductPerTaipeiDay(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()
	p := f.activeProduct(storeID, accountID, "看一次")
	q := f.activeProduct(storeID, accountID, "另一件")
	f.now = time.Date(2026, 12, 1, 15, 59, 0, 0, time.UTC)

	f.view(p.ID, browser)
	f.view(p.ID, browser)
	if got := f.views(storeID); got != 1 {
		t.Fatalf("same visitor, same product, same day: rows=%d, want 1", got)
	}
	want, err := viewerkey.NewStore(viewerkey.Deps{DB: f.d, Now: f.clock}).Key(f.ct, viewerkey.PurposeProductView, p.ID.String(), viewerkey.Visitor{IP: browser.IP, UserAgent: browser.UserAgent})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.count(`SELECT count(*) FROM catalog.product_views WHERE viewer_key = $1 AND product_id = $2`, want.Sum, p.ID); got != 1 {
		t.Fatal("the stored key is not the product-view key of this product and visitor")
	}
	f.view(q.ID, browser)
	f.view(p.ID, ProductViewer{IP: "203.0.113.8", UserAgent: browser.UserAgent})
	f.view(p.ID, ProductViewer{IP: browser.IP, UserAgent: "Other/1.0"})
	if got := f.views(storeID); got != 4 {
		t.Fatalf("another product, IP or User-Agent counts separately: rows=%d, want 4", got)
	}
	f.view(p.ID, ProductViewer{AccountID: 71, IP: browser.IP, UserAgent: browser.UserAgent})
	f.view(p.ID, ProductViewer{AccountID: 71, IP: "198.51.100.1", UserAgent: "Phone/2.0"})
	if got := f.views(storeID); got != 5 {
		t.Fatalf("a signed-in buyer counts once across devices: rows=%d, want 5", got)
	}
	if got := f.count(`SELECT count(*) FROM (SELECT DISTINCT viewer_key FROM catalog.product_views) k`); got != 5 {
		t.Fatalf("viewer keys must not repeat across products: distinct=%d", got)
	}
	f.now = f.now.Add(time.Minute)
	f.view(p.ID, browser)
	if got := f.views(storeID); got != 6 {
		t.Fatalf("the next Taipei day counts again: rows=%d, want 6", got)
	}
	if got := f.count(`SELECT count(*) FROM catalog.product_views WHERE view_day = '2026-12-02'`); got != 1 {
		t.Fatalf("rows on 12/2 = %d, want 1", got)
	}
}

func TestRecordProductViewSkipsTheOwnerBotsAndProductsThatAreNotPublic(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()
	otherStore, _ := f.store()
	p := f.activeProduct(storeID, accountID, "公開")
	draft := f.create(storeID, accountID, f.input("草稿"))
	archived := f.activeProduct(storeID, accountID, "下架")
	if err := setStatusP(f.m, f.ct, storeID, archived.ID, StatusArchived); err != nil {
		t.Fatal(err)
	}
	deleted := f.activeProduct(storeID, accountID, "刪除")
	f.exec(`UPDATE catalog.products SET deleted_at = $2 WHERE id = $1`, deleted.ID, f.now)

	f.view(p.ID, ProductViewer{AccountID: accountID, IP: browser.IP, OwnStoreID: storeID})
	f.view(p.ID, ProductViewer{IP: browser.IP, UserAgent: "Mozilla/5.0 (compatible; Googlebot/2.1)"})
	f.view(p.ID, ProductViewer{UserAgent: browser.UserAgent})
	for _, id := range []uuid.UUID{draft.ID, archived.ID, deleted.ID, uuid.NewV7()} {
		f.view(id, browser)
	}
	f.setExposable(storeID, false)
	f.view(p.ID, browser)
	f.setExposable(storeID, true)
	if got := f.count(`SELECT count(*) FROM catalog.product_views`); got != 0 {
		t.Fatalf("rows=%d, want 0", got)
	}

	f.view(p.ID, ProductViewer{AccountID: 72, IP: browser.IP, OwnStoreID: otherStore})
	if got := f.views(storeID); got != 1 {
		t.Fatalf("another store's owner is an ordinary viewer: rows=%d, want 1", got)
	}
	if err := f.m.RecordProductView(f.ct, uuid.UUID{}, browser); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("nil product ID: %v", err)
	}
}

func TestRecordProductViewDoesNotWaitForASellerSaveInProgress(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, accountID := f.store()
	p := f.activeProduct(storeID, accountID, "存檔中")
	tx, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.ct) }()
	for _, lock := range []struct {
		sql string
		arg any
	}{
		{`SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE`, storeID},
		{`SELECT 1 FROM catalog.products WHERE id = $1 FOR UPDATE`, p.ID},
	} {
		if _, err := tx.Exec(f.ct, lock.sql, lock.arg); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(f.ct, 5*time.Second)
	defer cancel()
	if err := f.m.RecordProductView(ctx, p.ID, browser); err != nil {
		t.Fatalf("a view waited for the seller's transaction: %v", err)
	}
	if got := f.views(storeID); got != 1 {
		t.Fatalf("rows=%d, want 1", got)
	}
}

func (f *productFixture) seedViews(storeID int64, day time.Time, n int) {
	f.t.Helper()
	f.exec(`INSERT INTO catalog.product_views (store_id, view_day, product_id, viewer_key)
		SELECT $1, $2::date, uuidv7(), sha256(convert_to(i::text, 'UTF8')) FROM generate_series(1, $3::int) i`, storeID, day, n)
}

func TestProductViewsBetweenCountsTaipeiDaysHalfOpenPerStore(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	day := time.Date(2026, 2, 2, 0, 0, 0, 0, twtime.Taipei)
	for offset, n := range map[int]int{-1: 1, 0: 2, 1: 4, 2: 8} {
		f.seedViews(5, twtime.Day(day.AddDate(0, 0, offset)), n)
	}
	f.seedViews(6, twtime.Day(day), 16)
	between := func(storeID int64, from, to time.Time) int64 {
		t.Helper()
		n, err := f.m.ProductViewsBetween(f.ct, storeID, from, to)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := between(5, day, day.AddDate(0, 0, 2)); got != 6 {
		t.Fatalf("two days=%d, want 6", got)
	}
	if got := between(5, day.UTC(), day.AddDate(0, 0, 1).UTC()); got != 2 {
		t.Fatalf("one day=%d, want 2", got)
	}
	if got := between(6, day, day.AddDate(0, 0, 2)); got != 16 {
		t.Fatalf("store 6=%d, want 16", got)
	}
	if got := between(5, day.AddDate(0, 0, 30), day.AddDate(0, 0, 40)); got != 0 {
		t.Fatalf("empty range=%d", got)
	}
	next := day.AddDate(0, 0, 1)
	for name, c := range map[string]struct {
		store    int64
		from, to time.Time
	}{
		"store 0": {0, day, next},
		"起點不是午夜":  {5, day.Add(time.Hour), next},
		"終點不是午夜":  {5, day, next.Add(time.Hour)},
		"空期間":     {5, day, day},
		"倒置":      {5, next, day},
	} {
		if _, err := f.m.ProductViewsBetween(f.ct, c.store, c.from, c.to); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPurgeProductViewsRemovesDaysOlderThanSixteenInBatches(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	f.now = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	today := twtime.Day(f.now)
	f.seedViews(5, today.AddDate(0, 0, -16), 2500)
	for _, back := range []int{15, 14, 0} {
		f.seedViews(5, today.AddDate(0, 0, -back), 1)
	}
	n, err := f.m.PurgeProductViews(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2500 {
		t.Fatalf("purged %d, want 2500", n)
	}
	if got := f.views(5); got != 3 {
		t.Fatalf("remaining=%d, want 3", got)
	}
	if got := f.count(`SELECT count(*) FROM catalog.product_views WHERE view_day = $1`, today.AddDate(0, 0, -15)); got != 1 {
		t.Fatalf("the oldest retained day has %d rows, want 1", got)
	}
}

func TestPurgingARetiredStoreRemovesItsViewsOnlyWhenNothingHoldsIt(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	retired, retiredAcct := f.store()
	other, otherAcct := f.store()
	gone := f.activeProduct(retired, retiredAcct, "退場")
	kept := f.activeProduct(other, otherAcct, "留下")
	f.view(gone.ID, browser)
	f.view(kept.ID, browser)
	registry := preservation.New(f.d, f.clock)
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(retired), holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PurgeRetiredStore(f.ct, retired); err != nil {
		t.Fatal(err)
	}
	if got := f.views(retired); got != 1 {
		t.Fatalf("a held store keeps its views: rows=%d", got)
	}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSeller, holder) }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PurgeRetiredStore(f.ct, retired); err != nil {
		t.Fatal(err)
	}
	if got := f.views(retired); got != 0 {
		t.Fatalf("retired store views=%d, want 0", got)
	}
	if got := f.views(other); got != 1 {
		t.Fatalf("another store's views=%d, want 1", got)
	}
}
