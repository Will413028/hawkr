package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

func TestCrossPeriodWindow(t *testing.T) {
	utc := func(s string) time.Time {
		ts, err := time.Parse("2006-01-02T15:04:05Z", s)
		if err != nil {
			t.Fatalf("bad fixture %q: %v", s, err)
		}
		return ts
	}
	cases := []struct {
		name string
		at   string
		want CrossPeriodWindow
	}{
		{"單月 1 日 → open", "2026-09-01T04:00:00Z", WindowOpen},
		{"單月 2 日 → open", "2026-09-02T04:00:00Z", WindowOpen},
		{"單月 3 日 → closing", "2026-09-03T04:00:00Z", WindowClosing},
		{"單月 5 日 → closing", "2026-09-05T04:00:00Z", WindowClosing},
		{"單月 6 日 → closed", "2026-09-06T04:00:00Z", WindowClosed},
		{"單月 20 日 → closed", "2026-09-20T04:00:00Z", WindowClosed},
		{"雙月 1 日 → closed（不是 open）", "2026-10-01T04:00:00Z", WindowClosed},
		{"雙月 4 日 → closed（不是 closing）", "2026-10-04T04:00:00Z", WindowClosed},
		{"UTC 08-31T17:00 ＝ 台北 09-01 → open", "2026-08-31T17:00:00Z", WindowOpen},
		{"UTC 09-05T17:00 ＝ 台北 09-06 → closed", "2026-09-05T17:00:00Z", WindowClosed},
	}
	for _, c := range cases {
		at := utc(c.at)
		if got := crossPeriodWindow(at); got != c.want {
			t.Errorf("%s: got=%s want=%s（台北 %s）", c.name, got, c.want,
				at.In(timeutil.LocationTaipei).Format("2006-01-02 15:04"))
		}
	}
}

type noopGovStore struct{}

func (noopGovStore) ExpirePending(context.Context, time.Time, time.Time, int32) ([]domain.SellerTaxProfile, error) {
	return nil, nil
}

func (noopGovStore) CountApprovalRecheckDue(context.Context, time.Time) (int64, error) { return 0, nil }

type noopCrossPeriodCounter struct{}

func (noopCrossPeriodCounter) CountCrossPeriodPending(context.Context, time.Time) (int64, error) {
	return 0, nil
}

type noopGovObserver struct{}

func (noopGovObserver) ObserveCrossPeriodPending(CrossPeriodWindow, int64) {}
func (noopGovObserver) ObserveApprovalRecheckDue(int64)                    {}

type govRetentionFixture struct {
	purgeCalls   int
	purgeCutoff  time.Time
	purgeN       int64
	purgeErr     error
	deleteCalls  int
	deleteCutoff time.Time
	deleteN      int64
	deleteErr    error
}

func (f *govRetentionFixture) PurgeProcessedPayloads(_ context.Context, _, cutoff time.Time, _ int32) (int64, error) {
	f.purgeCalls++
	f.purgeCutoff = cutoff
	return f.purgeN, f.purgeErr
}

func (f *govRetentionFixture) DeleteDoneBefore(_ context.Context, cutoff time.Time, _ int32) (int64, error) {
	f.deleteCalls++
	f.deleteCutoff = cutoff
	return f.deleteN, f.deleteErr
}

func TestGovernanceRunOnce_RunsRetentionAndRecheckCount(t *testing.T) {
	now := govNow(t)
	ret := &govRetentionFixture{purgeN: 3, deleteN: 7}
	obs := &recordingGovObserver{}
	uc := NewGovernance(noopGovStore{}, noopCrossPeriodCounter{}, obs,
		zap.NewNop(), func() time.Time { return now }).
		WithRetention(ret, ret)

	if err := uc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	if ret.purgeCalls != 1 || ret.deleteCalls != 1 {
		t.Fatalf("兩支清理都該跑到，實得 purge=%d delete=%d", ret.purgeCalls, ret.deleteCalls)
	}
	if want := now.Add(-90 * 24 * time.Hour); !ret.purgeCutoff.Equal(want) {
		t.Fatalf("inbox cutoff = %s，want %s（90 天）", ret.purgeCutoff, want)
	}
	if want := now.Add(-30 * 24 * time.Hour); !ret.deleteCutoff.Equal(want) {
		t.Fatalf("outbox cutoff = %s，want %s（30 天）", ret.deleteCutoff, want)
	}
	if !obs.recheckSet {
		t.Fatal("屆期待複審家數必須每一輪都 Set（0 也要），否則 Prometheus 分不出「是 0」與「沒更新」")
	}
}

func TestGovernanceRunOnce_RetentionFailureDoesNotFailTheTick(t *testing.T) {
	now := govNow(t)
	ret := &govRetentionFixture{purgeErr: errors.New("boom"), deleteErr: errors.New("boom")}
	obs := &recordingGovObserver{}
	uc := NewGovernance(noopGovStore{}, noopCrossPeriodCounter{}, obs,
		zap.NewNop(), func() time.Time { return now }).
		WithRetention(ret, ret)

	if err := uc.RunOnce(context.Background()); err != nil {
		t.Fatalf("清理失敗不該讓整個 tick 失敗：%v", err)
	}
	if ret.purgeCalls != 1 || ret.deleteCalls != 1 {
		t.Fatalf("兩支都該被嘗試，實得 purge=%d delete=%d", ret.purgeCalls, ret.deleteCalls)
	}
}

func TestGovernanceRunOnce_NilRetentionIsSkipped(t *testing.T) {
	now := govNow(t)
	uc := NewGovernance(noopGovStore{}, noopCrossPeriodCounter{}, &recordingGovObserver{},
		zap.NewNop(), func() time.Time { return now })
	if err := uc.RunOnce(context.Background()); err != nil {
		t.Fatalf("未掛清理時應照常跑完：%v", err)
	}
}

type recordingGovObserver struct {
	recheckSet   bool
	recheckCount int64
}

func (o *recordingGovObserver) ObserveCrossPeriodPending(CrossPeriodWindow, int64) {}
func (o *recordingGovObserver) ObserveApprovalRecheckDue(count int64) {
	o.recheckSet = true
	o.recheckCount = count
}

func govNow(t *testing.T) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, "2026-09-04T04:00:00Z")
	if err != nil {
		t.Fatalf("bad fixture: %v", err)
	}
	return ts
}
