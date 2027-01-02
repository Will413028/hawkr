//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestStoreBlockAndUnblockAreIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)

	if changed, err := f.module.UnblockBuyer(ctx, s.StoreID, idfixture.Buyer(31)); err != nil || changed {
		t.Fatalf("解除沒有封鎖的買家要回 false：%v %v", changed, err)
	}
	if changed, err := f.module.BlockBuyer(ctx, s.StoreID, idfixture.Buyer(31)); err != nil || !changed {
		t.Fatalf("第一次封鎖要回 true：%v %v", changed, err)
	}
	if changed, err := f.module.BlockBuyer(ctx, s.StoreID, idfixture.Buyer(31)); err != nil || changed {
		t.Fatalf("重複封鎖要回 false：%v %v", changed, err)
	}
	var rows int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM seller.store_blocks WHERE store_id = $1", s.StoreID).Scan(&rows))
	if rows != 1 {
		t.Fatalf("重複封鎖只有一列：%d", rows)
	}
	if changed, err := f.module.UnblockBuyer(ctx, s.StoreID, idfixture.Buyer(31)); err != nil || !changed {
		t.Fatalf("解除要回 true：%v %v", changed, err)
	}
	if changed, err := f.module.UnblockBuyer(ctx, s.StoreID, idfixture.Buyer(31)); err != nil || changed {
		t.Fatalf("重複解除要回 false：%v %v", changed, err)
	}
	if _, err := f.module.BlockBuyer(ctx, ids.New[ids.StoreID](uuid.NewV7), idfixture.Buyer(31)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("店家不存在要 NotFound：%v", err)
	}
	for _, c := range [][2]uuid.UUID{{uuid.Nil(), idfixture.Store(1).UUID()}, {idfixture.Store(1).UUID(), uuid.Nil()}} {
		if _, err := f.module.BlockBuyer(ctx, ids.From[ids.StoreID](c[0]), ids.From[ids.BuyerID](c[1])); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("非正數的 ID %v：%v", c, err)
		}
	}
}

func TestStoreBlocksAreDirectedAndBatchedPerBuyer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, a := f.open(t)
	_, b := f.open(t)
	_, c := f.open(t)
	buyer := idfixture.Buyer(77)

	if _, err := f.module.BlockBuyer(ctx, a.StoreID, buyer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.BlockBuyer(ctx, c.StoreID, buyer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.BlockBuyer(ctx, b.StoreID, idfixture.Buyer(78)); err != nil {
		t.Fatal(err)
	}
	check := func(storeID ids.StoreID, buyerID ids.BuyerID) bool {
		got, err := f.module.StoreBlocksBuyer(ctx, storeID, buyerID)
		must(t, err)
		return got
	}
	if !check(a.StoreID, buyer) || check(b.StoreID, buyer) || check(a.StoreID, idfixture.Buyer(78)) {
		t.Fatal("只有封鎖了該買家的店成立")
	}
	if check(ids.From[ids.StoreID](buyer.UUID()), ids.From[ids.BuyerID](a.StoreID.UUID())) {
		t.Fatal("店與買家的號碼空間不互換：買家 77 封鎖不是店 77")
	}

	got, err := f.module.StoresBlockingBuyer(ctx, buyer, []ids.StoreID{a.StoreID, b.StoreID, c.StoreID, idfixture.Store(999999)})
	must(t, err)
	if len(got) != 2 || !got[a.StoreID] || !got[c.StoreID] || got[b.StoreID] {
		t.Fatalf("批次要只含封鎖了該買家的店：%v", got)
	}
	if got, err = f.module.StoresBlockingBuyer(ctx, buyer, nil); err != nil || len(got) != 0 {
		t.Fatalf("空輸入是空結果：%v %v", got, err)
	}
	over := make([]ids.StoreID, MaxBatchSize+1)
	for i := range over {
		over[i] = idfixture.Store(int64(i + 1))
	}
	if _, err := f.module.StoresBlockingBuyer(ctx, buyer, over); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("超過批次上限：%v", err)
	}
	if _, err := f.module.StoresBlockingBuyer(ctx, ids.BuyerID{}, []ids.StoreID{idfixture.Store(1)}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("非正數的買家：%v", err)
	}
}

