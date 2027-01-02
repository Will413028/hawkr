//go:build integration

package crm_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) seedBuyerEverywhere(buyerID ids.BuyerID) {
	f.t.Helper()
	for _, store := range []ids.StoreID{f.storeA, f.storeB} {
		f.mustOrder(store, buyerID, 1000)
		f.mustAddTags(store, buyerID, "常客")
	}
}

func (f *fixture) deleteBuyer(buyerID ids.BuyerID) {
	f.t.Helper()
	ctx := context.Background()
	if err := f.owner.CloseForDeletion(ctx, buyerID); err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, buyer.BuyerErasable{BuyerID: buyerID, OccurredAt: time.Now()})
	}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) retireStore(storeID ids.StoreID) {
	f.t.Helper()
	if err := f.retireStoreErr(storeID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) retireStoreErr(storeID ids.StoreID) error {
	ctx := context.Background()
	store, err := f.gate.Store(ctx, storeID)
	if err != nil {
		return err
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.gate.Module, store.AccountID); err != nil {
		return err
	}
	f.tick.Add(int64((retention.Period(retention.StoreClosure) + time.Second) / time.Second))
	if _, err := f.gate.PurgePII(ctx); err != nil {
		return err
	}
	return nil
}

func (f *fixture) rowsOfBuyer(buyerID ids.BuyerID) int64 {
	return f.scalar(`SELECT (SELECT count(*) FROM crm.customers WHERE buyer_id = $1)
	  + (SELECT count(*) FROM crm.customer_tags WHERE buyer_id = $1)`, buyerID)
}

func TestBuyerDeletionErasesOnlyThatBuyer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.seedBuyerEverywhere(buyer1)
	f.seedBuyerEverywhere(buyer2)
	f.deleteBuyer(buyer1)
	if n := f.q.count("crm.erase_party"); n != 1 {
		t.Fatalf("排入 %d 個清除 job，預期 1", n)
	}
	if f.rowsOfBuyer(buyer1) == 0 {
		t.Fatal("訂閱者在事件 transaction 內就改了客戶列（單體規則 4：只排 job）")
	}
	if err := f.m.ErasePartyData(context.Background(), "BUYER", buyer1.UUID()); err != nil {
		t.Fatal(err)
	}
	if n := f.rowsOfBuyer(buyer1); n != 0 {
		t.Fatalf("買家 1 還剩 %d 列", n)
	}
	if n := f.rowsOfBuyer(buyer2); n != 2+2 {
		t.Fatalf("買家 2 的列數 %d 被動到（預期 註記 2、貼標 2）", n)
	}
	if n := f.count("crm.tags"); n != 2 {
		t.Fatalf("標籤 %d 個：買家刪帳不刪店家的標籤定義，預期 2", n)
	}
	if err := f.m.ErasePartyData(context.Background(), "BUYER", buyer1.UUID()); err != nil {
		t.Fatal(err)
	}
}

func TestStoreRetirementErasesTheStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.seedBuyerEverywhere(buyer1)
	f.seedBuyerEverywhere(buyer2)
	f.retireStore(f.storeA)
	if err := f.m.ErasePartyData(context.Background(), "STORE", f.storeA.UUID()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"crm.customers", "crm.tags", "crm.customer_tags"} {
		if n := f.scalar("SELECT count(*) FROM "+table+" WHERE store_id = $1", f.storeA); n != 0 {
			t.Errorf("%s 還有店 A 的 %d 列", table, n)
		}
	}
	if n := f.scalar("SELECT count(*) FROM crm.customers WHERE store_id = $1", f.storeB); n != 2 {
		t.Fatalf("店 B 的客戶 %d，預期 2", n)
	}
}

func TestSweepRequeuesPartiesStillHoldingData(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.seedBuyerEverywhere(buyer1)
	f.seedBuyerEverywhere(buyer2)
	f.markInactive("BUYER", buyer1.UUID())
	n, err := f.m.SweepErase(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("掃到 %d 個身分 err=%v，預期 1（買家 2 沒有被停用）", n, err)
	}
	if got := f.q.count("crm.erase_party"); got != 1 {
		t.Fatalf("補排 %d 個 job，預期 1", got)
	}
	if err := f.m.ErasePartyData(context.Background(), "BUYER", buyer1.UUID()); err != nil {
		t.Fatal(err)
	}
	if n, err := f.m.SweepErase(context.Background()); err != nil || n != 0 {
		t.Fatalf("清完後仍掃到 %d 個身分 err=%v", n, err)
	}
}

func TestClosingABuyerOnlyHidesCrmDataUntilErasable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.seedBuyerEverywhere(buyer1)
	before := f.rowsOfBuyer(buyer1)
	if err := f.owner.CloseForDeletion(ctx, buyer1); err != nil {
		t.Fatal(err)
	}
	n, err := f.m.SweepErase(ctx)
	if err != nil || n != 0 || f.q.count("crm.erase_party") != 0 {
		t.Fatalf("只停用、還不可清除時不排清除：n=%d jobs=%d err=%v", n, f.q.count("crm.erase_party"), err)
	}
	if got := f.rowsOfBuyer(buyer1); got != before {
		t.Fatalf("停用不動資料：%d -> %d", before, got)
	}
}
