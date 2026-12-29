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
		Name: "test", Interval: 30 * time.Second, Lease: 5 * time.Minute, MaxRun: 4 * time.Minute, ItemTimeout: 30 * time.Second,
		BatchSize: 2, MaxAttempts: 3, BackoffBase: time.Minute, BackoffMax: 4 * time.Minute,
		StopMargin: 15 * time.Second, FailTimeout: 10 * time.Second, RerunDelay: 2 * time.Minute,
	}
}

type fakeStore struct {
	claimLost   bool
	batches     [][]workqueue.Item[string]
	claims      []workqueue.Claim
	claimErr    error
	finishRows  int64
	finishErr   error
	failRows    int64
	finishes    []string
	starts      []string
	startRows   *int64
	attempts    map[string]int32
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
	if s.attempts == nil {
		s.attempts = map[string]int32{}
	}
	for _, it := range b {
		s.attempts[it.Key] = it.Attempts
	}
	return b, nil
}

func (s *fakeStore) Start(_ context.Context, it workqueue.Item[string], _ uuid.UUID) (int64, error) {
	if s.startRows != nil && *s.startRows == 0 {
		return 0, nil
	}
	s.starts = append(s.starts, it.Key)
	s.attempts[it.Key]++
	return 1, nil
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
	s.attempts[it.Key] = it.Attempts
	if s.claimLost {
		return 0, nil
	}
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
	return newQueueWith(s, tx, cfg(), func() time.Time { return epoch })
}

