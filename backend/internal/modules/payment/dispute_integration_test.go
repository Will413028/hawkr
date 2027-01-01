//go:build integration

package payment_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const kindDisputeSync = "payment.dispute_sync"

func setupDispute(t *testing.T) *chargeFixture {
	t.Helper()
	f := setupCharge(t)
	f.fake.Clock = func() time.Time { return f.now }
	return f
}

func (f *chargeFixture) syncDispute(t *testing.T, id string) {
	t.Helper()
	f.now = f.now.Add(time.Second)
	again, err := f.module.SyncPaymentDispute(context.Background(), id)
	must(t, err)
	if again {
		t.Fatalf("爭議 %s 還有未處理的事件", id)
	}
}

func (f *chargeFixture) sweepDisputes(t *testing.T) []string {
	t.Helper()
	f.clearJobs()
	queued, err := f.module.SweepPaymentDisputes(context.Background())
	must(t, err)
	ids := f.disputeJobs(t)
	if queued != len(ids) {
		t.Fatalf("回報排了 %d 個，job %v", queued, ids)
	}
	slices.Sort(ids)
	return ids
}

func (f *chargeFixture) disputeJobs(t *testing.T) []string {
	t.Helper()
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	var out []string
	for _, a := range f.jobs.args {
		if a.Kind() != kindDisputeSync {
			continue
		}
		raw, err := json.Marshal(a)
		must(t, err)
		var v struct {
			DisputeID string `json:"dispute_id"`
		}
		must(t, json.Unmarshal(raw, &v))
		out = append(out, v.DisputeID)
	}
	return out
}

func (f *chargeFixture) disputes(t *testing.T, orderNos ...string) map[string]OrderDisputes {
	t.Helper()
	rows, err := f.module.DisputesByOrderNos(context.Background(), orderNos)
	must(t, err)
	out := map[string]OrderDisputes{}
	for _, r := range rows {
		out[r.OrderNo] = r
	}
	if len(out) != len(rows) {
		t.Fatalf("同一張訂單回了多列：%+v", rows)
	}
	return out
}

func (f *chargeFixture) wantOpen(t *testing.T, orderNo string) {
	t.Helper()
	d, ok := f.disputes(t, orderNo)[orderNo]
	if !ok || !d.HasOpen {
		t.Fatalf("訂單 %s 應有未結束的爭議：%+v 有列=%v", orderNo, d, ok)
	}
}

func (f *chargeFixture) wantClosed(t *testing.T, orderNo string, at time.Time) {
	t.Helper()
	d, ok := f.disputes(t, orderNo)[orderNo]
	if !ok || d.HasOpen || d.LastClosedAt == nil || !d.LastClosedAt.Equal(at) {
		t.Fatalf("訂單 %s 應在 %v 結束：%+v 有列=%v", orderNo, at, d, ok)
	}
}

func (f *chargeFixture) disputeRows(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM payment.disputes")
}

func (f *chargeFixture) setDispute(t *testing.T, id string, status ChargeDisputeStatus) {
	t.Helper()
	must(t, f.fake.SetDisputeStatus(id, status))
}

func (f *chargeFixture) openOn(t *testing.T, orderNo string, status ChargeDisputeStatus) string {
	t.Helper()
	id := f.fake.OpenDispute(f.externalOf(t, orderNo), status)
	f.syncDispute(t, id)
	return id
}

func TestADisputeEventOnlyQueuesTheSyncWhichStoresTheDisputeAndMarksTheEventProcessed(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-1", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-1"), ChargeDisputeNeedsResponse)
	f.clearJobs()
	f.receive(t, "evt_created", id)
	if got := f.disputeJobs(t); len(got) != 1 || got[0] != id {
		t.Fatalf("job=%v", got)
	}
	if f.processed(t, "evt_created") || f.disputeRows(t) != 0 || f.fake.DisputeGets() != 0 {
		t.Fatalf("handler 不該處理事件或讀 provider：已處理=%v 列=%d 讀=%d", f.processed(t, "evt_created"), f.disputeRows(t), f.fake.DisputeGets())
	}
	f.syncDispute(t, id)
	if !f.processed(t, "evt_created") {
		t.Fatal("同步之後事件應標為已處理")
	}
	f.wantOpen(t, "D-1")
	if d := f.disputes(t, "D-1")["D-1"]; d.LastClosedAt != nil {
		t.Fatalf("沒結束過的爭議不該有結束時間：%+v", d)
	}
	if got := f.text(t, "SELECT status || ' ' || external_payment_id FROM payment.disputes"); got != "needs_response "+f.externalOf(t, "D-1") {
		t.Fatalf("列=%s", got)
	}
	f.noViolations(t)
}

