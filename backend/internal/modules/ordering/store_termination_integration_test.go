//go:build integration

package ordering

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTerminatedStoreCancelsPaidUnshippedOrdersAndLeavesShippedOnes(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var voucher uuid.UUID
	paid := f.paidOrder(t, "term-paid", &voucher, 2)
	var storeID ids.StoreID
	if err := f.d.Pool().QueryRow(ctx, `SELECT store_id FROM ordering.orders WHERE id = $1`, paid.ID).Scan(&storeID); err != nil {
		t.Fatal(err)
	}

	idList, err := f.ordering.ListPaidStoreOrderIDs(ctx, storeID, ids.OrderID{}, 100)
	if err != nil || len(idList) != 1 || idList[0] != paid.ID {
		t.Fatalf("ids=%v err=%v", idList, err)
	}
	cancel := func(store ids.StoreID) error {
		return f.d.InTx(ctx, func(ctx context.Context) error {
			return f.ordering.CancelTerminatedStoreOrder(ctx, store, paid.ID)
		})
	}
	if err := cancel(idfixture.OffsetStore(storeID, 1)); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, paid.No) != string(StatusPaid) {
		t.Fatal("別家店的訂單不取消")
	}
	if err := cancel(storeID); err != nil {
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
