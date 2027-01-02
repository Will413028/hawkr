package run

import (
	"context"
	"errors"
	"iter"
	"log/slog"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type streamRig struct {
	ctx    context.Context
	cancel context.CancelFunc
	hub    *Hub
	runID  ids.AgentRunID
	stream iter.Seq2[Delivery, error]
	afters []int64
}

func newStreamRig(t *testing.T, after int64, pages func(r *streamRig, n int) ([]Event, bool, error)) *streamRig {
	t.Helper()
	r := &streamRig{hub: NewHub(nil, 1, slog.New(slog.DiscardHandler)), runID: ids.New[ids.AgentRunID](uuid.NewV7)}
	deadline, stop := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(stop)
	r.ctx = deadline
	ctx, cancel := context.WithCancel(uitext.WithLocale(r.ctx, uitext.ZhTW))
	r.cancel = cancel
	r.stream = follow(ctx, r.hub, r.runID, time.Minute, after, func(_ context.Context, after int64) ([]Event, bool, error) {
		r.afters = append(r.afters, after)
		return pages(r, len(r.afters))
	})
	return r
}

func seqs(from, to int64) []Event {
	var out []Event
	for i := from; i <= to; i++ {
		out = append(out, Event{Seq: i, Type: "turn_result"})
	}
	return out
}

func (r *streamRig) drain(t *testing.T) ([]int64, error) {
	t.Helper()
	var got []int64
	for d, err := range r.stream {
		if err != nil {
			return got, err
		}
		n, perr := strconv.ParseInt(d.Cursor, 10, 64)
		if perr != nil {
			t.Fatal(perr)
		}
		got = append(got, n)
	}
	return got, nil
}

func wantSeqs(t *testing.T, got []int64, from, to int64) {
	t.Helper()
	var want []int64
	for i := from; i <= to; i++ {
		want = append(want, i)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("收到 %v，要 %d 到 %d 各一次", got, from, to)
	}
}

func TestStreamReadsThePageAfterAFullOneWithoutWaitingForANotification(t *testing.T) {
	r := newStreamRig(t, 3, func(_ *streamRig, n int) ([]Event, bool, error) {
		if n == 1 {
			return seqs(4, 3+watchPage), true, nil
		}
		return seqs(4+watchPage, 5+watchPage), true, nil
	})
	got, err := r.drain(t)
	if err != nil || r.ctx.Err() != nil {
		t.Fatalf("err = %v ctx = %v", err, r.ctx.Err())
	}
	wantSeqs(t, got, 4, 5+watchPage)
	if !slices.Equal(r.afters, []int64{3, 3 + watchPage}) || r.hub.Count() != 0 {
		t.Fatalf("afters = %v 訂閱數 = %d", r.afters, r.hub.Count())
	}
}

func TestStreamKeepsANotificationThatArrivesWhileHistoryIsBeingRead(t *testing.T) {
	r := newStreamRig(t, 0, func(r *streamRig, n int) ([]Event, bool, error) {
		if n == 1 {
			r.hub.notify(r.runID)
			r.hub.notify(r.runID)
			return seqs(1, 2), false, nil
		}
		return seqs(3, 3), true, nil
	})
	got, err := r.drain(t)
	if err != nil || r.ctx.Err() != nil {
		t.Fatalf("err = %v ctx = %v", err, r.ctx.Err())
	}
	wantSeqs(t, got, 1, 3)
	if !slices.Equal(r.afters, []int64{0, 2}) {
		t.Fatalf("afters = %v", r.afters)
	}
}

func TestStreamReleasesTheSubscriptionWithTheTerminalEventAndDropsWhatFollows(t *testing.T) {
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) {
		return []Event{{Seq: 1, Type: "finished"}, {Seq: 2, Type: "turn_result"}}, false, nil
	})
	var got []string
	for d, err := range r.stream {
		if err != nil {
			t.Fatal(err)
		}
		if n := r.hub.Count(); n != 0 {
			t.Fatalf("送出終態事件後訂閱數 = %d", n)
		}
		got = append(got, d.Cursor)
	}
	if !slices.Equal(got, []string{"1"}) || len(r.afters) != 1 || r.ctx.Err() != nil {
		t.Fatalf("終態之後 = %v afters = %v ctx = %v", got, r.afters, r.ctx.Err())
	}
}

