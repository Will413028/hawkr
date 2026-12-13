package workqueue_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/workqueue"
)

var epoch = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func cfg() workqueue.Config {
	return workqueue.Config{
		Name: "test", Interval: 30 * time.Second, Lease: 5 * time.Minute, MaxRun: 4 * time.Minute,
		BatchSize: 2, MaxAttempts: 3, BackoffBase: time.Minute, BackoffMax: 4 * time.Minute,
		StopMargin: 15 * time.Second, FailTimeout: 10 * time.Second, RerunDelay: 2 * time.Minute,
	}
}

type fakeStore struct {
	batches     [][]workqueue.Item[string]
	claims      []workqueue.Claim
	claimErr    error
	finishRows  int64
	finishErr   error
	failRows    int64
	finishes    []string
	rearms      []time.Time
	rearmed     []workqueue.Item[string]
	fails       []workqueue.Failure
	failed      []workqueue.Item[string]
	failCtxErr  []error
	rearmCtxErr []error
	inTx        *bool
	finishInTx  []bool
	failInTx    []bool
}

func (s *fakeStore) Claim(_ context.Context, c workqueue.Claim) ([]workqueue.Item[string], error) {
	s.claims = append(s.claims, c)
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if len(s.batches) == 0 {
		return nil, nil
	}
	b := s.batches[0]
	s.batches = s.batches[1:]
	return b, nil
}

func (s *fakeStore) Finish(_ context.Context, it workqueue.Item[string], _ uuid.UUID) (int64, error) {
	s.finishes = append(s.finishes, it.Key)
	if s.inTx != nil {
		s.finishInTx = append(s.finishInTx, *s.inTx)
	}
	return s.finishRows, s.finishErr
}

func (s *fakeStore) Rearm(ctx context.Context, it workqueue.Item[string], _ uuid.UUID, due time.Time) (int64, error) {
	s.rearmCtxErr = append(s.rearmCtxErr, ctx.Err())
	s.rearms = append(s.rearms, due)
	s.rearmed = append(s.rearmed, it)
	return 1, nil
}

func (s *fakeStore) Fail(ctx context.Context, it workqueue.Item[string], f workqueue.Failure) (int64, error) {
	s.fails = append(s.fails, f)
	s.failed = append(s.failed, it)
	s.failCtxErr = append(s.failCtxErr, ctx.Err())
	if s.inTx != nil {
		s.failInTx = append(s.failInTx, *s.inTx)
	}
	return s.failRows, nil
}

type fakeTx struct{ in *bool }

func (t fakeTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	*t.in = true
	defer func() { *t.in = false }()
	return fn(ctx)
}

