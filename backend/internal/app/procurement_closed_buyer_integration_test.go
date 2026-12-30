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

func TestSubmitTurnDoesNotWaitForAClosingBuyerAndIsRejectedOnceClosed(t *testing.T) {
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

	w.must(submit(uuid.New()))
	open = rows()
	w.must(closing.Commit(ctx))

	if err := submit(uuid.New()); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("submit after close: err = %v", err)
	}
	if err := submit(first); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("resend after close: err = %v", err)
	}
	if got := rows(); got != open {
		t.Fatalf("closed buyer: rows = %v, want %v", got, open)
	}
}
