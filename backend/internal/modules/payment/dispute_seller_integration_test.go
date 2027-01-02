//go:build integration

package payment_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) sellerDisputes(t *testing.T, storeID ids.StoreID, orderNo string) []SellerDispute {
	t.Helper()
	got, err := f.module.OrderEarnings(context.Background(), storeID, orderNo)
	must(t, err)
	return got.Disputes
}

func wantAmount(t *testing.T, got []SellerDispute, outcome DisputeOutcome, amount int64) {
	t.Helper()
	if len(got) != 1 || got[0].Outcome != outcome || got[0].Amount == nil || *got[0].Amount != amount || got[0].Currency != "TWD" {
		t.Fatalf("爭議=%+v，預期 %s %d", got, outcome, amount)
	}
}

func TestASellerReadsOnlyTheShareOfTheirOwnOrder(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 350, 349)
	wantAmount(t, f.sellerDisputes(t, idfixture.Store(7), "PO-A"), DisputeOutcomeLost, 100)
	wantAmount(t, f.sellerDisputes(t, idfixture.Store(8), "PO-B"), DisputeOutcomeLost, 249)
	_, err := f.module.OrderEarnings(context.Background(), idfixture.Store(8), "PO-A")
	wantKind(t, err, apperr.KindNotFound, "別家的訂單")
	if ext == "" {
		t.Fatal("沒有爭議 ID")
	}
}

func TestAPartialDisputeIsOnlyShownToTheOrderItIsAssignedTo(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputeLost, 50, 50)
	for store, orderNo := range map[ids.StoreID]string{idfixture.Store(7): "PO-A", idfixture.Store(8): "PO-B"} {
		if got := f.sellerDisputes(t, store, orderNo); len(got) != 1 || got[0].Amount != nil {
			t.Fatalf("指定前 %s=%+v", orderNo, got)
		}
	}
	must(t, f.module.AssignDispute(context.Background(), f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "PO-B"), "指定 B"))
	wantAmount(t, f.sellerDisputes(t, idfixture.Store(8), "PO-B"), DisputeOutcomeLost, 50)
	if got := f.sellerDisputes(t, idfixture.Store(7), "PO-A"); len(got) != 0 {
		t.Fatalf("沒分到的訂單不顯示：%+v", got)
	}
}

func TestASellerSeesAnAbsorbedAWonAndAClosedDispute(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "SD-1")
	ext := f.disputeOf(t, "SD-1", ChargeDisputeNeedsResponse, 30, 30)
	wantAmount(t, f.sellerDisputes(t, idfixture.Store(7), "SD-1"), DisputeOutcomeOpen, 30)
	id := f.disputeUUID(t, ext)
	must(t, f.module.SetDisputeAbsorbed(context.Background(), f.admin(), id, true, "有送達證明"))
	if got := f.sellerDisputes(t, idfixture.Store(7), "SD-1"); len(got) != 1 || !got[0].PlatformAbsorbed || got[0].Amount != nil {
		t.Fatalf("平台承擔=%+v", got)
	}
	must(t, f.module.SetDisputeAbsorbed(context.Background(), f.admin(), id, false, "改回"))
	f.ruled(t, ext, ChargeDisputeWon)
	if got := f.sellerDisputes(t, idfixture.Store(7), "SD-1"); len(got) != 1 || got[0].Outcome != DisputeOutcomeWon || got[0].Amount != nil || got[0].ClosedAt == nil {
		t.Fatalf("賣家勝訴=%+v", got)
	}
	f.disputeFunds(t, ext, 30, amountOf(0))
	f.ruled(t, ext, ChargeDisputeWarningClosed)
	if got := f.sellerDisputes(t, idfixture.Store(7), "SD-1"); len(got) != 0 {
		t.Fatalf("沒有輸贏就結束的不顯示：%+v", got)
	}
}

func TestADisputeOfASupersededIntentIsNotShownToTheSeller(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "SD-2")
	ext := f.disputeOf(t, "SD-2", ChargeDisputeLost, 100, 100)
	if got := f.sellerDisputes(t, idfixture.Store(7), "SD-2"); len(got) != 1 {
		t.Fatalf("爭議=%+v", got)
	}
	f.exec(t, "UPDATE payment.payment_attempts SET superseded_at = now() WHERE external_payment_id = (SELECT external_payment_id FROM payment.disputes WHERE external_dispute_id = $1)", ext)
	if got := f.sellerDisputes(t, idfixture.Store(7), "SD-2"); len(got) != 0 {
		t.Fatalf("被取代的嘗試不顯示：%+v", got)
	}
}

func TestDisputesAreListedNewestFirstAcrossPages(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.sold(t, "SD-3")
	first := f.disputeUUID(t, f.disputeOf(t, "SD-3", ChargeDisputeNeedsResponse, 10, 10))
	second := f.disputeUUID(t, f.disputeOf(t, "SD-3", ChargeDisputeNeedsResponse, 20, 20))
	page, err := f.module.ListDisputes(context.Background(), DisputeFilter{}, nil, 1)
	must(t, err)
	if len(page.Records) != 1 || page.Records[0].ID != second || page.Next == nil {
		t.Fatalf("第一頁=%+v", page)
	}
	page, err = f.module.ListDisputes(context.Background(), DisputeFilter{}, page.Next, 1)
	must(t, err)
	if len(page.Records) != 1 || page.Records[0].ID != first || page.Next != nil {
		t.Fatalf("第二頁=%+v", page)
	}
}

func TestADisputeClosedWithoutARulingButWithADebitIsTreatedAsLost(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.disputeOf(t, "PO-A", ChargeDisputePrevented, 50, 50)
	rows := f.listedDisputes(t, DisputeFilter{NeedsAssignmentOnly: true})
	if len(rows) != 1 || rows[0].Outcome != DisputeOutcomeLost {
		t.Fatalf("待指定=%+v", rows)
	}
	must(t, f.module.AssignDispute(context.Background(), f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "PO-B"), "指定 B"))
	wantAmount(t, f.sellerDisputes(t, idfixture.Store(8), "PO-B"), DisputeOutcomeLost, 50)
}

func TestARefundIsRecoveredByAPreventedDisputeOnlyWhileMoneyIsTaken(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	ctx := context.Background()
	f.paidPayment(t, "SD-6", 100)
	r := f.refusedRefund(t, "SD-6", "k", 30)
	empty := f.openOn(t, "SD-6", ChargeDisputePrevented)
	wantKind(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, empty), apperr.KindFailedPrecondition, "沒有扣款不能登記")
	id := f.disputeOf(t, "SD-6", ChargeDisputePrevented, 30, 30)
	must(t, f.module.RecordDisputeRecovery(ctx, f.admin(), r, id))
	f.now = f.now.Add(time.Hour)
	f.syncDispute(t, id)
	if got := f.refundText(t, "status", r); got != "RECOVERED_BY_DISPUTE" {
		t.Fatalf("重讀之後狀態=%s", got)
	}
	f.now = f.now.Add(time.Hour)
	f.disputeFunds(t, id, 30, amountOf(0))
	f.syncDispute(t, id)
	if got := f.refundText(t, "status", r); got != "NEEDS_ACTION" {
		t.Fatalf("扣款返還之後狀態=%s", got)
	}
}
