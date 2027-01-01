//go:build integration

package turn_test

import (
	"context"
	"errors"
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type departingExtractor struct{ leave func() error }

func (e departingExtractor) Extract(context.Context, string, slots.Set) (slots.Patch, error) {
	quantity := int64(3)
	return slots.Patch{Quantity: &quantity}, e.leave()
}

func TestATurnOfABuyerWhoLeavesDuringTheModelCallWritesNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.submit("我要三件外套", uitext.ZhTW)
	leave := func() error {
		_, err := f.d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at) VALUES ($1::uuid, $2::uuid, 'CLOSED', '買家', now(), now(), now())`, buyer, idfixture.Account(idfixture.Number(buyer.UUID())+1000))
		return err
	}
	if err := f.runWith(ctx, id, f.executor(departingExtractor{leave: leave})); err != nil {
		t.Fatal(err)
	}
	if r := f.run(id); r.Status != run.StatusCancelled {
		t.Fatalf("寫結果前要再查買家，狀態 %s", r.Status)
	}
	if n := f.count("SELECT count(*) FROM procurement.turns") + f.count("SELECT count(*) FROM procurement.request_revisions"); n != 0 {
		t.Fatalf("已離開買家的結果不該寫入，%d 列", n)
	}
}

type refusingBuyers struct{ err error }

func (b refusingBuyers) RequireNotClosed(context.Context, ids.BuyerID) error { return b.err }

func TestSubmitRefusesADepartedBuyerBeforeWritingAnything(t *testing.T) {
	f := newFixture(t)
	closed := errors.New("buyer closed")
	_, err := turn.Submitter{Submitter: run.Submitter{DB: f.d, Ledger: f.ledger(), Jobs: f.jobs}, Buyers: refusingBuyers{err: closed}}.
		Submit(context.Background(), turn.SubmitInput{BuyerID: buyer, Message: "我要三件外套", ClientRequestID: uuid.NewV7(), Locale: uitext.ZhTW})
	if !errors.Is(err, closed) {
		t.Fatalf("離開後的送出 = %v", err)
	}
	if n := f.count("SELECT count(*) FROM procurement.agent_runs"); n != 0 {
		t.Fatalf("拒絕的送出寫了 %d 個 run", n)
	}
}
