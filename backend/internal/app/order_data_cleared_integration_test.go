//go:build integration

package app

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const clearAcceptanceJobs = "river.river_job WHERE kind = 'procurement.clear_acceptance_data'"

func (w *quoteWorld) cancelUnpaid(a procurement.QuoteAcceptance) {
	w.t.Helper()
	w.exec(`UPDATE ordering.orders SET payment_due_at = now() - interval '1 hour' WHERE order_no = $1`, a.OrderNo)
	w.must(w.ordering.CancelExpiredPayments(w.ctx))
	if state := w.acceptanceState(a.ID); state != "CANCELLED" {
		w.t.Fatalf("接受單狀態 = %s，要 CANCELLED", state)
	}
}

func (w *quoteWorld) ageCancelledOrder(a procurement.QuoteAcceptance) {
	w.t.Helper()
	w.exec(`UPDATE ordering.orders SET cancelled_at = now() - interval '200 days' WHERE order_no = $1`, a.OrderNo)
}

func (w *quoteWorld) purgeOrders() {
	w.t.Helper()
	var cursor uuid.UUID
	for {
		next, err := w.ordering.PurgePersonalData(w.ctx, cursor)
		w.must(err)
		if next == nil {
			return
		}
		cursor = *next
	}
}

func (w *quoteWorld) workClearJobs() {
	w.t.Helper()
	workers := river.NewWorkers()
	w.procurement.AddWorkers(workers)
	worker, err := jobs.NewWorker(w.d, workers, map[string]int{river.QueueDefault: 2}, nil, slog.New(slog.DiscardHandler))
	w.must(err)
	runCtx, cancel := context.WithCancel(w.ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(runCtx) }()
	deadline := time.Now().Add(30 * time.Second)
	for w.count(clearAcceptanceJobs+" AND (attempt = 0 OR state = 'running')")+w.count(procurementBuyerJobs+" AND state NOT IN ('completed', 'cancelled', 'discarded')") != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	w.must(<-stopped)
	var unfinished string
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT coalesce(string_agg(concat_ws(' ', kind, state::text, attempt::text, errors::text), E'\n'), '') FROM `+procurementBuyerJobs+` AND (state <> 'completed' OR attempt > 1)`).Scan(&unfinished))
	if unfinished != "" {
		w.t.Logf("停用或清除買家的 job 沒有一次做完：\n%s", unfinished)
	}
	if n := w.count(procurementBuyerJobs + " AND state <> 'completed'"); n != 0 {
		w.t.Fatalf("有 %d 個停用或清除買家的 job 沒有做完", n)
	}
	if n := w.count(clearAcceptanceJobs + " AND attempt = 0"); n != 0 {
		w.t.Fatalf("有 %d 個接受單清除 job 沒有被執行", n)
	}
}

func (w *quoteWorld) wantAcceptanceData(a procurement.QuoteAcceptance, cleared bool) {
	w.t.Helper()
	var hashGone, marked bool
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT request_hash IS NULL, order_data_cleared_at IS NOT NULL FROM procurement.buyer_quote_acceptances WHERE id = $1`, a.ID).Scan(&hashGone, &marked))
	if hashGone != cleared || marked != cleared {
		w.t.Fatalf("接受單 %s：request_hash 已清 = %v、order_data_cleared_at 有值 = %v，要 %v", a.ID, hashGone, marked, cleared)
	}
}

func (w *quoteWorld) publishCleared(acceptanceID *uuid.UUID) {
	w.t.Helper()
	w.must(w.d.InTx(w.ctx, func(ctx context.Context) error {
		return events.Publish(ctx, w.modules.bus, ordering.OrderPersonalDataCleared{
			OrderID: uuid.NewV7(), OrderNo: "O", QuoteAcceptanceID: acceptanceID, OccurredAt: w.now,
		})
	}))
}

