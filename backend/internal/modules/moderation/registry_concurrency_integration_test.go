//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) terminateIn(ctx context.Context, storeID ids.StoreID) error {
	_, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureTermination, Statement: "終止合作", Note: "內部紀錄",
		Termination: &TerminationBasis{Ground: seller.GroundOtherSerious},
	})
	return err
}

func (f *fixture) storeHolds(t *testing.T, storeID ids.StoreID) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE subject_kind = 'STORE' AND subject_id = $1::uuid::text", storeID)
}

func TestSanctionsOfUnrelatedAccountsRegisterTheirHoldsAtTheSameTimeWithoutDeadlock(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, first, _ := f.terminated(t, seller.GroundCeasedBusiness)
	_, second, _ := f.terminated(t, seller.GroundCeasedBusiness)
	f.now = f.now.Add(24 * time.Hour)
	firstBefore, secondBefore := f.storeHolds(t, first.StoreID), f.storeHolds(t, second.StoreID)

	testdb.MeetBeforeCommit(t, f.db,
		func(ctx context.Context) error { return f.terminateIn(ctx, first.StoreID) },
		func(ctx context.Context) error { return f.terminateIn(ctx, second.StoreID) })

	if a, b := f.storeHolds(t, first.StoreID), f.storeHolds(t, second.StoreID); a != firstBefore+1 || b != secondBefore+1 {
		t.Fatalf("前提：兩個處分都要登記店家保留：%d→%d、%d→%d", firstBefore, a, secondBefore, b)
	}
}

func TestSanctionRegisteringAHoldWaitsForARetirementOfAnotherStoreAndBothSucceed(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, closed := f.closedStore(t)
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	_, other, _ := f.terminated(t, seller.GroundCeasedBusiness)
	f.now = f.now.Add(24 * time.Hour)
	before := f.storeHolds(t, other.StoreID)
	h := f.holdPurgeAtRetirement(t, closed.StoreID)
	var sanctionErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		sanctionErr = f.terminateIn(context.Background(), other.StoreID)
	}()
	deadline := time.After(10 * time.Second)
	for f.countRows(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'advisory'") < 2 {
		select {
		case <-done:
			t.Fatalf("登記要等正在查保留的退場：%v", sanctionErr)
		case <-deadline:
			t.Fatal("等不到登記被擋住")
		case <-time.After(20 * time.Millisecond):
		}
	}
	h.release(t)
	<-done
	must(t, sanctionErr)
	if !f.retired(t, closed.StoreID) || f.storeHolds(t, other.StoreID) != before+1 {
		t.Fatalf("退場與登記都要成功：retired=%v holds=%d", f.retired(t, closed.StoreID), f.storeHolds(t, other.StoreID))
	}
}
