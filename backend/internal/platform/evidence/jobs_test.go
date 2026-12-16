package evidence_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/evidence"
)

type cleanupArgs struct{}

func (cleanupArgs) Kind() string { return "test.cleanup_evidence_snapshots" }

type tagA struct{}

func (tagA) EvidenceModule() string { return "alpha" }

type tagB struct{}

func (tagB) EvidenceModule() string { return "beta" }

func TestCleanupWorkerRunsTheCleanupAndReportsItsError(t *testing.T) {
	boom := errors.New("cleanup failed")
	calls := 0
	w := evidence.CleanupWorker[cleanupArgs](func(context.Context) (int64, error) {
		calls++
		return 3, boom
	})
	if err := w.Work(context.Background(), &river.Job[cleanupArgs]{}); !errors.Is(err, boom) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	timeout := w.(interface {
		Timeout(*river.Job[cleanupArgs]) time.Duration
	}).Timeout(&river.Job[cleanupArgs]{})
	if timeout != 30*time.Minute {
		t.Fatalf("timeout = %v, want 30m", timeout)
	}
}

func TestCleanupInsertOptsDeduplicatesWithinTwelveHours(t *testing.T) {
	if got := evidence.CleanupInsertOpts().UniqueOpts.ByPeriod; got != 12*time.Hour {
		t.Fatalf("unique period = %v, want 12h", got)
	}
}

func TestCleanupPeriodicJobsRunDailyOnStart(t *testing.T) {
	jobs := evidence.CleanupPeriodicJobs(cleanupArgs{})
	if len(jobs) != 1 {
		t.Fatalf("periodic jobs = %d, want 1", len(jobs))
	}
	if evidence.CleanupInterval != 24*time.Hour {
		t.Fatalf("interval = %v, want 24h", evidence.CleanupInterval)
	}
}

func TestImageUnavailableErrorIsDistinctPerModuleAndNamesTheModule(t *testing.T) {
	id := uuid.NewV7()
	var err error = &evidence.ImageUnavailableError[tagA]{ContentID: id}
	var asA *evidence.ImageUnavailableError[tagA]
	var asB *evidence.ImageUnavailableError[tagB]
	if !errors.As(err, &asA) || errors.As(err, &asB) {
		t.Fatalf("errors.As must tell modules apart: asA=%v asB=%v", errors.As(err, &asA), errors.As(err, &asB))
	}
	if want := "alpha: evidence image unavailable for content " + id.String(); err.Error() != want {
		t.Fatalf("message = %q, want %q", err.Error(), want)
	}
}