func TestDisputeUpdatesAndTheCloseTimeFollowTheProvider(t *testing.T) {
	t.Parallel()
	for _, closed := range []ChargeDisputeStatus{ChargeDisputeWon, ChargeDisputeLost, ChargeDisputeWarningClosed, ChargeDisputePrevented} {
		t.Run(string(closed), func(t *testing.T) {
			t.Parallel()
			f := setupDispute(t)
			f.paidPayment(t, "D-2", 100)
			id := f.openOn(t, "D-2", ChargeDisputeNeedsResponse)
			f.setDispute(t, id, ChargeDisputeUnderReview)
			f.syncDispute(t, id)
			f.wantOpen(t, "D-2")
			if got := f.text(t, "SELECT status FROM payment.disputes"); got != "under_review" {
				t.Fatalf("狀態=%s", got)
			}
			f.setDispute(t, id, closed)
			f.syncDispute(t, id)
			closedAt := f.now
			f.wantClosed(t, "D-2", closedAt)
			f.now = f.now.Add(time.Hour)
			f.syncDispute(t, id)
			f.wantClosed(t, "D-2", closedAt)
			if f.disputeRows(t) != 1 {
				t.Fatalf("列=%d", f.disputeRows(t))
			}
		})
	}
}

func TestALostDisputeThatIsAppealedBecomesOpenAgainAndGetsANewCloseTime(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-3", 100)
	id := f.openOn(t, "D-3", ChargeDisputeLost)
	f.wantClosed(t, "D-3", f.now)
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeAppealNeedsResponse)
	f.syncDispute(t, id)
	f.wantOpen(t, "D-3")
	if d := f.disputes(t, "D-3")["D-3"]; d.LastClosedAt != nil {
		t.Fatalf("申訴中不該留結束時間：%+v", d)
	}
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, id, ChargeDisputeLost)
	f.syncDispute(t, id)
	f.wantClosed(t, "D-3", f.now)
}

func TestRedeliveredAndReorderedDisputeEventsConvergeOnTheProviderState(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-4", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-4"), ChargeDisputeWon)
	f.receive(t, "evt_closed", id)
	f.syncDispute(t, id)
	closedAt := f.now
	f.receive(t, "evt_created", id)
	f.receive(t, "evt_closed", id)
	f.syncDispute(t, id)
	f.wantClosed(t, "D-4", closedAt)
	if f.disputeRows(t) != 1 || !f.processed(t, "evt_closed") || !f.processed(t, "evt_created") {
		t.Fatalf("列=%d closed 已處理=%v created 已處理=%v", f.disputeRows(t), f.processed(t, "evt_closed"), f.processed(t, "evt_created"))
	}
}

func TestAnOlderDisputeReadNeverOverwritesANewerOne(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-5", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-5"), ChargeDisputeNeedsResponse)
	f.fake.AfterNextGetDispute(func() {
		f.setDispute(t, id, ChargeDisputeWon)
		f.syncDispute(t, id)
	})
	f.syncDispute(t, id)
	if got := f.text(t, "SELECT status FROM payment.disputes"); got != "won" {
		t.Fatalf("較舊的讀取蓋掉了較新的：%s", got)
	}
	if d := f.disputes(t, "D-5")["D-5"]; d.HasOpen || d.LastClosedAt == nil {
		t.Fatalf("爭議=%+v", d)
	}
}

func TestADisputeReadThatFailsLeavesTheEventUnprocessed(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-6", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-6"), ChargeDisputeNeedsResponse)
	f.receive(t, "evt_fail", id)
	f.fake.FailDisputeGet(errors.New("逾時"))
	if _, err := f.module.SyncPaymentDispute(context.Background(), id); err == nil {
		t.Fatal("讀取失敗應回錯誤")
	}
	if f.processed(t, "evt_fail") || f.disputeRows(t) != 0 {
		t.Fatalf("已處理=%v 列=%d", f.processed(t, "evt_fail"), f.disputeRows(t))
	}
}

