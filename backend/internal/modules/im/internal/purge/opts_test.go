package purge

import (
	"context"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

func hasState(by []rivertype.JobState, want rivertype.JobState) bool {
	for _, st := range by {
		if st == want {
			return true
		}
	}
	return false
}

func TestEraseUniquenessHasRiverRequiredStates(t *testing.T) {
	t.Parallel()
	by := (ErasePartyArgs{}).InsertOpts().UniqueOpts.ByState
	for _, st := range []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	} {
		if !hasState(by, st) {
			t.Fatalf("ByState 缺 %s", st)
		}
	}
}

func TestRiverAcceptsInsertOpts(t *testing.T) {
	t.Parallel()
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]river.JobArgs{"erase": ErasePartyArgs{PartyKind: "BUYER", PartyID: idfixture.Buyer(1).UUID()}, "sweep": SweepArgs{}} {
		_, err := c.Insert(context.Background(), args, nil)
		if err != nil && (strings.Contains(err.Error(), "UniqueOpts") || strings.Contains(err.Error(), "InsertOpts")) {
			t.Fatalf("%s：River 拒絕排入選項：%v", name, err)
		}
		if err == nil {
			t.Fatalf("%s：預期連不上資料庫", name)
		}
	}
}

func TestSweepUniquenessIsPeriodWindow(t *testing.T) {
	t.Parallel()
	u := (SweepArgs{}).InsertOpts().UniqueOpts
	if u.ByPeriod != SweepInterval {
		t.Fatalf("ByPeriod = %v", u.ByPeriod)
	}
	if u.ByArgs || len(u.ByState) != 0 {
		t.Fatal("掃描的唯一性不該依參數或狀態")
	}
}

func TestEraseUniquenessKeysIncludeTheKind(t *testing.T) {
	t.Parallel()
	opts := (ErasePartyArgs{}).InsertOpts()
	if !opts.UniqueOpts.ByArgs {
		t.Fatal("唯一性要看參數")
	}
	if (ErasePartyArgs{PartyKind: "BUYER", PartyID: idfixture.Store(7).UUID()}) == (ErasePartyArgs{PartyKind: "STORE", PartyID: idfixture.Store(7).UUID()}) {
		t.Fatal("不同身分的參數相等")
	}
}