func TestBuyersBlockedByStoreReturnsOnlyThisStoresBlocks(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, a := f.open(t)
	_, b := f.open(t)
	for _, e := range []struct {
		store ids.StoreID
		buyer ids.BuyerID
	}{{a.StoreID, idfixture.Buyer(11)}, {a.StoreID, idfixture.Buyer(13)}, {b.StoreID, idfixture.Buyer(12)}} {
		if _, err := f.module.BlockBuyer(ctx, e.store, e.buyer); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.module.BuyersBlockedByStore(ctx, a.StoreID, []ids.BuyerID{idfixture.Buyer(11), idfixture.Buyer(12), idfixture.Buyer(13), idfixture.Buyer(999999)})
	must(t, err)
	if len(got) != 2 || !got[idfixture.Buyer(11)] || !got[idfixture.Buyer(13)] || got[idfixture.Buyer(12)] {
		t.Fatalf("批次要只含被該店封鎖的買家：%v", got)
	}
	if got, err = f.module.BuyersBlockedByStore(ctx, a.StoreID, nil); err != nil || len(got) != 0 {
		t.Fatalf("空輸入是空結果：%v %v", got, err)
	}
	over := make([]ids.BuyerID, MaxBatchSize+1)
	for i := range over {
		over[i] = idfixture.Buyer(int64(i + 1))
	}
	if _, err := f.module.BuyersBlockedByStore(ctx, a.StoreID, over); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("超過批次上限：%v", err)
	}
	if _, err := f.module.BuyersBlockedByStore(ctx, ids.StoreID{}, []ids.BuyerID{idfixture.Buyer(1)}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("非正數的店：%v", err)
	}
}

func TestListBlockedBuyersPaginatesNewestFirst(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	_, other := f.open(t)
	base := f.now
	for _, e := range []struct {
		buyer ids.BuyerID
		at    time.Time
	}{{idfixture.Buyer(5), base}, {idfixture.Buyer(9), base}, {idfixture.Buyer(3), base.Add(time.Minute)}, {idfixture.Buyer(8), base.Add(2 * time.Minute)}, {idfixture.Buyer(1), base.Add(3 * time.Minute)}} {
		f.now = e.at
		if _, err := f.module.BlockBuyer(ctx, s.StoreID, e.buyer); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.module.BlockBuyer(ctx, other.StoreID, idfixture.Buyer(99)); err != nil {
		t.Fatal(err)
	}
	want := []ids.BuyerID{idfixture.Buyer(1), idfixture.Buyer(8), idfixture.Buyer(3), idfixture.Buyer(9), idfixture.Buyer(5)}
	var got []ids.BuyerID
	var after *BlockedBuyerCursor
	pages := 0
	for {
		page, err := f.module.ListBlockedBuyers(ctx, BlockedBuyerListInput{StoreID: s.StoreID, PageSize: 2, After: after})
		must(t, err)
		pages++
		for _, item := range page.Items {
			got = append(got, item.BuyerID)
		}
		if page.Next == nil {
			break
		}
		after = page.Next
	}
	if pages != 3 || len(got) != len(want) {
		t.Fatalf("pages=%d got=%v", pages, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("順序 %d：要 %v，得到 %v", i, want, got)
		}
	}
	if _, err := f.module.ListBlockedBuyers(ctx, BlockedBuyerListInput{StoreID: s.StoreID, After: &BlockedBuyerCursor{BuyerID: idfixture.Buyer(1)}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不合法的 cursor：%v", err)
	}
	if _, err := f.module.ListBlockedBuyers(ctx, BlockedBuyerListInput{StoreID: ids.StoreID{}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("非正數的店：%v", err)
	}
}

func TestClearErasableBuyerBlocksDeletesOnlyThatBuyersRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, a := f.open(t)
	_, b := f.open(t)
	for _, c := range []struct {
		store ids.StoreID
		buyer ids.BuyerID
	}{{a.StoreID, idfixture.Buyer(91)}, {b.StoreID, idfixture.Buyer(91)}, {a.StoreID, idfixture.Buyer(92)}} {
		if _, err := f.module.BlockBuyer(ctx, c.store, c.buyer); err != nil {
			t.Fatal(err)
		}
	}
	must(t, f.module.ClearErasableBuyerBlocks(ctx, idfixture.Buyer(91)))
	must(t, f.module.ClearErasableBuyerBlocks(ctx, idfixture.Buyer(91)))
	for _, c := range []struct {
		store ids.StoreID
		buyer ids.BuyerID
		want  bool
	}{{a.StoreID, idfixture.Buyer(91), false}, {b.StoreID, idfixture.Buyer(91), false}, {a.StoreID, idfixture.Buyer(92), true}} {
		got, err := f.module.StoreBlocksBuyer(ctx, c.store, c.buyer)
		must(t, err)
		if got != c.want {
			t.Fatalf("店 %s 對買家 %s：要 %v", c.store, c.buyer, c.want)
		}
	}
}
