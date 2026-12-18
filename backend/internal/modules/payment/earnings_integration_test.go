//go:build integration

package payment_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestTheEarningsLedgerListsOrderRefundTransferAndReversalWithSigns(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-1", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "E-1", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	f.settle(t)
	page, err := f.module.ListEarnings(context.Background(), 7, EarningsFilter{OrderNo: "E-1"}, nil, 50)
	must(t, err)
	got := map[EarningsType]int64{}
	for _, e := range page.Entries {
		if e.Status != EarningsCompleted {
			t.Fatalf("狀態=%s", e.Status)
		}
		got[e.Type] += e.Amount
	}
	if len(page.Entries) != 4 || got[EarningsOrder] != 100 || got[EarningsRefund] != -30 || got[EarningsTransfer] != 100 || got[EarningsReversal] != -30 {
		t.Fatalf("明細=%+v", page.Entries)
	}
}

func TestTheOrderEarningsNetIsWhatWasMovedAndAnOutstandingAmountWaitsForTheAccount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "E-2", 100)
	f.release(t, "E-2")
	f.settle(t)
	got, err := f.module.OrderEarnings(ctx, 7, "E-2")
	must(t, err)
	if got.NetAmount != 0 || got.Outstanding == nil || *got.Outstanding != 100 || got.HoldReason != "PAYOUT_ACCOUNT_INACTIVE" {
		t.Fatalf("帳戶未開通：%+v", got)
	}
	f.enableAccount(t, 7, "acct_7", true)
	f.requeue(t, "E-2")
	f.settle(t)
	got, err = f.module.OrderEarnings(ctx, 7, "E-2")
	must(t, err)
	if got.NetAmount != 100 || got.Outstanding != nil || got.HoldReason != "" {
		t.Fatalf("轉帳之後：%+v", got)
	}
}

func TestTheOrderEarningsOfAnotherStoreIsNotFound(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-3", 100)
	_, err := f.module.OrderEarnings(context.Background(), 8, "E-3")
	wantKind(t, err, apperr.KindNotFound, "別家店的訂單")
	page, err := f.module.ListEarnings(context.Background(), 8, EarningsFilter{}, nil, 10)
	must(t, err)
	if len(page.Entries) != 0 {
		t.Fatalf("別家店看到了明細：%+v", page.Entries)
	}
}

func TestTheEarningsLedgerPagesNewestFirstAndFiltersByTime(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-4", 100)
	f.settle(t)
	ctx := context.Background()
	first, err := f.module.ListEarnings(ctx, 7, EarningsFilter{}, nil, 1)
	must(t, err)
	if len(first.Entries) != 1 || first.Next == nil {
		t.Fatalf("第一頁=%+v", first)
	}
	second, err := f.module.ListEarnings(ctx, 7, EarningsFilter{}, first.Next, 1)
	must(t, err)
	if len(second.Entries) != 1 || second.Entries[0].ID == first.Entries[0].ID {
		t.Fatalf("第二頁=%+v", second)
	}
	future := f.now.Add(24 * time.Hour)
	none, err := f.module.ListEarnings(ctx, 7, EarningsFilter{From: &future}, nil, 10)
	must(t, err)
	if len(none.Entries) != 0 {
		t.Fatalf("時間篩選=%+v", none.Entries)
	}
}

func TestEachStoreSeesOnlyItsOwnOrderRefundTransferAndReversalRows(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.ready(t, "E-7", 100)
	f.order("E-8", 12, 8, 60)
	p := f.create(t, 12, "E-8")
	must(t, f.fake.Settle(f.externalOf(t, "E-8"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	f.enableAccount(t, 8, "acct_8", true)
	f.release(t, "E-8")
	f.settle(t)
	for _, c := range []struct {
		order string
		key   string
		n     int64
	}{{"E-7", "k7", 30}, {"E-8", "k8", 20}} {
		r := f.acceptedRefund(t, c.order, c.key, c.n)
		f.finishRefund(t, r, ChargeRefundSucceeded, "")
	}
	f.settle(t)
	for _, c := range []struct {
		store int64
		order string
		net   [4]int64
	}{{7, "E-7", [4]int64{100, -30, 100, -30}}, {8, "E-8", [4]int64{60, -20, 60, -20}}} {
		page, err := f.module.ListEarnings(ctx, c.store, EarningsFilter{}, nil, 50)
		must(t, err)
		got := map[EarningsType]int64{}
		for _, e := range page.Entries {
			if e.OrderNo != c.order {
				t.Fatalf("店家 %d 看到了別張訂單的明細：%+v", c.store, e)
			}
			got[e.Type] += e.Amount
		}
		if len(page.Entries) != 4 || got[EarningsOrder] != c.net[0] || got[EarningsRefund] != c.net[1] || got[EarningsTransfer] != c.net[2] || got[EarningsReversal] != c.net[3] {
			t.Fatalf("店家 %d 的明細=%+v", c.store, page.Entries)
		}
	}
}
