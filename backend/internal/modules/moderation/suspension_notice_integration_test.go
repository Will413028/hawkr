//go:build integration

package moderation

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func endedStates(events []MeasureEnded) []SuspensionAfter {
	out := make([]SuspensionAfter, len(events))
	for i, e := range events {
		out[i] = e.Suspension
	}
	return out
}

func TestEndingASuspensionSaysWhetherTheStoreIsStillSuspended(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ended := record[MeasureEnded](f)
	_, s := f.open(t)
	first, second := f.riskSuspend(t, s.StoreID), f.riskSuspend(t, s.StoreID)
	f.endRisk(t, first)
	f.endRisk(t, f.measureOf(t, second.ID))
	if got := endedStates(ended.all()); !slices.Equal(got, []SuspensionAfter{SuspensionContinues, SuspensionLifted}) {
		t.Fatalf("先後結束兩筆：%v", got)
	}
}

func TestRevokingASuspensionSaysWhetherTheStoreIsStillSuspended(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	revoked := record[MeasureRevoked](f)
	_, s := f.open(t)
	first, second := f.riskSuspend(t, s.StoreID), f.riskSuspend(t, s.StoreID)
	f.revoke(t, first)
	f.revoke(t, second)
	got := revoked.all()
	if len(got) != 2 || got[0].Suspension != SuspensionContinues || got[1].Suspension != SuspensionLifted {
		t.Fatalf("撤銷兩筆：%+v", got)
	}
}

func TestEndingTwoSuspensionsAtOnceSaysContinuesOnlyOnce(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	ended := record[MeasureEnded](f)
	_, s := f.open(t)
	measures := []Measure{f.riskSuspend(t, s.StoreID), f.riskSuspend(t, s.StoreID)}
	f.afterCreation(measures[1])
	var wg sync.WaitGroup
	errs := make([]error, len(measures))
	for i, m := range measures {
		wg.Go(func() {
			_, errs[i] = f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: m.Version})
		})
	}
	wg.Wait()
	for _, err := range errs {
		must(t, err)
	}
	got := endedStates(ended.all())
	slices.Sort(got)
	if !slices.Equal(got, []SuspensionAfter{SuspensionContinues, SuspensionLifted}) {
		t.Fatalf("並行結束：%v", got)
	}
}

func TestAnExpiredSuspensionIsAnnouncedOnceWithTheStateOfTheStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	sanctions := f.module.Sanctions()
	ended := record[MeasureEnded](f)
	_, s := f.open(t)
	soon, later := f.now.Add(oneDay), f.now.Add(2*oneDay)
	first, second := f.riskMeasure(t, s.StoreID, &soon), f.riskMeasure(t, s.StoreID, &later)
	if err := sanctions.NotifyMeasureEnd(ctx, first.ID, soon); err == nil || len(ended.all()) != 0 {
		t.Fatalf("未到期不通知：%v", err)
	}
	f.now = soon
	must(t, sanctions.NotifyMeasureEnd(ctx, first.ID, soon))
	must(t, sanctions.NotifyMeasureEnd(ctx, first.ID, soon))
	f.now = later
	must(t, sanctions.NotifyMeasureEnd(ctx, second.ID, later))
	if got := endedStates(ended.all()); !slices.Equal(got, []SuspensionAfter{SuspensionContinues, SuspensionLifted}) {
		t.Fatalf("到期兩筆：%v", got)
	}
}

func TestASuspensionEndedEarlyIsNotAnnouncedAgainAtItsOldEndTime(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	ended := record[MeasureEnded](f)
	_, s := f.open(t)
	ends := f.now.Add(oneDay)
	m := f.riskMeasure(t, s.StoreID, &ends)
	f.endRisk(t, m)
	f.now = ends
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, ends))
	queued, err := f.module.Sanctions().SweepMeasureEndNotices(ctx)
	must(t, err)
	if queued != 0 || len(ended.all()) != 1 {
		t.Fatalf("提前解除後不再通知：補排 %d、事件 %d", queued, len(ended.all()))
	}
}

func TestTheSweepSchedulesTheEndNoticeOfASuspensionThatLostItsJob(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	ends := f.now.Add(oneDay)
	m := f.riskMeasure(t, s.StoreID, &ends)
	const queuedJobs = "SELECT count(*) FROM " + jobs.Schema + ".river_job WHERE kind = 'moderation.notify_measure_end' AND args->>'measure_id' = $1::uuid::text"
	if n := f.countRows(t, queuedJobs, m.ID); n != 1 {
		t.Fatalf("建立停權時排一次：%d", n)
	}
	f.exec(t, "DELETE FROM "+jobs.Schema+".river_job WHERE kind = 'moderation.notify_measure_end'")
	f.now = ends
	queued, err := f.module.Sanctions().SweepMeasureEndNotices(ctx)
	must(t, err)
	if n := f.countRows(t, queuedJobs, m.ID); queued != 1 || n != 1 {
		t.Fatalf("補排：queued=%d jobs=%d", queued, n)
	}
}

func TestOnlyAScheduledTerminationAnnouncesWhenItTakesEffect(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	took := record[TerminationTookEffect](f)
	_, noticed := f.open(t)
	_, immediate := f.open(t)
	now := f.terminate(t, immediate.StoreID, seller.GroundCeasedBusiness)
	f.enterClosing(t, now)
	if len(took.all()) != 0 {
		t.Fatalf("立即終止只有建立那一則：%+v", took.all())
	}
	later := f.terminate(t, noticed.StoreID, seller.GroundNotice)
	f.now = later.StartsAt
	f.enterClosing(t, later)
	f.enterClosing(t, later)
	got := took.all()
	if len(got) != 1 || got[0].MeasureID != later.ID || got[0].AppealDeadline == nil || !got[0].AppealDeadline.Equal(later.StartsAt.Add(4416*time.Hour)) {
		t.Fatalf("預告終止生效發一次：%+v", got)
	}
}

func TestATerminationAppealedDuringItsNoticeOffersNoSecondAppeal(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	took := record[TerminationTookEffect](f)
	accountID, s := f.open(t)
	m := f.terminate(t, s.StoreID, seller.GroundNotice)
	f.appeal(t, accountID, f.measureOf(t, m.ID), "沒有這回事")
	f.now = m.StartsAt
	f.enterClosing(t, m)
	got := took.all()
	if len(got) != 1 || got[0].AppealDeadline != nil {
		t.Fatalf("已申覆過就不再提示申覆期限：%+v", got)
	}
}

func TestAnAcceptedRequestSaysWhetherTheStoreIsStillSuspended(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	decided := record[MeasureRequestDecided](f)
	accountID, s := f.open(t)
	first, second := f.riskSuspend(t, s.StoreID), f.riskSuspend(t, s.StoreID)
	f.appeal(t, accountID, f.measureOf(t, first.ID), "沒有這回事")
	f.decideAppeal(t, first.ID, RequestAccepted, "查證屬實")
	f.remediate(t, accountID, second.ID, "已補正", "proof.png")
	_, err := f.decideRemediation(second.ID, idfixture.Admin(9), RequestAccepted, "同意")
	must(t, err)
	got := decided.all()
	if len(got) != 2 || got[0].Suspension != SuspensionContinues || got[1].Suspension != SuspensionLifted {
		t.Fatalf("裁定成立：%+v", got)
	}
}