func TestStreamReleasesTheSubscriptionWhenTheLoopExitsEarly(t *testing.T) {
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) { return seqs(1, 2), false, nil })
	seen := 0
	for _, err := range r.stream {
		if err != nil {
			t.Fatal(err)
		}
		if n := r.hub.Count(); n != 1 {
			t.Fatalf("讀取中訂閱數 = %d", n)
		}
		r.hub.notify(r.runID)
		seen++
		break
	}
	if seen != 1 || r.hub.Count() != 0 || len(r.afters) != 1 {
		t.Fatalf("提早結束之後讀了 %d 筆、訂閱數 = %d、afters = %v", seen, r.hub.Count(), r.afters)
	}
}

func TestStreamYieldsAReadFailureOnceAndReleasesTheSubscription(t *testing.T) {
	boom := errors.New("down")
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) { return nil, false, boom })
	var got []error
	for _, err := range r.stream {
		if n := r.hub.Count(); n != 0 {
			t.Fatalf("回報讀取失敗時訂閱數 = %d", n)
		}
		got = append(got, err)
	}
	if len(got) != 1 || !errors.Is(got[0], boom) || r.hub.Count() != 0 {
		t.Fatalf("err = %v 訂閱數 = %d", got, r.hub.Count())
	}
}

func TestStreamEndsCleanlyWhenItsContextEnds(t *testing.T) {
	for name, pages := range map[string]func(*streamRig, int) ([]Event, bool, error){
		"等通知時": func(r *streamRig, _ int) ([]Event, bool, error) {
			r.cancel()
			return nil, false, nil
		},
		"讀取時": func(r *streamRig, _ int) ([]Event, bool, error) {
			r.cancel()
			return nil, false, context.Canceled
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newStreamRig(t, 0, pages)
			got, err := r.drain(t)
			if len(got) != 0 || err != nil || r.hub.Count() != 0 || r.ctx.Err() != nil {
				t.Fatalf("got = %v err = %v 訂閱數 = %d ctx = %v", got, err, r.hub.Count(), r.ctx.Err())
			}
		})
	}
}

func TestStreamYieldsItsEventsThenEndsOrFails(t *testing.T) {
	boom := errors.New("down")
	for name, want := range map[string]error{"正常結束": nil, "中途失敗": boom} {
		t.Run(name, func(t *testing.T) {
			r := newStreamRig(t, 0, func(r *streamRig, n int) ([]Event, bool, error) {
				if n == 1 {
					r.hub.notify(r.runID)
					return []Event{{Seq: 1, Type: "turn_result", Payload: []byte("a")}}, false, nil
				}
				return nil, true, want
			})
			var payloads []string
			var tail error
			for d, err := range r.stream {
				if err != nil {
					tail = err
					continue
				}
				payloads = append(payloads, d.Cursor+":"+string(d.Payload))
			}
			if !slices.Equal(payloads, []string{"1:a"}) || !errors.Is(tail, want) || r.ctx.Err() != nil {
				t.Fatalf("payloads = %v 結尾 = %v", payloads, tail)
			}
		})
	}
}

func TestStreamSubscribesOnlyWhileItIsRead(t *testing.T) {
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) { return nil, true, nil })
	if n := r.hub.Count(); n != 0 {
		t.Fatalf("還沒讀就佔了訂閱：%d", n)
	}
	other, err := r.hub.Subscribe(uitext.ZhTW, ids.New[ids.AgentRunID](uuid.NewV7))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	_, err = r.drain(t)
	if apperr.KindOf(err) != apperr.KindResourceExhausted || len(r.afters) != 0 {
		t.Fatalf("訂閱額滿 = %v afters = %v", err, r.afters)
	}
}
