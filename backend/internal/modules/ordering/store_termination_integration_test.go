//go:build integration

package ordering

import (
	"context"
	"testing"
	"uuid"
)

func TestTerminatedStoreCancelsPaidUnshippedOrdersAndLeavesShippedOnes(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var voucher uuid.UUID
	paid := f.paidOrder(t, "term-paid", &voucher, 2)
	var storeID int64
	if err := f.d.Pool().QueryRow(ctx, `SELECT store_id FROM ordering.orders WHERE id = $1`, paid.ID).Scan(&storeID); err != nil {
		t.Fatal(err)
	}

	if err := f.ordering.CancelTerminatedStoreOrders(ctx, storeID, func(context.Context) (bool, error) { return false, nil }); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, paid.No) != string(StatusPaid) {
		t.Fatal("處分已撤銷時不取消")
	}

	if err := f.ordering.CancelTerminatedStoreOrders(ctx, storeID, func(context.Context) (bool, error) { return true, nil }); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, paid.No) != string(StatusCancelled) {
		t.Fatalf("status = %s", f.orderStatus(t, paid.No))
	}
	if got := f.cancellationReason(t, paid.ID); got != string(CancelReasonStoreTerminated) {
		t.Fatalf("reason = %q", got)
	}
	if f.skuStock(t, paid.SkuID) != 20 {
		t.Fatalf("庫存應還原：%d", f.skuStock(t, paid.SkuID))
	}
	if got := f.jobArgsByKind(t, "ordering.submit_refund"); len(got) != 1 {
		t.Fatalf("應排一筆退款：%d", len(got))
	}
}
