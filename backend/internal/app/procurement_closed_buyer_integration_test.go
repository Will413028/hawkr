//go:build integration

package app

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestSubmitTurnForAClosedBuyerIsRejectedAndWritesNothing(t *testing.T) {
	w := newQuoteWorld(t)
	submit := func() error {
		_, err := w.procurement.SubmitTurn(w.ctx, procurement.SubmitTurnInput{BuyerID: w.buyerID, Message: "我要三件外套", ClientRequestID: uuid.New(), Locale: uitext.ZhTW})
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
	w.must(submit())
	open := rows()
	if open != [3]int{before[0] + 1, before[1] + 1, before[2] + 1} {
		t.Fatalf("open buyer: rows = %v, before = %v", open, before)
	}
	w.exec(`UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now() WHERE buyer_id = $1`, w.buyerID)
	if err := submit(); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("closed buyer: err = %v", err)
	}
	if got := rows(); got != open {
		t.Fatalf("closed buyer: rows = %v, want %v", got, open)
	}
}
