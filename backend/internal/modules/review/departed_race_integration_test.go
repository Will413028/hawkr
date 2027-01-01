//go:build integration

package review_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func closeBuyerOutside(d *db.DB, buyerID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", buyerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), updated_at = now(), version = version + 1 WHERE buyer_id = $1", buyerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestAReviewCommittedAfterItsAuthorClosedIsHiddenThenPurged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	b := f.newBuyer(t)
	it := f.order(b, storeID, 700)
	var closed error
	events.Subscribe(f.bus, func(_ context.Context, _ review.ReviewCreated) error {
		closed = closeBuyerOutside(f.db, b.BuyerID)
		return nil
	})

	r, err := f.module.Submit(ctx, review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: 5, Content: "晚到的"})
	if err != nil || closed != nil {
		t.Fatalf("關閉不等送出評價的交易：submit=%v close=%v", err, closed)
	}
	if n := f.reviewsOf(t, b); n != 1 {
		t.Fatalf("晚寫入的評價已提交：%d", n)
	}
	if _, err := f.module.GetReview(ctx, r.ID, idfixture.Buyer(0)); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("讀取看不到已關閉買家的評價：%v", err)
	}

	f.makeErasable(t, b)
	if n, err := f.module.SweepPurge(ctx); err != nil || n != 1 {
		t.Fatalf("補掃要找到晚寫入的評價：n=%d err=%v", n, err)
	}
	if err := f.module.PurgeAuthor(ctx, b.BuyerID); err != nil {
		t.Fatal(err)
	}
	if n := f.reviewsOf(t, b); n != 0 {
		t.Fatalf("清除後還有 %d 則", n)
	}
}

func TestSubmitRefusesAnAuthorWhoClosedAfterTheEarlyCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID := f.exposableStore(t)
	b := f.newBuyer(t)
	it := f.order(b, storeID, 700)
	tokens, _ := f.stage(t, b, 1)
	var closed error
	hook := func() { closed = closeBuyerOutside(f.db, b.BuyerID) }
	f.hooked.onAccountLookup.Store(&hook)

	_, err := f.module.Submit(context.Background(), review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: 5, Content: "晚到的", StagedTokens: tokens})
	if closed != nil {
		t.Fatal(closed)
	}
	if kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("交易內要讀到現值並拒絕：%v", err)
	}
	if n := f.reviewsOf(t, b); n != 0 {
		t.Fatalf("已關閉的作者不能留下評價：%d", n)
	}
}
