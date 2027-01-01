//go:build integration

package procurement

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type departingBuyers struct {
	*buyer.Module
	leave func()
}

func (d departingBuyers) RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error {
	if err := d.Module.RequireNotClosed(ctx, buyerID); err != nil {
		return err
	}
	d.leave()
	return nil
}

func insertBuyer(ctx context.Context, t *testing.T, f *erasureFixture, buyerID ids.BuyerID, status string) {
	t.Helper()
	exec(ctx, t, f.d, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
		VALUES ($1::uuid, $3::uuid, $2::text, '買家', now(), now(), CASE WHEN $2::text = 'CLOSED' THEN now() END, CASE WHEN $2::text = 'CLOSED' THEN now() END)`, buyerID, status, idfixture.Account(idfixture.Number(buyerID.UUID())+1000))
}

func TestABuyerLeavingAfterTheEntryCheckDoesNotWaitAndTheWriteStands(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), false)
	insertBuyer(ctx, t, f, idfixture.Buyer(41), "ACTIVE")
	exec(ctx, t, f.d, `UPDATE procurement.agent_runs SET status = 'SUCCEEDED', run_type = 'CANDIDATE_SEARCH', conversation_id = NULL, quota_period_start = NULL, candidate_set_id = $2 WHERE id = $1`, c.run, c.candidateSet)
	exec(ctx, t, f.d, `UPDATE procurement.requests SET status = 'MATCHING' WHERE id = $1`, c.request)
	queue, err := jobs.NewInsertOnly(f.d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	events.Subscribe(bus, f.m.OnBuyerDeleted)
	now := func() time.Time { return f.now }
	buyers := buyer.New(buyer.Deps{
		NewID:  uuid.NewV7,
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.d, Events: bus, Jobs: queue, Now: now, Preservation: preservation.New(preservation.Deps{DB: f.d, Now: now}),
		Media: media.New(media.Deps{Logger: slog.New(slog.DiscardHandler), DB: f.d, Jobs: queue, Store: mediatest.NewMemoryStore().ObjectStore(), NewID: uuid.NewV7, Now: now}),
	})
	f.m.buyers = departingBuyers{Module: buyers, leave: func() {
		leaving, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := buyers.CloseForDeletion(leaving, idfixture.Buyer(41)); err != nil {
			t.Errorf("買家離開的交易不該等寫入：%v", err)
		}
	}}
	in := ToggleSelectionInput{BuyerID: idfixture.Buyer(41), RequestID: c.request, CandidateSetID: c.candidateSet, CandidateID: c.candidate, Selected: true}
	if err := f.m.ToggleSelection(ctx, in); err != nil {
		t.Fatalf("檢查通過後的寫入要成立：%v", err)
	}
	f.want("寫入成立", "candidates", "id = $1 AND selected_at IS NOT NULL", 1, c.candidate)
	in.Selected = false
	if err := f.m.ToggleSelection(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("離開後的新寫入要照舊拒絕：%v", err)
	}
	f.want("拒絕的寫入", "candidates", "id = $1 AND selected_at IS NOT NULL", 1, c.candidate)
}

func TestLateRowsOfAnErasableBuyerAreSweptAway(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	q := store.New(f.d.Pool())
	demand := seed(ctx, t, q, idfixture.Buyer(51), false)
	lateRun := seed(ctx, t, q, idfixture.Buyer(52), false)
	lateSet := seed(ctx, t, q, idfixture.Buyer(53), false)
	exec(ctx, t, f.d, `UPDATE procurement.agent_runs SET run_type = 'CANDIDATE_SEARCH', conversation_id = NULL, quota_period_start = NULL WHERE id = $1`, lateRun.run)
	for _, anonymized := range []struct {
		c    chain
		drop []string
	}{
		{lateRun, []string{"conversations", "candidate_sets", "usage"}},
		{lateSet, []string{"conversations", "agent_runs", "usage"}},
	} {
		for _, table := range anonymized.drop {
			exec(ctx, t, f.d, `DELETE FROM procurement.`+table+` WHERE buyer_id = $1`, anonymized.c.buyer)
		}
		exec(ctx, t, f.d, `UPDATE procurement.requests SET buyer_id = NULL WHERE id = $1`, anonymized.c.request)
	}
	for _, buyerID := range []ids.BuyerID{idfixture.Buyer(51), idfixture.Buyer(52), idfixture.Buyer(53)} {
		insertBuyer(ctx, t, f, buyerID, "CLOSED")
	}
	if n, err := f.m.retention.SweepErase(ctx); err != nil || n != 3 {
		t.Fatalf("補掃要排入三位晚寫入的買家 = %d, %v", n, err)
	}
	for _, buyerID := range []ids.BuyerID{idfixture.Buyer(51), idfixture.Buyer(52), idfixture.Buyer(53)} {
		f.erase(buyerID)
	}
	f.want("晚寫入的需求", "requests", "id = $1", 0, demand.request)
	f.want("晚寫入的 run", "agent_runs", "buyer_id = '00000000-0000-7000-800b-000000000034'", 0)
	f.want("晚寫入的候選清單", "candidate_sets", "buyer_id = '00000000-0000-7000-800b-000000000035'", 0)
}
