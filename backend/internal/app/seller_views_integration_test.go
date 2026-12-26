//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type countedProducts struct {
	sellerProducts
	calls atomic.Int32
}

func (c *countedProducts) StoreIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	c.calls.Add(1)
	return c.sellerProducts.StoreIDs(ctx, ids)
}

func TestLoggedInProductViewSucceedsWithoutProductServiceAndIsRolledUpLater(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, twtime.Taipei)
	clock := func() time.Time { return now }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: logger})
	buyers := buyer.New(buyer.Deps{Media: &media.Module{}, SKUs: catalogSKUGuard{catalog.NewReader(d, time.Now)}, Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: logger})
	products := &countedProducts{sellerProducts: sellerProducts{catalog: catalog.NewReader(d, clock)}}
	sellers := seller.New(seller.Deps{
		Calendar: bizcalendar.New(d, adminaudit.New(d, clock)), ContentMatch: contentmatch.New(d, clock, uuid.NewV7),
		DB: d, Events: bus, Jobs: queue, Identity: accounts, Media: newTestMedia(t, d, queue, logger), KYCMAC: sealtest.MAC(t),
		ProductStores: products, Registry: seller.NewRegistry(newTestRegistry(t)), Now: clock, Logger: logger,
		Payment: newPayment(d, bus, queue, newInbox(d, queue, logger), paymenttest.Provider(paymenttest.NewFake()), nil, accounts, logger),
	})
	if _, err := d.Pool().Exec(ctx, "ALTER TABLE catalog.products RENAME TO products_unavailable"); err != nil {
		t.Fatal(err)
	}
	subscribeSellerViews(bus, sellers)

	var ids []int64
	for range 5 {
		var id int64
		if err := d.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	buyerAccount, sellerAccount := ids[4], ids[2]
	for i, id := range []int64{ids[0], ids[1], ids[3]} {
		if _, err := sellers.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: id, StoreName: "別家" + string(rune('甲'+i)), ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: buyerAccount, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
	profile, err := buyers.Profile(ctx, buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sellers.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: sellerAccount, StoreName: "範例小農", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}})
	if err != nil {
		t.Fatal(err)
	}
	if store.StoreID == sellerAccount || store.StoreID == profile.BuyerID || store.StoreID == buyerAccount || profile.BuyerID == buyerAccount {
		t.Fatalf("fixture must keep store_id %d, seller account %d, buyer_id %d and buyer account %d apart", store.StoreID, sellerAccount, profile.BuyerID, buyerAccount)
	}

	productA, productB := uuid.NewV7(), uuid.NewV7()
	for _, productID := range []uuid.UUID{productA, productA, productB} {
		if err := buyers.RecordVisit(ctx, profile.BuyerID, productID); err != nil {
			t.Fatalf("visit failed while the product service is down: %v", err)
		}
	}
	if calls := products.calls.Load(); calls != 0 {
		t.Fatalf("the visit path called the product service %d times, want 0", calls)
	}
	var events int
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM seller.product_view_events WHERE processed_at IS NULL").Scan(&events); err != nil || events != 3 {
		t.Fatalf("pending events=%d err=%v, want 3", events, err)
	}
	if _, err := sellers.RollupProductViews(ctx); err == nil {
		t.Fatal("rollup swallowed the product service error")
	}
	first, last := time.Date(2026, 10, 1, 0, 0, 0, 0, twtime.Taipei), time.Date(2026, 10, 8, 0, 0, 0, 0, twtime.Taipei)
	if views, err := sellers.ProductViewsBetween(ctx, store.StoreID, first, last); err != nil || views != 0 {
		t.Fatalf("views=%d err=%v before the rollup succeeds", views, err)
	}
	if _, err := d.Pool().Exec(ctx, "ALTER TABLE catalog.products_unavailable RENAME TO products"); err != nil {
		t.Fatal(err)
	}
	for _, productID := range []uuid.UUID{productA, productB} {
		if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at)
			SELECT $1, $2, id, '瀏覽商品', 'DRAFT', 100, 100, 'TWD', now(), now() FROM catalog.categories ORDER BY id LIMIT 1`, productID, store.StoreID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := sellers.RollupProductViews(ctx); err != nil || n != 3 {
		t.Fatalf("rollup n=%d err=%v", n, err)
	}
	views, err := sellers.ProductViewsBetween(ctx, store.StoreID, first, last)
	if err != nil {
		t.Fatal(err)
	}
	if views != 3 {
		t.Fatalf("store views=%d, want 3", views)
	}
	if views, err = sellers.ProductViewsBetween(ctx, sellerAccount, first, last); err != nil || views != 0 {
		t.Fatalf("account-keyed views=%d err=%v: views must not be keyed by account_id", views, err)
	}
	var day time.Time
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT day FROM seller.product_views_daily WHERE store_id = $1", store.StoreID).Scan(&day); err != nil || day.Format(time.DateOnly) != "2026-10-07" {
		t.Fatalf("day=%v err=%v", day, err)
	}
}