func newQueueWith(s *fakeStore, tx workqueue.Tx, c workqueue.Config, now func() time.Time) *workqueue.Queue[string] {
	return workqueue.New(c, workqueue.Deps[string]{
		Store: s, Tx: tx, Now: now, NewID: uuid.NewV7,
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

type recordingTx struct{ err error }

func (r *recordingTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	r.err = fn(ctx)
	return r.err
}

func TestAnItemWhoseClaimWasTakenOverRollsBackWithoutCountingAFailure(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a")}, finishRows: 0, claimLost: true}
	tx := &recordingTx{}
	if err := newQueue(s, tx).Drain(t.Context(), ok); err != nil {
		t.Fatal(err)
	}
	if tx.err == nil {
		t.Fatal("the transaction of a worker that lost its claim must roll back")
	}
	if len(s.fails) != 0 {
		t.Fatalf("fails = %d: the new owner decides the outcome", len(s.fails))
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

func TestStartCommitsTheAttemptBeforeTheHandlerRuns(t *testing.T) {
	t.Parallel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(1, "a")}, finishRows: 1}
	var seen int32
	err := newQueue(s, nil).Drain(t.Context(), func(_ context.Context, it workqueue.Item[string]) error {
		seen = s.attempts[it.Key]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 2 || len(s.starts) != 1 {
		t.Fatalf("attempts seen by the handler = %d starts %v, want 2 and one start", seen, s.starts)
	}
}

func TestAStartThatTouchesNoRowSkipsTheItem(t *testing.T) {
	t.Parallel()
	zero := int64(0)
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a")}, startRows: &zero}
	called := false
	err := newQueue(s, nil).Drain(t.Context(), func(context.Context, workqueue.Item[string]) error {
		called = true
		return nil
	})
	if err != nil || called || len(s.finishes) != 0 || len(s.fails) != 0 {
		t.Fatalf("err %v called %v finishes %v fails %d: an item whose lease was taken over must not run", err, called, s.finishes, len(s.fails))
	}
}

func TestAnItemThatAlwaysExceedsItsTimeoutBacksOffReachesFailedAtAndOthersProgress(t *testing.T) {
	t.Parallel()
	c := cfg()
	c.ItemTimeout = 20 * time.Millisecond
	for _, tc := range []struct {
		attempts int32
		due      time.Duration
		stopped  bool
	}{{0, time.Minute, false}, {1, 2 * time.Minute, false}, {2, 4 * time.Minute, true}} {
		s := &fakeStore{batches: [][]workqueue.Item[string]{append(items(tc.attempts, "slow"), items(0, "fast")...)}, finishRows: 1, failRows: 1}
		handled := []string{}
		err := newQueueWith(s, nil, c, func() time.Time { return epoch }).Drain(t.Context(), func(ctx context.Context, it workqueue.Item[string]) error {
			handled = append(handled, it.Key)
			if it.Key == "slow" {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(10 * time.Second):
					t.Error("the item context has no timeout")
					return nil
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(handled) != 2 || len(s.finishes) != 1 || s.finishes[0] != "fast" {
			t.Fatalf("attempts %d: handled %v finishes %v: the slow item must not block the others", tc.attempts, handled, s.finishes)
		}
		if len(s.fails) != 1 || len(s.rearms) != 0 {
			t.Fatalf("attempts %d: fails %d rearms %d, a timeout is a failure and not a release", tc.attempts, len(s.fails), len(s.rearms))
		}
		f := s.fails[0]
		if s.failCtxErr[0] != nil {
			t.Fatalf("attempts %d: the failure write used a dead context: %v", tc.attempts, s.failCtxErr[0])
		}
		if !f.DueAt.Equal(epoch.Add(tc.due)) || (f.FailedAt != nil) != tc.stopped {
			t.Fatalf("attempts %d: failure %+v, want due %v stopped %v", tc.attempts, f, tc.due, tc.stopped)
		}
		if s.attempts["slow"] != tc.attempts+1 {
			t.Fatalf("attempts %d: stored attempts %d, want %d", tc.attempts, s.attempts["slow"], tc.attempts+1)
		}
	}
}

type shutdownTx struct {
	cancel func()
	at     string
}

func (t shutdownTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if t.at == "begin" {
		t.cancel()
		return errors.New("begin failed")
	}
	err := fn(ctx)
	if t.at == "commit" && err == nil {
		t.cancel()
		return errors.New("commit failed")
	}
	return err
}

func TestShutdownAtBeginHandlerOrCommitReleasesTheItemWithItsAttemptsRestored(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"begin", "handler", "commit"} {
		ctx, cancel := context.WithCancel(t.Context())
		s := &fakeStore{batches: [][]workqueue.Item[string]{items(1, "a", "b")}, finishRows: 1, failRows: 1}
		var handled []string
		err := newQueueWith(s, shutdownTx{cancel: cancel, at: at}, cfg(), func() time.Time { return epoch }).Drain(ctx, func(_ context.Context, it workqueue.Item[string]) error {
			handled = append(handled, it.Key)
			if at == "handler" {
				cancel()
				return errors.New("handler failed")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", at, err)
		}
		if len(s.fails) != 0 {
			t.Fatalf("%s: a shutdown is not a failure, got %d", at, len(s.fails))
		}
		if len(s.rearmed) != 2 {
			t.Fatalf("%s: the in-flight item and the unstarted one are released, got %d", at, len(s.rearmed))
		}
		for i, it := range s.rearmed {
			if s.attempts[it.Key] != 1 || !s.rearms[i].Equal(epoch) || s.rearmCtxErr[i] != nil {
				t.Fatalf("%s: release %d: stored attempts %d due %v ctx err %v, want attempts restored to 1, due now, a live context", at, i, s.attempts[it.Key], s.rearms[i], s.rearmCtxErr[i])
			}
		}
		if len(s.claims) != 1 {
			t.Fatalf("%s: claims = %d, want 1: a stopping queue claims no more", at, len(s.claims))
		}
	}
}

func TestDrainStopsWhenTheRemainingBudgetCannotFitAnItemAndReleasesTheUnstartedOnes(t *testing.T) {
	t.Parallel()
	c := cfg()
	deadline := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	clock := deadline.Add(-(c.ItemTimeout + c.StopMargin) - time.Second)
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(1, "a", "b", "c")}, finishRows: 1}
	var handled []string
	err := newQueueWith(s, nil, c, func() time.Time { return clock }).Drain(ctx, func(_ context.Context, it workqueue.Item[string]) error {
		handled = append(handled, it.Key)
		clock = clock.Add(2 * time.Second)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(handled) != 1 || len(s.starts) != 1 || len(s.fails) != 0 {
		t.Fatalf("handled %v starts %v fails %d: the second item would not fit and must not start", handled, s.starts, len(s.fails))
	}
	if len(s.rearmed) != 2 || len(s.claims) != 1 {
		t.Fatalf("released %d claims %d, want the two unstarted items released and no further claim", len(s.rearmed), len(s.claims))
	}
	for i, it := range s.rearmed {
		if s.attempts[it.Key] != 1 || !s.rearms[i].Equal(clock) {
			t.Fatalf("release %d: attempts %d due %v, want attempts untouched and due now", i, s.attempts[it.Key], s.rearms[i])
		}
	}
}

func TestDrainDoesNotClaimWhenTheBudgetCannotFitAnItemAndStopsOnCancel(t *testing.T) {
	t.Parallel()
	c := cfg()
	deadline := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	s := &fakeStore{batches: [][]workqueue.Item[string]{items(0, "a")}, finishRows: 1}
	tight := deadline.Add(-(c.ItemTimeout + c.StopMargin) + time.Second)
	if err := newQueueWith(s, nil, c, func() time.Time { return tight }).Drain(ctx, ok); err != nil || len(s.claims) != 0 {
		t.Fatalf("err %v claims %d: a budget below item timeout plus margin must not claim", err, len(s.claims))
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

func TestItemTimeoutMustBePositiveAndShorterThanTheLease(t *testing.T) {
	t.Parallel()
	for _, d := range []time.Duration{0, 5 * time.Minute} {
		c := cfg()
		c.ItemTimeout = d
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("item timeout %v must be rejected", d)
				}
			}()
			workqueue.New(c, workqueue.Deps[string]{Store: &fakeStore{}, Now: time.Now, NewID: uuid.NewV7, Logger: slog.Default()})
		}()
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