func newQueue(s *fakeStore, tx workqueue.Tx) *workqueue.Queue[string] {
	return workqueue.New(cfg(), workqueue.Deps[string]{
		Store: s, Tx: tx, Now: func() time.Time { return epoch }, NewID: uuid.NewV7,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func items(attempts int32, keys ...string) []workqueue.Item[string] {
	out := make([]workqueue.Item[string], len(keys))
	for i, k := range keys {
		out[i] = workqueue.Item[string]{Key: k, Seq: 7, Attempts: attempts}
	}
	return out
}

func ok(context.Context, workqueue.Item[string]) error { return nil }

func TestBackoffDoublesAndCaps(t *testing.T) {
	t.Parallel()
	c := cfg()
	for attempts, want := range map[int32]time.Duration{1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute, 4: 4 * time.Minute, 9: 4 * time.Minute} {
		if got := c.Backoff(attempts); got != want {
			t.Fatalf("Backoff(%d) = %v, want %v", attempts, got, want)
		}
	}
}

func TestDrainClaimsWithALeaseAndAFreshTokenPerBatchUntilEmpty(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a", "b"), items(0, "c")}, finishRows: 1}
	if err := newQueue(s, nil).Drain(t.Context(), ok); err != nil {
		t.Fatal(err)
	}
	if len(s.claims) != 3 {
		t.Fatalf("claims = %d, want 3 (two batches then an empty one)", len(s.claims))
	}
	for _, c := range s.claims {
		if !c.Now.Equal(epoch) || !c.LeaseUntil.Equal(epoch.Add(5*time.Minute)) || c.Max != 2 {
			t.Fatalf("claim = %+v, want lease of 5m and batch of 2", c)
		}
	}
	if s.claims[0].Token == s.claims[1].Token || s.claims[1].Token == s.claims[2].Token {
		t.Fatal("every batch needs its own claim token")
	}
	if len(s.finishes) != 3 || len(s.fails) != 0 || len(s.rearms) != 0 {
		t.Fatalf("finishes %v fails %d rearms %d", s.finishes, len(s.fails), len(s.rearms))
	}
}

func TestFinishThatTouchesNoRowRearmsAfterTheRerunDelayKeepingAttempts(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(2, "a")}, finishRows: 0}
	if err := newQueue(s, nil).Drain(t.Context(), ok); err != nil {
		t.Fatal(err)
	}
	if len(s.rearms) != 1 || !s.rearms[0].Equal(epoch.Add(2*time.Minute)) || s.rearmed[0].Attempts != 2 || len(s.fails) != 0 {
		t.Fatalf("rearms %v %+v, fails %d: a request that arrived during processing re-arms the row after the rerun delay", s.rearms, s.rearmed, len(s.fails))
	}
}

func TestFailureBacksOffAndStopsOnlyAtMaxAttempts(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for _, tc := range []struct {
		attempts int32
		due      time.Duration
		stopped  bool
	}{{0, time.Minute, false}, {1, 2 * time.Minute, false}, {2, 4 * time.Minute, true}} {
		s := &fakeStore{batches: [][]workqueue.Item[string]{items(tc.attempts, "a")}, failRows: 1}
		if err := newQueue(s, nil).Drain(t.Context(), func(context.Context, workqueue.Item[string]) error { return boom }); err != nil {
			t.Fatal(err)
		}
		if len(s.fails) != 1 || len(s.finishes) != 0 {
			t.Fatalf("attempts %d: fails %d finishes %d", tc.attempts, len(s.fails), len(s.finishes))
		}
		f := s.fails[0]
		if !f.DueAt.Equal(epoch.Add(tc.due)) || !strings.Contains(f.Message, "boom") || (f.FailedAt != nil) != tc.stopped {
			t.Fatalf("attempts %d: failure %+v, want due %v stopped %v", tc.attempts, f, tc.due, tc.stopped)
		}
		if tc.stopped && !f.FailedAt.Equal(epoch) {
			t.Fatalf("failed_at = %v, want %v", f.FailedAt, epoch)
		}
	}
}

func TestFailureThatTouchesNoRowRearmsAfterTheRerunDelay(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(1, "a")}, failRows: 0}
	if err := newQueue(s, nil).Drain(t.Context(), func(context.Context, workqueue.Item[string]) error { return errors.New("x") }); err != nil {
		t.Fatal(err)
	}
	if len(s.rearms) != 1 || !s.rearms[0].Equal(epoch.Add(2*time.Minute)) {
		t.Fatalf("rearms = %v, want one after the rerun delay", s.rearms)
	}
}

