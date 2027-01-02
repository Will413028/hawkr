package qualify

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type testStoreFacts struct{ fact StoreFact }

func (s testStoreFacts) StoreFacts(context.Context, ids.StoreID) (StoreFact, error) {
	return s.fact, nil
}

func TestCheckMissingIssuerStoreHasReason(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	storeID := idfixture.Store(17)
	err := New(Deps{StoreFacts: testStoreFacts{fact: StoreFact{StoreID: storeID}}}).Check(context.Background(), model.Campaign{
		Status: model.StatusActive, IssuerStoreID: &storeID, TargetType: model.TargetAll,
		StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, idfixture.Buyer(23), model.MemberStores{}, now)
	if apperr.KindOf(err) != apperr.KindNotFound || model.ReasonOf(err) != model.ReasonStoreNotFound {
		t.Fatalf("missing issuer store error = %v, kind=%q reason=%q", err, apperr.KindOf(err), model.ReasonOf(err))
	}
}

func TestCheckPendingDeletionActsLikeSuspension(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	storeID := idfixture.Store(17)
	err := New(Deps{StoreFacts: testStoreFacts{fact: StoreFact{StoreID: storeID, Exists: true, Closing: true}}}).Check(context.Background(), model.Campaign{
		Status: model.StatusActive, IssuerStoreID: &storeID, TargetType: model.TargetAll,
		StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, idfixture.Buyer(23), model.MemberStores{}, now)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || model.ReasonOf(err) != model.ReasonStoreSuspended {
		t.Fatalf("pending-deletion issuer error = %v, kind=%q reason=%q", err, apperr.KindOf(err), model.ReasonOf(err))
	}
}

func TestAllocatePlatformProportionalWithTieBreakerAndRoundedZero(t *testing.T) {
	ctx := context.Background()
	c := model.Campaign{
		Currency:        "TWD",
		DiscountType:    model.DiscountCash,
		DiscountAmount:  10,
		ThresholdAmount: 100,
	}
	total, alloc, err := Allocate(ctx, c, "TWD", []OrderShare{
		{OrderNo: "OB", StoreID: idfixture.Store(20), Amount: 50},
		{OrderNo: "OA", StoreID: idfixture.Store(10), Amount: 50},
	})
	if err != nil {
		t.Fatalf("Allocate() err = %v", err)
	}
	if total != 10 || len(alloc) != 2 || alloc[0].StoreID != idfixture.Store(10) || alloc[0].Discount != 5 || alloc[1].StoreID != idfixture.Store(20) || alloc[1].Discount != 5 {
		t.Fatalf("even split got total=%d alloc=%+v", total, alloc)
	}

	cOdd := model.Campaign{
		Currency:        "TWD",
		DiscountType:    model.DiscountCash,
		DiscountAmount:  1,
		ThresholdAmount: 100,
	}
	totalOdd, allocOdd, err := Allocate(ctx, cOdd, "TWD", []OrderShare{
		{OrderNo: "OB", StoreID: idfixture.Store(20), Amount: 50},
		{OrderNo: "OA", StoreID: idfixture.Store(10), Amount: 50},
	})
	if err != nil || totalOdd != 1 || len(allocOdd) != 2 || allocOdd[0].Discount != 1 || allocOdd[1].Discount != 0 {
		t.Fatalf("tie-breaker + zero-rounded store got total=%d alloc=%+v err=%v", totalOdd, allocOdd, err)
	}

	cProp := model.Campaign{
		Currency:        "TWD",
		DiscountType:    model.DiscountCash,
		DiscountAmount:  100,
		ThresholdAmount: 500,
	}
	totalProp, allocProp, err := Allocate(ctx, cProp, "TWD", []OrderShare{
		{OrderNo: "OA", StoreID: idfixture.Store(10), Amount: 300},
		{OrderNo: "OB", StoreID: idfixture.Store(20), Amount: 700},
	})
	if err != nil || totalProp != 100 || len(allocProp) != 2 || allocProp[0].Discount != 30 || allocProp[1].Discount != 70 {
		t.Fatalf("proportional split got total=%d alloc=%+v err=%v", totalProp, allocProp, err)
	}

	cRem := model.Campaign{
		Currency:        "TWD",
		DiscountType:    model.DiscountCash,
		DiscountAmount:  10,
		ThresholdAmount: 100,
	}
	totalRem, allocRem, err := Allocate(ctx, cRem, "TWD", []OrderShare{
		{OrderNo: "OA", StoreID: idfixture.Store(10), Amount: 100},
		{OrderNo: "OB", StoreID: idfixture.Store(20), Amount: 200},
	})
	if err != nil || totalRem != 10 || len(allocRem) != 2 || allocRem[0].Discount != 3 || allocRem[1].Discount != 7 {
		t.Fatalf("largest remainder split got total=%d alloc=%+v err=%v", totalRem, allocRem, err)
	}
}

func TestAllocateStoreVoucherExcludesOtherStores(t *testing.T) {
	ctx := context.Background()
	storeA := idfixture.Store(10)
	c := model.Campaign{
		Currency:        "TWD",
		StoreID:         &storeA,
		DiscountType:    model.DiscountCash,
		DiscountAmount:  30,
		ThresholdAmount: 100,
	}
	total, alloc, err := Allocate(ctx, c, "TWD", []OrderShare{
		{OrderNo: "OB", StoreID: idfixture.Store(20), Amount: 500},
		{OrderNo: "OA", StoreID: idfixture.Store(10), Amount: 200},
	})
	if err != nil || total != 30 || len(alloc) != 1 || alloc[0].OrderNo != "OA" || alloc[0].StoreID != idfixture.Store(10) || alloc[0].Discount != 30 {
		t.Fatalf("store voucher got total=%d alloc=%+v err=%v", total, alloc, err)
	}
}