func TestTheSweepRecoversDisputesWhoseEventsWereNeverDelivered(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-7", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-7"), ChargeDisputeNeedsResponse)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("缺列的爭議沒有排同步：%v", got)
	}
	f.syncDispute(t, id)
	f.wantOpen(t, "D-7")
	if got := f.sweepDisputes(t); len(got) != 0 {
		t.Fatalf("剛讀過、狀態相同的爭議又排了：%v", got)
	}
	f.setDispute(t, id, ChargeDisputeWon)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("狀態不同的爭議沒有排同步：%v", got)
	}
	f.syncDispute(t, id)
	f.wantClosed(t, "D-7", f.now)
	f.now = f.now.Add(7 * time.Hour)
	if got := f.sweepDisputes(t); len(got) != 0 {
		t.Fatalf("已結束且狀態相同的爭議又排了：%v", got)
	}
	f.noViolations(t)
}

func TestTheSweepRereadsOpenDisputesThatWereNotReadForSixHoursEvenWhenTheListNoLongerCoversThem(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-8", 100)
	id := f.openOn(t, "D-8", ChargeDisputeNeedsResponse)
	f.now = f.now.Add(4 * 365 * 24 * time.Hour)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("久未讀的未結束爭議沒有排同步：%v", got)
	}
	f.syncDispute(t, id)
	f.now = f.now.Add(5 * time.Hour)
	if got := f.sweepDisputes(t); len(got) != 0 {
		t.Fatalf("六小時內讀過的爭議又排了：%v", got)
	}
}

func TestTheSweepRequeuesDisputeEventsLeftUnprocessedForAMinute(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-9", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-9"), ChargeDisputeNeedsResponse)
	f.now = f.now.Add(4 * 365 * 24 * time.Hour)
	f.receive(t, "evt_stuck", id)
	if got := f.sweepDisputes(t); len(got) != 0 {
		t.Fatalf("剛收到的事件不該補排：%v", got)
	}
	f.now = f.now.Add(2 * time.Minute)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("沒處理的爭議事件沒有補排：%v", got)
	}
}

func TestAFailedDisputeListIsReportedByTheSweep(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.fake.FailDisputeList(errors.New("逾時"))
	if _, err := f.module.SweepPaymentDisputes(context.Background()); err == nil {
		t.Fatal("列表失敗應回錯誤")
	}
}

func TestOneOpenDisputeAmongSeveralKeepsThePaymentOpenAndTheLastCloseWins(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-10", 100)
	first := f.openOn(t, "D-10", ChargeDisputeWon)
	firstClosed := f.now
	f.now = f.now.Add(time.Hour)
	second := f.openOn(t, "D-10", ChargeDisputeNeedsResponse)
	d := f.disputes(t, "D-10")["D-10"]
	if !d.HasOpen || d.LastClosedAt == nil || !d.LastClosedAt.Equal(firstClosed) || first == second {
		t.Fatalf("爭議=%+v", d)
	}
	f.now = f.now.Add(time.Hour)
	f.setDispute(t, second, ChargeDisputeLost)
	f.syncDispute(t, second)
	f.wantClosed(t, "D-10", f.now)
}