func TestHandlerAndFinishShareTheTransactionAndFailureIsRecordedOutsideIt(t *testing.T) {
	t.Parallel()
	in := false
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "good", "bad")}, finishRows: 1, failRows: 1, inTx: &in}
	handledInTx := map[string]bool{}
	err := newQueue(s, fakeTx{in: &in}).Drain(t.Context(), func(_ context.Context, it workqueue.Item[string]) error {
		handledInTx[it.Key] = in
		if it.Key == "bad" {
			return errors.New("bad")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !handledInTx["good"] || !handledInTx["bad"] {
		t.Fatal("the handler must run inside the transaction")
	}
	if len(s.finishInTx) != 1 || !s.finishInTx[0] {
		t.Fatalf("finish in tx = %v, want [true]", s.finishInTx)
	}
	if len(s.failInTx) != 1 || s.failInTx[0] {
		t.Fatalf("fail in tx = %v, want [false]: the failure must survive the rollback", s.failInTx)
	}
}

type cancelAfterFailureTx struct{ cancel func() }

func (t cancelAfterFailureTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	err := fn(ctx)
	if err != nil {
		t.cancel()
	}
	return err
}

func TestFailureIsRecordedEvenWhenTheContextIsCancelledDuringTheRollback(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a")}, failRows: 1}
	err := newQueue(s, cancelAfterFailureTx{cancel: cancel}).Drain(ctx, func(context.Context, workqueue.Item[string]) error {
		return errors.New("bad")
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.fails) != 1 || s.failCtxErr[0] != nil {
		t.Fatalf("fails %d ctx err %v: the failure write must not use the cancelled context", len(s.fails), s.failCtxErr)
	}
}

func TestInterruptedItemIsReleasedNotFailedAndTheRestOfTheBatchIsReleased(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(1, "a", "b", "c")}, finishRows: 1, failRows: 1}
	var handled []string
	err := newQueue(s, nil).Drain(ctx, func(ctx context.Context, it workqueue.Item[string]) error {
		handled = append(handled, it.Key)
		cancel()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(handled) != 1 {
		t.Fatalf("handled %v: after the context ends no further item may start", handled)
	}
	if len(s.fails) != 0 {
		t.Fatalf("an interrupted item is not an attempt, got %d failures", len(s.fails))
	}
	if len(s.rearmed) != 3 {
		t.Fatalf("the interrupted item and the unprocessed ones are released, got %d", len(s.rearmed))
	}
	for i, it := range s.rearmed {
		if it.Attempts != 1 || !s.rearms[i].Equal(epoch) || s.rearmCtxErr[i] != nil {
			t.Fatalf("release %d: attempts %d due %v ctx err %v, want attempts kept, due now, a live context", i, it.Attempts, s.rearms[i], s.rearmCtxErr[i])
		}
	}
	if len(s.claims) != 1 {
		t.Fatalf("claims = %d, want 1: a stopping queue claims no more", len(s.claims))
	}
}

func TestDrainStopsBeforeTheJobDeadlineAndOnCancel(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a")}, finishRows: 1}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := newQueue(s, nil).Drain(ctx, ok); err != nil {
		t.Fatal(err)
	}
	if len(s.claims) != 0 {
		t.Fatalf("a deadline inside the stop margin must not claim, got %d claims", len(s.claims))
	}
	cctx, ccancel := context.WithCancel(t.Context())
	ccancel()
	if err := newQueue(s, nil).Drain(cctx, ok); err != nil || len(s.claims) != 0 {
		t.Fatalf("cancelled: err %v claims %d", err, len(s.claims))
	}
}

func TestClaimFailureIsReturnedAndStopsTheDrain(t *testing.T) {
	t.Parallel()
	s := &fakeStore{claimErr: errors.New("db down")}
	err := newQueue(s, nil).Drain(t.Context(), ok)
	if err == nil || !strings.Contains(err.Error(), "db down") || len(s.claims) != 1 {
		t.Fatalf("err %v claims %d", err, len(s.claims))
	}
}

func TestAFailedFinishIsRecordedAsTheItemsFailure(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a", "b")}, finishRows: 1, finishErr: errors.New("finish down"), failRows: 1}
	if err := newQueue(s, nil).Drain(t.Context(), ok); err != nil {
		t.Fatalf("a settle failure is recorded as the item's failure, not returned: %v", err)
	}
	if len(s.fails) != 2 {
		t.Fatalf("fails = %d, want 2", len(s.fails))
	}
}

func TestLeaseMustOutlastTheLongestRun(t *testing.T) {
	t.Parallel()
	c := cfg()
	c.Lease = c.MaxRun
	defer func() {
		if recover() == nil {
			t.Fatal("a lease that does not outlast the longest run must be rejected")
		}
	}()
	workqueue.New(c, workqueue.Deps[string]{Store: &fakeStore{}, Now: time.Now, NewID: uuid.NewV7, Logger: slog.Default()})
}
