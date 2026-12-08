//go:build integration

package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func cancelledFixture(orderNo string, buyerID int64) domain.CancelledOrder {
	now := time.Now().UTC()
	return domain.CancelledOrder{
		OrderNo:      orderNo,
		BuyerID:      buyerID,
		CancelReason: "PAYMENT_TIMEOUT",
		OccurredAt:   now.Add(-time.Minute),
		Now:          now,
	}
}

func TestIntegration_CancelledOrderIsScopedToItsBuyer(t *testing.T) {
	ctx := context.Background()
	repo := NewCancelledOrderRepository(testPool(t))

	const owner, stranger = int64(2623900520), int64(2688637900)
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)

	inserted, err := repo.Insert(ctx, cancelledFixture(orderNo, owner))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if !inserted {
		t.Fatal("第一次 Insert 應該回 inserted=true")
	}

	got, err := repo.IsCancelledForBuyer(ctx, orderNo, owner)
	if err != nil {
		t.Fatalf("IsCancelledForBuyer(owner): %v", err)
	}
	if !got {
		t.Fatal("本人查不到自己的取消紀錄 —— 讀路徑會退回錯誤文案")
	}

	got, err = repo.IsCancelledForBuyer(ctx, orderNo, stranger)
	if err != nil {
		t.Fatalf("IsCancelledForBuyer(stranger): %v", err)
	}
	if got {
		t.Fatal("🔴 別的買家拿這個 order_no 查得到取消紀錄 —— " +
			"授權述詞漏了 buyer_id，這是一個訂單存在性 oracle（Tier A／E21）")
	}

	got, err = repo.IsCancelledForBuyer(ctx, orderNo+"X", owner)
	if err != nil {
		t.Fatalf("IsCancelledForBuyer(missing): %v", err)
	}
	if got {
		t.Fatal("不存在的訂單回了 true")
	}
}

func TestIntegration_CancelledOrderInsertIsIdempotent(t *testing.T) {
	ctx := context.Background()
	repo := NewCancelledOrderRepository(testPool(t))

	const buyerID = int64(2623900520)
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)
	in := cancelledFixture(orderNo, buyerID)

	if _, err := repo.Insert(ctx, in); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	inserted, err := repo.Insert(ctx, in)
	if err != nil {
		t.Fatalf("重投時 Insert 拋錯：%v —— ON CONFLICT DO NOTHING 沒有生效，"+
			"整個交易會 abort（25P02）而不只是這一句失敗", err)
	}
	if inserted {
		t.Fatal("第二次 Insert 應該回 inserted=false")
	}

	var reason string
	if err := testPoolQueryRow(ctx, t, repo, orderNo, &reason); err != nil {
		t.Fatalf("回查：%v", err)
	}
	if reason != "PAYMENT_TIMEOUT" {
		t.Errorf("cancel_reason = %q, want PAYMENT_TIMEOUT", reason)
	}
}

func TestIntegration_CancelledOrderRejectsNonPositiveBuyer(t *testing.T) {
	ctx := context.Background()
	repo := NewCancelledOrderRepository(testPool(t))
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)

	if _, err := repo.Insert(ctx, cancelledFixture(orderNo, 0)); err == nil {
		t.Fatal("buyer_id=0 應該被 chk_invcanord_buyer 擋下")
	}
}

func TestIntegration_CancelledOrderNullReason(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewCancelledOrderRepository(pool)
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)

	in := cancelledFixture(orderNo, 2623900520)
	in.CancelReason = ""
	if _, err := repo.Insert(ctx, in); err != nil {
		t.Fatalf("cancel_reason 為空是正常值（買家自願取消未付款訂單）：%v", err)
	}
	var isNull bool
	if err := pool.QueryRow(ctx,
		`SELECT cancel_reason IS NULL FROM invoice_cancelled_orders WHERE order_no = $1`,
		orderNo).Scan(&isNull); err != nil {
		t.Fatalf("回查：%v", err)
	}
	if !isNull {
		t.Error("空字串應該折成 NULL：同一件事有兩種表示會讓之後的查詢兩邊都要寫")
	}
}

func testPoolQueryRow(ctx context.Context, t *testing.T, repo *CancelledOrderRepository, orderNo string, dst *string) error {
	t.Helper()
	return repo.pool.QueryRow(ctx,
		`SELECT cancel_reason FROM invoice_cancelled_orders WHERE order_no = $1`, orderNo).Scan(dst)
}