func TestADisputeOfAMultiStoreCheckoutCoversEveryOrder(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.order("D-11a", idfixture.Buyer(11), idfixture.Store(7), 100)
	f.order("D-11b", idfixture.Buyer(11), idfixture.Store(8), 200)
	f.order("D-11c", idfixture.Buyer(11), idfixture.Store(9), 300)
	ctx := context.Background()
	p, err := f.pay(ctx, idfixture.Buyer(11), "D-11a", "D-11b")
	must(t, err)
	_, err = f.pay(ctx, idfixture.Buyer(11), "D-11c")
	must(t, err)
	must(t, f.fake.Settle(f.externalOf(t, "D-11a"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	f.openOn(t, "D-11a", ChargeDisputeNeedsResponse)
	got := f.disputes(t, "D-11a", "D-11b", "D-11c", "D-missing")
	if len(got) != 2 || !got["D-11a"].HasOpen || !got["D-11b"].HasOpen {
		t.Fatalf("爭議=%+v", got)
	}
}

func TestADisputeOfASupersededIntentIsMatchedToThePayment(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	_, oldExt, newExt := f.repay(t, "D-12")
	id := f.fake.OpenDispute(oldExt, ChargeDisputeNeedsResponse)
	f.syncDispute(t, id)
	f.wantOpen(t, "D-12")
	if got := f.text(t, "SELECT external_payment_id FROM payment.disputes"); got != oldExt || got == newExt {
		t.Fatalf("外部付款=%s，舊 %s 新 %s", got, oldExt, newExt)
	}
}

func TestAnUnknownDisputeStatusIsStoredAsIsAndCountsAsOpen(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-13", 100)
	f.openOn(t, "D-13", ChargeDisputeStatus("brand_new_state"))
	f.wantOpen(t, "D-13")
	if got := f.text(t, "SELECT status FROM payment.disputes"); got != "brand_new_state" {
		t.Fatalf("狀態=%s", got)
	}
	if !strings.Contains(f.logs.String(), "level=WARN") || !strings.Contains(f.logs.String(), "brand_new_state") {
		t.Fatalf("log=%s", f.logs.String())
	}
}

func TestADisputeThatMatchesNoPaymentIsLoggedWithoutARowAndItsEventProcessed(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	id := f.fake.OpenDispute("fake_pi_elsewhere", ChargeDisputeNeedsResponse)
	f.receive(t, "evt_orphan", id)
	f.syncDispute(t, id)
	if f.disputeRows(t) != 0 || !f.processed(t, "evt_orphan") {
		t.Fatalf("列=%d 已處理=%v", f.disputeRows(t), f.processed(t, "evt_orphan"))
	}
	if !strings.Contains(f.logs.String(), "level=ERROR") || !strings.Contains(f.logs.String(), id) {
		t.Fatalf("log=%s", f.logs.String())
	}
}

func TestADisputeWithAnyProviderIDReachesTheSync(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-14", 100)
	id := "pdp_without_the_usual_prefix"
	f.fake.OpenDisputeAs(id, f.externalOf(t, "D-14"), ChargeDisputeNeedsResponse)
	f.clearJobs()
	f.receive(t, "evt_prefix", id)
	if got := f.disputeJobs(t); len(got) != 1 || got[0] != id {
		t.Fatalf("job=%v", got)
	}
	f.syncDispute(t, id)
	f.wantOpen(t, "D-14")
	if !f.processed(t, "evt_prefix") {
		t.Fatal("同步之後事件應標為已處理")
	}
}

func TestThePaymentSweepLeavesAStaleDisputeEventForTheDisputeSweep(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-15", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-15"), ChargeDisputeNeedsResponse)
	f.receive(t, "evt_left", id)
	f.now = f.now.Add(2 * time.Minute)
	f.clearJobs()
	_, _, err := f.module.SweepPayments(context.Background())
	must(t, err)
	if got := f.disputeJobs(t); len(got) != 0 || f.processed(t, "evt_left") {
		t.Fatalf("付款補掃動了爭議事件：job=%v 已處理=%v", got, f.processed(t, "evt_left"))
	}
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("爭議補掃沒有排：%v", got)
	}
}

func TestTheSweepFindsAClosedDisputeThatWasReopenedMonthsLaterWithoutAnEvent(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-16", 100)
	id := f.disputeOf(t, "D-16", ChargeDisputeLost, 100, 100)
	f.now = f.now.Add(400 * 24 * time.Hour)
	f.setDispute(t, id, ChargeDisputeAppealNeedsResponse)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("重開的爭議沒有排同步：%v", got)
	}
	f.syncDispute(t, id)
	f.wantOpen(t, "D-16")
}

func TestAnAppealThatWasNeverReadStillMovesTheCloseTime(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-17", 100)
	id := f.openOn(t, "D-17", ChargeDisputeLost)
	f.now = f.now.Add(90 * 24 * time.Hour)
	f.setDispute(t, id, ChargeDisputeWon)
	f.syncDispute(t, id)
	f.wantClosed(t, "D-17", f.now)
}

func TestPaymentEventsAreStoredWithoutTheirBody(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.paidPayment(t, "D-18", 100)
	id := f.fake.OpenDispute(f.externalOf(t, "D-18"), ChargeDisputeNeedsResponse)
	f.receive(t, "evt_evidence", id+"|shipping_address")
	f.receive(t, "evt_billing", f.externalOf(t, "D-18")+"|billing_details")
	for event, want := range map[string]string{"evt_evidence": "dispute/" + id, "evt_billing": f.externalOf(t, "D-18")} {
		if got := f.text(t, "SELECT convert_from(payload, 'UTF8') FROM inbox.events WHERE event_id = $1", event); got != want {
			t.Errorf("%s：payload=%s", event, got)
		}
	}
}

func TestTheSweepStopsRetryingAnUnmatchedDisputeAfterThirtyDays(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	id := f.fake.OpenDispute("fake_pi_from_elsewhere", ChargeDisputeNeedsResponse)
	if got := f.sweepDisputes(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("新的缺列爭議沒有排同步：%v", got)
	}
	f.now = f.now.Add(31 * 24 * time.Hour)
	if got := f.sweepDisputes(t); len(got) != 0 {
		t.Fatalf("對不到付款的舊爭議還在排：%v", got)
	}
}