func (w *quoteWorld) deleteBuyerAccount() {
	w.t.Helper()
	w.must(w.d.InTx(w.ctx, func(ctx context.Context) error {
		e := buyer.BuyerDeleted{BuyerID: w.buyerID, OccurredAt: time.Now()}
		if err := w.ordering.OnBuyerDeleted(ctx, e); err != nil {
			return err
		}
		return events.Publish(ctx, w.modules.bus, e)
	}))
	_, err := w.d.Pool().Exec(w.ctx, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), erasable_at = now() WHERE buyer_id = $1`, w.buyerID)
	w.must(err)
	w.must(w.d.InTx(w.ctx, func(ctx context.Context) error {
		e := buyer.BuyerErasable{BuyerID: w.buyerID}
		if err := w.ordering.OnBuyerErasable(ctx, e); err != nil {
			return err
		}
		return events.Publish(ctx, w.modules.bus, e)
	}))
}

func clearedWorld(t *testing.T) (*quoteWorld, procurement.AcceptSellerQuoteInput, procurement.QuoteAcceptance) {
	t.Helper()
	w := buildQuoteWorld(t, "PIECE", "first")
	in := w.quote(defaultTerms)
	a := w.accept(in)
	w.cancelUnpaid(a)
	w.ageCancelledOrder(a)
	w.purgeOrders()
	w.workClearJobs()
	return w, in, a
}

func TestPurgingTheOrderDeletesTheReferenceImagesAndTheAcceptanceHash(t *testing.T) {
	w, in, a := clearedWorld(t)
	w.wantAcceptanceData(a, true)
	w.wantImages(0, 1)
	w.wantAssets(true, "first")

	_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("清除後用同一把冪等鍵重送 = %v，要冪等衝突", err)
	}
	if n := w.count("procurement.buyer_quote_acceptances"); n != 1 {
		t.Fatalf("接受單 %d 筆，要 1", n)
	}
}

func TestReferenceImagesStayUntilEveryAcceptanceIsCleared(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first")
	in := w.quote(defaultTerms)
	first := w.accept(in)
	w.cancelUnpaid(first)
	in.ClientRequestID = uuid.NewV7()
	second := w.accept(in)

	w.ageCancelledOrder(first)
	w.purgeOrders()
	w.workClearJobs()
	w.wantAcceptanceData(first, true)
	w.wantAcceptanceData(second, false)
	w.wantImages(1, 0)
	w.wantAssets(false, "first")

	w.cancelUnpaid(second)
	w.ageCancelledOrder(second)
	w.purgeOrders()
	w.workClearJobs()
	w.wantAcceptanceData(second, true)
	w.wantImages(0, 1)
	w.wantAssets(true, "first")
}

func TestPurgingTheOrderOfADeletedConversationDeletesTheReferenceImages(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first")
	a := w.accept(w.quote(defaultTerms))
	w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, w.conversationID()))
	w.cancelUnpaid(a)
	w.wantImages(1, 0)
	w.ageCancelledOrder(a)
	w.purgeOrders()
	w.workClearJobs()
	w.wantAcceptanceData(a, true)
	w.wantImages(0, 1)
	w.wantAssets(true, "first")
}

func TestImagesAddedAfterTheClearAreDeletedWithTheConversation(t *testing.T) {
	w, _, _ := clearedWorld(t)
	w.must(w.attach(uploads("late")...))
	w.wantAssets(false, "late")
	w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, w.conversationID()))
	w.wantImages(0, 2)
	w.wantAssets(true, "first", "late")
}

func TestImagesAddedAfterTheClearAreDeletedWithTheAccount(t *testing.T) {
	w, _, a := clearedWorld(t)
	w.must(w.attach(uploads("late")...))
	w.wantAssets(false, "late")
	w.deleteBuyerAccount()
	w.workClearJobs()
	w.wantAcceptanceData(a, true)
	w.wantImages(0, 2)
	w.wantAssets(true, "first", "late")
}

func TestDeletingTheAccountBeforeTheOrderPurgeEndsInTheSameState(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first")
	a := w.accept(w.quote(defaultTerms))
	w.cancelUnpaid(a)
	w.deleteBuyerAccount()
	w.wantImages(1, 0)
	w.purgeOrders()
	w.workClearJobs()
	if n := w.count("procurement.buyer_quote_acceptances WHERE id = $1 AND buyer_id IS NULL AND request_hash IS NULL AND order_data_cleared_at IS NOT NULL", a.ID); n != 1 {
		t.Fatal("刪除帳號後的接受單要能完成清除")
	}
	w.wantImages(0, 1)
	w.wantAssets(true, "first")
}

func TestRepeatingTheAcceptanceDataClearChangesNothing(t *testing.T) {
	w, _, a := clearedWorld(t)
	snapshot := func() (out string) {
		w.must(w.d.Pool().QueryRow(w.ctx, `SELECT concat(a.order_data_cleared_at, '|', a.updated_at, '|', i.deleted_at)
FROM procurement.buyer_quote_acceptances a JOIN procurement.request_reference_images i ON i.request_id = a.request_id WHERE a.id = $1`, a.ID).Scan(&out))
		return out
	}
	before := snapshot()
	w.publishCleared(&a.ID)
	w.workClearJobs()
	if n := w.count(clearAcceptanceJobs + " AND state = 'completed'"); n != 2 {
		t.Fatalf("完成的清除 job = %d，要 2", n)
	}
	if after := snapshot(); after != before {
		t.Fatalf("重跑後 %q，原本 %q", after, before)
	}
}

func TestOnlyAQuoteOrderQueuesTheAcceptanceDataClearOncePerAcceptance(t *testing.T) {
	w := newQuoteWorld(t)
	w.publishCleared(nil)
	if n := w.count(clearAcceptanceJobs); n != 0 {
		t.Fatalf("非詢價訂單排了 %d 個清除 job", n)
	}
	id := uuid.NewV7()
	w.publishCleared(&id)
	w.publishCleared(&id)
	if n := w.count(clearAcceptanceJobs); n != 1 {
		t.Fatalf("同一張接受單排了 %d 個清除 job，要 1", n)
	}
}

const procurementBuyerJobs = "river.river_job WHERE kind IN ('procurement.purge_buyer', 'procurement.hide_buyer')"

const sweepJobs = "river.river_job WHERE kind = 'procurement.clear_acceptance_sweep'"

func (w *quoteWorld) workSweep() {
	w.t.Helper()
	queue, err := jobs.NewInsertOnly(w.d)
	w.must(err)
	logger := slog.New(slog.DiscardHandler)
	deps := procurementServeDeps(w.d, queue, w.modules.buyers, w.sellers, w.ordering, w.modules.buyers, w.media, w.modules.bus, logger)
	deps.Enqueuer = queue
	deps.Parties = accountParties(w.d)
	module := procurement.New(deps)
	workers := river.NewWorkers()
	module.AddWorkers(workers)
	worker, err := jobs.NewWorker(w.d, workers, map[string]int{river.QueueDefault: 2}, module.PeriodicJobs(), logger)
	w.must(err)
	runCtx, cancel := context.WithCancel(w.ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(runCtx) }()
	deadline := time.Now().Add(30 * time.Second)
	for (w.count(sweepJobs+" AND state = 'completed'") == 0 || w.count(clearAcceptanceJobs+" AND state <> 'discarded' AND (attempt = 0 OR state = 'running')") != 0) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	w.must(<-stopped)
	if n := w.count(sweepJobs + " AND state = 'completed'"); n != 1 {
		w.t.Fatalf("完成的補掃 job = %d，要 1", n)
	}
}

func purgedWorldWithoutClearJob(t *testing.T) (*quoteWorld, procurement.QuoteAcceptance) {
	t.Helper()
	w := buildQuoteWorld(t, "PIECE", "first")
	a := w.accept(w.quote(defaultTerms))
	w.cancelUnpaid(a)
	w.ageCancelledOrder(a)
	w.purgeOrders()
	if n := w.count(clearAcceptanceJobs); n != 1 {
		t.Fatalf("清除訂單後的清除 job = %d，要 1", n)
	}
	return w, a
}

func TestTheSweepRequeuesAClearedOrderWhoseJobWasLost(t *testing.T) {
	w, a := purgedWorldWithoutClearJob(t)
	w.exec(`DELETE FROM river.river_job WHERE kind = 'procurement.clear_acceptance_data'`)
	w.workSweep()
	w.wantAcceptanceData(a, true)
	w.wantImages(0, 1)
	w.wantAssets(true, "first")
}

func TestTheSweepRequeuesAClearedOrderWhoseJobWasDiscarded(t *testing.T) {
	w, a := purgedWorldWithoutClearJob(t)
	w.exec(`UPDATE river.river_job SET state = 'discarded', finalized_at = now() WHERE kind = 'procurement.clear_acceptance_data'`)
	w.workSweep()
	w.wantAcceptanceData(a, true)
	w.wantImages(0, 1)
	w.wantAssets(true, "first")
}

func TestTheSweepLeavesAnOrderThatIsNotClearedAlone(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first")
	a := w.accept(w.quote(defaultTerms))
	w.cancelUnpaid(a)
	w.workSweep()
	if n := w.count(clearAcceptanceJobs); n != 0 {
		t.Fatalf("訂單未清除卻排了 %d 個清除 job", n)
	}
	w.wantAcceptanceData(a, false)
	w.wantImages(1, 0)
}

func TestTheSweepReachesAcceptancesBeyondTheFirstPage(t *testing.T) {
	w, a := purgedWorldWithoutClearJob(t)
	w.exec(`DELETE FROM river.river_job WHERE kind = 'procurement.clear_acceptance_data'`)
	w.exec(`INSERT INTO procurement.buyer_quote_acceptances (
    id, buyer_id, request_id, publication_id, seller_response_id, seller_response_version, seller_response_payload_hash,
    seller_facing_hash, store_id, currency, goods_amount, shipping_amount, accepted_deal_price, state, order_no,
    payment_deadline, client_request_id, accepted_at, request_hash, created_at, updated_at)
SELECT ('00000000-0000-7000-8000-' || lpad(g::text, 12, '0'))::uuid, buyer_id, request_id, publication_id, seller_response_id, seller_response_version, seller_response_payload_hash,
    seller_facing_hash, store_id, currency, goods_amount, shipping_amount, accepted_deal_price, 'CANCELLED', 'UNCLEARED-' || g,
    payment_deadline, gen_random_uuid(), accepted_at, sha256('x'), created_at, updated_at
FROM procurement.buyer_quote_acceptances, generate_series(1, $2::int) AS g WHERE id = $1`, a.ID, procurement.AcceptanceSweepPageSize)
	w.workSweep()
	w.wantAcceptanceData(a, true)
	if n := w.count(clearAcceptanceJobs); n != 1 {
		t.Fatalf("清除 job = %d，只有訂單已清除的那一張要排", n)
	}
	w.wantImages(1, 0)
}
