//go:build integration

package crm_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) markInactive(kind string, id uuid.UUID) {
	f.t.Helper()
	ctx := context.Background()
	if kind == "BUYER" {
		f.exec("UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), erasable_at = now() WHERE buyer_id = $1", id)
		return
	}
	if err := f.retireLocked(ctx, ids.From[ids.StoreID](id)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) retireLocked(ctx context.Context, storeID ids.StoreID) error {
	store, err := f.gate.Store(ctx, storeID)
	if err != nil {
		return err
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.gate.Module, store.AccountID); err != nil {
		return err
	}
	f.tick.Add(int64((retention.Period(retention.StoreClosure) + time.Second) / time.Second))
	_, err = f.gate.PurgePII(ctx)
	return err
}

func TestInactiveBuyerIsInvisibleAndReadOnlyToSellers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeA, buyer1, 100)
	f.mustOrder(f.storeA, buyer2, 100)
	f.mustAddTags(f.storeA, buyer1, "舊")
	f.mustAddTags(f.storeA, buyer2, "舊")
	if _, err := f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	tags, err := f.m.ListTags(ctx, f.storeA)
	if err != nil || len(tags) != 1 {
		t.Fatalf("tags=%v err=%v", tags, err)
	}
	f.markInactive("BUYER", buyer1.UUID())

	t.Run("ListCustomers", func(t *testing.T) {
		page, err := f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeA, Sort: crm.SortTotalSpent})
		if err != nil || len(page.Customers) != 1 || page.Customers[0].BuyerID != buyer2 {
			t.Fatalf("page=%+v err=%v，預期只有買家 2", page.Customers, err)
		}
	})
	t.Run("GetCustomer", func(t *testing.T) {
		_, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
		wantKind(t, err, apperr.KindNotFound, crm.ReasonCustomerNotFound)
	})
	t.Run("VIPStatuses", func(t *testing.T) {
		got, err := f.m.VIPStatuses(ctx, buyer1, []ids.StoreID{f.storeA})
		if err != nil || got[f.storeA] {
			t.Fatalf("got=%v err=%v，預期 false", got, err)
		}
	})
	t.Run("SetCustomerType", func(t *testing.T) {
		wantKind(t, errOnly(f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeNormal)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
		if n := f.scalar("SELECT count(*) FROM crm.customers WHERE buyer_id = $1 AND customer_type = 'VIP'", buyer1); n != 1 {
			t.Fatal("被拒的寫入改了資料")
		}
	})
	t.Run("RemoveCustomerTag", func(t *testing.T) {
		wantKind(t, errOnly(f.m.RemoveCustomerTag(ctx, f.storeA, buyer1, tags[0].ID)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
		if n := f.scalar("SELECT count(*) FROM crm.customer_tags WHERE store_id = $1 AND buyer_id = $2", f.storeA, buyer1); n != 1 {
			t.Fatalf("被拒的移除改了資料：%d 筆關聯", n)
		}
	})
	t.Run("AddCustomerTags", func(t *testing.T) {
		wantKind(t, errOnly(f.m.AddCustomerTags(ctx, f.storeA, buyer1, []string{"新"})), apperr.KindNotFound, crm.ReasonCustomerNotFound)
		if got := f.tagNames(f.storeA); len(got) != 1 {
			t.Fatalf("標籤 %v，被拒的寫入不該建立新標籤", got)
		}
	})
}

func TestInactiveStoreIsInvisibleAndReadOnlyToSellers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeB, buyer1, 100)
	f.mustAddTags(f.storeB, buyer1, "舊")
	if _, err := f.m.SetCustomerType(ctx, f.storeB, buyer1, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	tags, _ := f.m.ListTags(ctx, f.storeB)
	tagID := tags[0].ID
	f.markInactive("STORE", f.storeB.UUID())

	t.Run("ListCustomers", func(t *testing.T) {
		_, err := f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeB, Sort: crm.SortTotalSpent})
		wantKind(t, err, apperr.KindNotFound, crm.ReasonCustomerNotFound)
	})
	t.Run("GetCustomer", func(t *testing.T) {
		_, err := f.m.GetCustomer(ctx, f.storeB, buyer1)
		wantKind(t, err, apperr.KindNotFound, crm.ReasonCustomerNotFound)
	})
	t.Run("ListTags", func(t *testing.T) {
		_, err := f.m.ListTags(ctx, f.storeB)
		wantKind(t, err, apperr.KindNotFound, crm.ReasonTagNotFound)
	})
	t.Run("VIPStatuses", func(t *testing.T) {
		got, err := f.m.VIPStatuses(ctx, buyer1, []ids.StoreID{f.storeB})
		if err != nil || got[f.storeB] {
			t.Fatalf("got=%v err=%v，預期 false", got, err)
		}
	})
	t.Run("SetCustomerType", func(t *testing.T) {
		wantKind(t, errOnly(f.m.SetCustomerType(ctx, f.storeB, buyer1, crm.TypeNormal)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
	})
	t.Run("RemoveCustomerTag", func(t *testing.T) {
		wantKind(t, errOnly(f.m.RemoveCustomerTag(ctx, f.storeB, buyer1, tagID)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
	})
	t.Run("AddCustomerTags", func(t *testing.T) {
		wantKind(t, errOnly(f.m.AddCustomerTags(ctx, f.storeB, buyer1, []string{"新"})), apperr.KindNotFound, crm.ReasonCustomerNotFound)
		if n := f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1", f.storeB); n != 1 {
			t.Fatalf("店 B 有 %d 個標籤，預期維持 1", n)
		}
	})
	t.Run("CreateTag", func(t *testing.T) {
		_, err := f.m.CreateTag(ctx, f.storeB, "新")
		wantKind(t, err, apperr.KindNotFound, crm.ReasonTagNotFound)
	})
	t.Run("RenameTag", func(t *testing.T) {
		wantKind(t, errOnly(f.m.RenameTag(ctx, f.storeB, tagID, "改")), apperr.KindNotFound, crm.ReasonTagNotFound)
	})
	t.Run("DeleteTag", func(t *testing.T) {
		wantKind(t, f.m.DeleteTag(ctx, f.storeB, tagID), apperr.KindNotFound, crm.ReasonTagNotFound)
		if n := f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1 AND name = '舊'", f.storeB); n != 1 {
			t.Fatal("被拒的刪除仍刪了標籤")
		}
	})
}

func TestSweepReachesPartiesBeyondOneBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const parties = 230
	f.exec(`INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
		SELECT ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, ('00000000-0000-7000-800a-' || lpad(to_hex(1000000 + g), 12, '0'))::uuid, 'CLOSED', 'b', $1, $1, $1, $1 FROM generate_series(1000, $2::int) AS g`, epoch, 1000+parties-1)
	f.exec("INSERT INTO crm.customers (store_id, buyer_id, updated_at) SELECT '00000000-0000-7000-800c-000000000005', ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, $1 FROM generate_series(1000, $2::int) AS g", epoch, 1000+parties-1)
	seen := func() map[uuid.UUID]int {
		f.q.mu.Lock()
		defer f.q.mu.Unlock()
		out := map[uuid.UUID]int{}
		for _, a := range f.q.args {
			var v struct {
				PartyID uuid.UUID `json:"party_id"`
			}
			b, _ := json.Marshal(a)
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}
			out[v.PartyID]++
		}
		return out
	}
	for round := 1; round <= 2; round++ {
		n, err := f.m.SweepErase(ctx)
		if err != nil || n != parties {
			t.Fatalf("第 %d 輪掃到 %d 個身分 err=%v，預期 %d", round, n, err, parties)
		}
		got := seen()
		if len(got) != parties || got[idfixture.Buyer(1000+parties-1).UUID()] != round || got[idfixture.Buyer(1000).UUID()] != round {
			t.Fatalf("第 %d 輪後補排了 %d 個不同的身分，最後一個 %d 次、第一個 %d 次", round, len(got), got[idfixture.Buyer(1000+parties-1).UUID()], got[idfixture.Buyer(1000).UUID()])
		}
	}
}
