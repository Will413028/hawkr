//go:build integration

package catalog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type restockBuyer struct {
	account ids.AccountID
	id      ids.BuyerID
}

func (f *productFixture) buyer() restockBuyer {
	f.t.Helper()
	account, err := sellerfixture.NewAccount(f.ct, f.d, f.clock())
	if err != nil {
		f.t.Fatal(err)
	}
	var id ids.BuyerID
	if err := f.d.Pool().QueryRow(f.ct, `SELECT buyer_id FROM buyer.buyers WHERE account_id = $1`, account).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return restockBuyer{account: account, id: id}
}

func (f *productFixture) subscribe(buyerID ids.BuyerID, product ids.ProductID, sku ids.SkuID) {
	f.t.Helper()
	if err := f.m.SubscribeRestock(f.ct, buyerID, product, sku); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) subscriptions(where string, args ...any) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM catalog.restock_subscriptions WHERE `+where, args...)
}

func (f *productFixture) listed(buyerID ids.BuyerID) []Restock {
	f.t.Helper()
	page, err := f.m.ListRestock(f.ct, RestockListInput{BuyerID: buyerID})
	if err != nil {
		f.t.Fatal(err)
	}
	return page.Items
}

func (f *productFixture) subscribed(buyerID ids.BuyerID, product ids.ProductID) bool {
	f.t.Helper()
	got, err := f.m.BatchCheckRestock(f.ct, buyerID, []ids.ProductID{product})
	if err != nil {
		f.t.Fatal(err)
	}
	return got[product]
}

func (f *productFixture) hold(account ids.AccountID) (lift func()) {
	f.t.Helper()
	registry := preservation.New(preservation.Deps{DB: f.d, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(account), holder, preservation.Indefinite())
	}); err != nil {
		f.t.Fatal(err)
	}
	return func() {
		f.t.Helper()
		if err := f.d.InTx(f.ct, func(ctx context.Context) error {
			return registry.ReleaseSubjectExcept(ctx, preservation.Account(account), holder.Kind, nil)
		}); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *productFixture) release(b restockBuyer) {
	f.t.Helper()
	f.exec(`UPDATE buyer.buyers SET erasable_at = $2 WHERE buyer_id = $1`, b.id, f.clock())
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return f.m.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: b.id, AccountID: b.account, OccurredAt: f.clock()})
	}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) twoSizes(storeID ids.StoreID, acct ids.AccountID) (Product, ids.SkuID, ids.SkuID) {
	f.t.Helper()
	in := f.input("兩個尺寸")
	in.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M"}}}
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 100}}
	p := f.create(storeID, acct, in)
	f.activate(storeID, p.ID)
	f.clearQueues()
	return p, p.Skus[0].ID, p.Skus[1].ID
}

func TestRestockNotifiesEverySubscriberExactlyOncePerSKU(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, small, medium := f.twoSizes(storeID, acct)
	first, second := f.buyer(), f.buyer()
	f.subscribe(first.id, p.ID, small)
	f.subscribe(first.id, p.ID, small)
	f.subscribe(second.id, p.ID, small)
	f.subscribe(second.id, p.ID, medium)

	f.setStock(storeID, small, 5, 0)
	f.cycle()
	f.arm(small)
	f.drain()

	got := map[ids.BuyerID]int{}
	ids := map[uuid.UUID]bool{}
	for _, event := range f.rn.notified {
		if event.SKUID != small || event.ProductID != p.ID || event.ProductName != "兩個尺寸" || !event.OccurredAt.Equal(f.clock()) {
			t.Fatalf("event=%+v", event)
		}
		got[event.BuyerID]++
		ids[event.EventID] = true
	}
	if len(got) != 2 || got[first.id] != 1 || got[second.id] != 1 || len(ids) != 2 {
		t.Fatalf("notifications=%v", got)
	}
	if f.subscriptions(`sku_id = $1`, small) != 0 || f.subscriptions(`sku_id = $1`, medium) != 1 {
		t.Fatal("only the notified SKU's subscriptions are consumed")
	}
	if f.subscribed(first.id, p.ID) || !f.subscribed(second.id, p.ID) {
		t.Fatal("batch check reports a product while any of its SKUs is still subscribed")
	}
}

func TestRestockNotificationBatchesCommitSeparatelyWithTheirEvents(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "分批", 0, true)
	const subscribers = 2*model.MaxRestockBatch + 5
	f.exec(`INSERT INTO catalog.restock_subscriptions (buyer_id, sku_id, product_id, created_at) SELECT ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, $1, $2, $3 FROM generate_series(1, $4::int) g`, sku, p.ID, f.clock(), subscribers)
	f.setStock(storeID, sku, 5, 0)
	f.drain()
	f.advance(time.Hour)

	calls := 0
	f.rn.onNotify = func() {
		calls++
		if calls == model.MaxRestockBatch+1 {
			f.rn.failNotify = errors.New("intake down")
		}
	}
	f.drain()
	if got := f.subscriptions(`sku_id = $1`, sku); got != subscribers-model.MaxRestockBatch {
		t.Fatalf("the first batch commits and the failed batch rolls back with its events: %d left", got)
	}

	f.rn.onNotify, f.rn.failNotify = nil, nil
	f.advance(time.Hour)
	f.drain()
	if got := f.subscriptions(`sku_id = $1`, sku); got != 0 {
		t.Fatalf("the retry notifies the rest, %d left", got)
	}
}

func TestRestockBatchWithoutProgressFails(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "無進展", 0, true)
	free, locked := f.buyer(), f.buyer()
	f.subscribe(free.id, p.ID, sku)
	f.subscribe(locked.id, p.ID, sku)
	f.setStock(storeID, sku, 5, 0)
	f.drain()
	f.advance(time.Hour)

	tx, err := f.d.Pool().Begin(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.ct) }()
	if _, err := tx.Exec(f.ct, `SELECT 1 FROM catalog.restock_subscriptions WHERE buyer_id = $1 FOR UPDATE`, locked.id); err != nil {
		t.Fatal(err)
	}
	f.drain()
	if r := f.row("restock_queue", sku); r.LastError == nil || !strings.Contains(*r.LastError, "沒有進展") || r.Attempts != 1 {
		t.Fatalf("a batch that makes no progress is a failure, not a spin: %+v", r)
	}
	if len(f.rn.notified) != 1 {
		t.Fatalf("notified=%v", f.rn.skus())
	}
}

func TestClosedBuyersAreNeitherNotifiedNorListedAndCannotSubscribe(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "關閉買家", 0, true)
	open, closed := f.buyer(), f.buyer()
	f.subscribe(open.id, p.ID, sku)
	f.subscribe(closed.id, p.ID, sku)
	if err := f.buyers.CloseForDeletion(f.ct, closed.id); err != nil {
		t.Fatal(err)
	}
	if len(f.listed(closed.id)) != 0 {
		t.Fatal("a closed buyer's list is empty")
	}
	if err := f.m.SubscribeRestock(f.ct, closed.id, p.ID, sku); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("subscribe by a closed buyer: %v", err)
	}
	if err := f.m.UnsubscribeRestock(f.ct, closed.id, sku); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("unsubscribe by a closed buyer: %v", err)
	}
	f.setStock(storeID, sku, 5, 0)
	f.cycle()
	if len(f.rn.notified) != 1 || f.rn.notified[0].BuyerID != open.id {
		t.Fatalf("notified=%+v", f.rn.notified)
	}
	if f.subscriptions(`buyer_id = $1`, closed.id) != 1 {
		t.Fatal("closing keeps the subscription until the buyer is erasable")
	}
}

func TestSubscribeRejectsSKUsThatCannotBeSubscribed(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "檢查", 0, true)
	other, _ := f.stocked(storeID, acct, "別的商品", 0, true)
	gone, goneSKU := f.stocked(storeID, acct, "已刪", 0, true)
	if err := f.m.DeleteProduct(f.ct, storeID, gone.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	b := f.buyer()
	cases := map[string]struct {
		product ids.ProductID
		sku     ids.SkuID
	}{
		"unknown SKU":   {p.ID, ids.New[ids.SkuID](uuid.NewV7)},
		"wrong product": {other.ID, sku},
		"deleted SKU":   {gone.ID, goneSKU},
	}
	for name, c := range cases {
		if err := f.m.SubscribeRestock(f.ct, b.id, c.product, c.sku); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if f.subscriptions(`true`) != 0 {
		t.Fatal("a rejected subscription leaves no row")
	}
}

func TestRestockListPagesNewestFirst(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	b := f.buyer()
	var skus []ids.SkuID
	for _, name := range []string{"一", "二", "三"} {
		p, sku := f.stocked(storeID, acct, name, 0, true)
		f.advance(time.Minute)
		f.subscribe(b.id, p.ID, sku)
		skus = append(skus, sku)
	}
	var got []ids.SkuID
	var cursor *RestockCursor
	for {
		page, err := f.m.ListRestock(f.ct, RestockListInput{BuyerID: b.id, PageSize: 1, After: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			got = append(got, item.SKUID)
		}
		if cursor = page.Next; cursor == nil {
			break
		}
	}
	slices.Reverse(skus)
	if !slices.Equal(got, skus) {
		t.Fatalf("got %v want %v", got, skus)
	}
	if err := f.m.UnsubscribeRestock(f.ct, b.id, skus[0]); err != nil {
		t.Fatal(err)
	}
	if len(f.listed(b.id)) != 2 {
		t.Fatal("unsubscribe removes one SKU")
	}
}

func TestDeletedSKUSubscriptionsAreHiddenAtOnceAndRemovedBySweepUnlessHeld(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, small, medium := f.twoSizes(storeID, acct)
	gone, goneSKU := f.stocked(storeID, acct, "整個刪除", 0, true)
	held, free := f.buyer(), f.buyer()
	for _, b := range []restockBuyer{held, free} {
		f.subscribe(b.id, p.ID, small)
		f.subscribe(b.id, gone.ID, goneSKU)
	}
	f.subscribe(free.id, p.ID, medium)
	keep := f.input("兩個尺寸")
	keep.Axes = []Axis{{Name: "尺寸", Values: []string{"M"}}}
	keep.Skus = []SkuInput{{Currency: "TWD", Option1: "M", Price: 100}}
	keep.Gallery = p.Gallery
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, keep); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteProduct(f.ct, storeID, gone.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if f.subscriptions(`true`) != 5 {
		t.Fatal("deleting a SKU does not touch subscriptions in the delete transaction")
	}
	if items := f.listed(free.id); len(items) != 1 || items[0].SKUID != medium {
		t.Fatalf("deleted SKUs are hidden before the sweep: %+v", items)
	}
	if len(f.listed(held.id)) != 0 || f.subscribed(held.id, p.ID) || f.subscribed(free.id, gone.ID) || !f.subscribed(free.id, p.ID) {
		t.Fatal("batch check ignores deleted SKUs")
	}

	lift := f.hold(held.account)
	n, err := f.m.SweepDeletedSKUs(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || f.subscriptions(`buyer_id = $1`, held.id) != 2 || f.subscriptions(`buyer_id = $1`, free.id) != 1 || f.subscriptions(`sku_id = $1`, medium) != 1 {
		t.Fatalf("swept %d, held rows %d, free rows %d", n, f.subscriptions(`buyer_id = $1`, held.id), f.subscriptions(`buyer_id = $1`, free.id))
	}
	lift()
	if n, err = f.m.SweepDeletedSKUs(f.ct); err != nil || n != 2 || f.subscriptions(`buyer_id = $1`, held.id) != 0 {
		t.Fatalf("after the hold is lifted: %d, %v", n, err)
	}
}

func TestDeletedSKUSweepGoesPastABatchOfHeldSubscriptions(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "大量", 0, true)
	held := f.buyer()
	lift := f.hold(held.account)
	defer lift()
	f.subscribe(held.id, p.ID, sku)
	for range model.MaxRestockBatch + 5 {
		f.subscribe(f.buyer().id, p.ID, sku)
	}
	if err := f.m.DeleteProduct(f.ct, storeID, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	n, err := f.m.SweepDeletedSKUs(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != model.MaxRestockBatch+5 || f.subscriptions(`true`) != 1 {
		t.Fatalf("swept %d, left %d", n, f.subscriptions(`true`))
	}
}

func TestErasableBuyerSubscriptionsArePurgedUnlessHeld(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "放行", 0, true)
	leaving, staying := f.buyer(), f.buyer()
	f.subscribe(leaving.id, p.ID, sku)
	f.subscribe(staying.id, p.ID, sku)
	if err := f.buyers.CloseForDeletion(f.ct, leaving.id); err != nil {
		t.Fatal(err)
	}
	if len(f.jobs.purges) != 0 || f.subscriptions(`buyer_id = $1`, leaving.id) != 1 {
		t.Fatal("closing alone purges nothing")
	}
	f.release(leaving)
	if !slices.Equal(f.jobs.purges, []ids.BuyerID{leaving.id}) || f.subscriptions(`buyer_id = $1`, leaving.id) != 1 {
		t.Fatalf("the release only enqueues the purge: %v", f.jobs.purges)
	}
	lift := f.hold(leaving.account)
	if err := f.m.PurgeRestockBuyer(f.ct, leaving.id); err != nil || f.subscriptions(`buyer_id = $1`, leaving.id) != 1 {
		t.Fatalf("a held buyer keeps the subscription: %v", err)
	}
	lift()
	if err := f.m.PurgeRestockBuyer(f.ct, leaving.id); err != nil {
		t.Fatal(err)
	}
	if f.subscriptions(`buyer_id = $1`, leaving.id) != 0 || f.subscriptions(`buyer_id = $1`, staying.id) != 1 {
		t.Fatal("only the released buyer is purged")
	}
}

func TestBuyerPurgeSweepCatchesLostJobsAndRowsWrittenAfterClosing(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "補掃", 0, true)
	leaving, staying := f.buyer(), f.buyer()
	f.subscribe(staying.id, p.ID, sku)
	if err := f.buyers.CloseForDeletion(f.ct, leaving.id); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE buyer.buyers SET erasable_at = $2 WHERE buyer_id = $1`, leaving.id, f.clock())
	f.exec(`INSERT INTO catalog.restock_subscriptions (buyer_id, sku_id, product_id, created_at) VALUES ($1, $2, $3, $4)`, leaving.id, sku, p.ID, f.clock())

	n, err := f.m.SweepRestockBuyerPurge(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || !slices.Equal(f.jobs.purges, []ids.BuyerID{leaving.id}) {
		t.Fatalf("swept %d, jobs %v", n, f.jobs.purges)
	}
	if err := f.m.PurgeRestockBuyer(f.ct, leaving.id); err != nil {
		t.Fatal(err)
	}
	if f.subscriptions(`true`) != 1 {
		t.Fatal("the late row is gone, the live buyer's stays")
	}
}
