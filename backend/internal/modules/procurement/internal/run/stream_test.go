package run

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type streamRig struct {
	ctx    context.Context
	hub    *Hub
	runID  uuid.UUID
	stream *Stream
	afters []int64
}

func newStreamRig(t *testing.T, after int64, pages func(r *streamRig, n int) ([]Event, bool, error)) *streamRig {
	t.Helper()
	r := &streamRig{hub: NewHub(nil, 1, nil), runID: uuid.NewV7()}
	deadline, stop := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(stop)
	r.ctx = deadline
	sub, err := r.hub.Subscribe(uitext.ZhTW, r.runID)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	r.stream = &Stream{ctx: ctx, cancel: cancel, sub: sub, after: after, load: func(_ context.Context, after int64) ([]Event, bool, error) {
		r.afters = append(r.afters, after)
		return pages(r, len(r.afters))
	}}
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
	for {
		d, err := r.stream.Next()
		if err != nil {
			return got, err
		}
		n, perr := strconv.ParseInt(d.Cursor, 10, 64)
		if perr != nil {
			t.Fatal(perr)
		}
		got = append(got, n)
	}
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
	if !errors.Is(err, io.EOF) || r.ctx.Err() != nil {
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
	if !errors.Is(err, io.EOF) || r.ctx.Err() != nil {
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
	if _, err := r.stream.Next(); err != nil {
		t.Fatal(err)
	}
	if n := r.hub.Count(); n != 0 {
		t.Fatalf("送出終態事件後訂閱數 = %d", n)
	}
	if _, err := r.stream.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("終態之後 = %v", err)
	}
}

func TestStreamCloseReleasesTheSubscriptionAndMayBeRepeated(t *testing.T) {
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) { return seqs(1, 2), false, nil })
	if _, err := r.stream.Next(); err != nil {
		t.Fatal(err)
	}
	r.hub.notify(r.runID)
	r.stream.Close()
	r.stream.Close()
	if _, err := r.stream.Next(); !errors.Is(err, io.EOF) || r.hub.Count() != 0 {
		t.Fatalf("Close 之後 = %v 訂閱數 = %d", err, r.hub.Count())
	}
}

func TestStreamKeepsReturningAReadFailureAndReleasesTheSubscription(t *testing.T) {
	boom := errors.New("down")
	r := newStreamRig(t, 0, func(*streamRig, int) ([]Event, bool, error) { return nil, false, boom })
	for range 2 {
		if _, err := r.stream.Next(); !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	}
	r.stream.Close()
	if _, err := r.stream.Next(); !errors.Is(err, boom) || r.hub.Count() != 0 {
		t.Fatalf("Close 之後 = %v 訂閱數 = %d", err, r.hub.Count())
	}
}

func TestStreamEndsCleanlyWhenItsContextEnds(t *testing.T) {
	for name, pages := range map[string]func(*streamRig, int) ([]Event, bool, error){
		"等通知時": func(r *streamRig, _ int) ([]Event, bool, error) {
			r.stream.cancel()
			return nil, false, nil
		},
		"讀取時": func(r *streamRig, _ int) ([]Event, bool, error) {
			r.stream.cancel()
			return nil, false, context.Canceled
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newStreamRig(t, 0, pages)
			if _, err := r.stream.Next(); !errors.Is(err, io.EOF) || r.hub.Count() != 0 || r.ctx.Err() != nil {
				t.Fatalf("err = %v 訂閱數 = %d ctx = %v", err, r.hub.Count(), r.ctx.Err())
			}
		})
	}
}

func TestReplayStreamReturnsItsEventsThenItsTail(t *testing.T) {
	boom := errors.New("down")
	for name, c := range map[string]struct{ tail, want error }{"正常結束": {nil, io.EOF}, "中途失敗": {boom, boom}} {
		s := NewReplayStream([]Delivery{{Cursor: "1", Payload: []byte("a")}}, c.tail)
		d, err := s.Next()
		if err != nil || d.Cursor != "1" || string(d.Payload) != "a" {
			t.Fatalf("%s：%+v %v", name, d, err)
		}
		if _, err := s.Next(); !errors.Is(err, c.want) {
			t.Fatalf("%s：結尾 = %v", name, err)
		}
		s.Close()
	}
}
