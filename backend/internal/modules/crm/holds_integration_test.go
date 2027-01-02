//go:build integration

package crm_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) holdSubject(subject preservation.Subject) (release func()) {
	f.t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		f.t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) accountOfBuyer(buyerID ids.BuyerID) ids.AccountID {
	f.t.Helper()
	id, err := f.owner.AccountIDByBuyerID(context.Background(), buyerID)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) rowsAt(storeID ids.StoreID, buyerID ids.BuyerID) int64 {
	return f.scalar(`SELECT (SELECT count(*) FROM crm.customers WHERE store_id = $1 AND buyer_id = $2)
	  + (SELECT count(*) FROM crm.customer_tags WHERE store_id = $1 AND buyer_id = $2)`, storeID, buyerID)
}

func TestBuyerErasureKeepsRowsAtHeldStoresUntilReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.seedBuyerEverywhere(buyer1)
	releaseBuyer := f.holdSubject(preservation.Account(f.accountOfBuyer(buyer1)))
	releaseStore := f.holdSubject(preservation.Store(f.storeB))
	erase := func() {
		if err := f.m.ErasePartyData(ctx, "BUYER", buyer1.UUID()); err != nil {
			t.Fatal(err)
		}
	}
	erase()
	if f.rowsAt(f.storeA, buyer1) == 0 || f.rowsAt(f.storeB, buyer1) == 0 {
		t.Fatal("買家帳號被保留時一列都不清")
	}
	releaseBuyer()
	erase()
	if f.rowsAt(f.storeA, buyer1) != 0 || f.rowsAt(f.storeB, buyer1) != 2 {
		t.Fatalf("只留保留店家的列：%d %d", f.rowsAt(f.storeA, buyer1), f.rowsAt(f.storeB, buyer1))
	}
	releaseStore()
	erase()
	if n := f.rowsOfBuyer(buyer1); n != 0 {
		t.Fatalf("解除後補清：%d", n)
	}
}

func TestStoreErasureKeepsRowsAndTagsOfHeldBuyers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.seedBuyerEverywhere(buyer1)
	f.seedBuyerEverywhere(buyer2)
	release := f.holdSubject(preservation.Account(f.accountOfBuyer(buyer2)))
	erase := func() {
		if err := f.m.ErasePartyData(ctx, "STORE", f.storeA.UUID()); err != nil {
			t.Fatal(err)
		}
	}
	erase()
	if f.rowsAt(f.storeA, buyer1) != 0 || f.rowsAt(f.storeA, buyer2) != 2 {
		t.Fatalf("只留被保留買家的列：%d %d", f.rowsAt(f.storeA, buyer1), f.rowsAt(f.storeA, buyer2))
	}
	if n := f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1", f.storeA); n != 1 {
		t.Fatalf("還掛在保留列上的標籤要留著：%d", n)
	}
	release()
	erase()
	if f.rowsAt(f.storeA, buyer2) != 0 || f.scalar("SELECT count(*) FROM crm.tags WHERE store_id = $1", f.storeA) != 0 {
		t.Fatal("解除後客戶列與標籤清完")
	}
}
