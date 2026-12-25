//go:build integration

package app

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestSubmitTurnWaitsForAClosingBuyerAndIsRejected(t *testing.T) {
	w := newQuoteWorld(t)
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	defer cancel()
	submit := func(clientID uuid.UUID) error {
		_, err := w.procurement.SubmitTurn(ctx, procurement.SubmitTurnInput{BuyerID: w.buyerID, Message: "我要三件外套", ClientRequestID: clientID, Locale: uitext.ZhTW})
		return err
	}
	rows := func() [3]int {
		return [3]int{
			w.count("procurement.requests WHERE buyer_id = $1", w.buyerID),
			w.count("procurement.conversations WHERE buyer_id = $1", w.buyerID),
			w.count("procurement.agent_runs WHERE buyer_id = $1", w.buyerID),
		}
	}
	before := rows()
	first := uuid.New()
	w.must(submit(first))
	open := rows()
	if open != [3]int{before[0] + 1, before[1] + 1, before[2] + 1} {
		t.Fatalf("open buyer: rows = %v, before = %v", open, before)
	}

	closing, err := w.d.Pool().Begin(ctx)
	w.must(err)
	defer func() { _ = closing.Rollback(context.Background()) }()
	_, err = closing.Exec(ctx, `SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE`, w.buyerID)
	w.must(err)
	_, err = closing.Exec(ctx, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now() WHERE buyer_id = $1`, w.buyerID)
	w.must(err)

	result := make(chan error, 1)
	go func() { result <- submit(uuid.New()) }()
	for w.count(`pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR KEY SHARE%'`) == 0 {
		select {
		case err := <-result:
			t.Fatalf("關閉買家的 transaction 尚未 commit，送出就結束了：%v", err)
		case <-ctx.Done():
			t.Fatal("逾時：送出沒有卡在買家列的鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
	w.must(closing.Commit(ctx))

	if err := <-result; apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("concurrent close: err = %v", err)
	}
	if err := submit(first); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("resend after close: err = %v", err)
	}
	if got := rows(); got != open {
		t.Fatalf("closed buyer: rows = %v, want %v", got, open)
	}
}
