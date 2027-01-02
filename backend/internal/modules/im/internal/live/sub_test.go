package live

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func msgPayload(c uuid.UUID, b ids.BuyerID, s ids.StoreID, q int64) string {
	return Message(c, b, s, q).Encode()
}

func TestCoalescedSignalsStillDeliverEveryMessageOnce(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	c := uuid.NewV7()
	r.add(c, 1, model.PartyStore)
	r.add(c, 2, model.PartyStore)
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err != nil {
		t.Fatal(err)
	}
	h.dispatch(msgPayload(c, idfixture.Buyer(5), idfixture.Store(9), 1))
	h.dispatch(msgPayload(c, idfixture.Buyer(5), idfixture.Store(9), 2))
	h.dispatch(Visible(c, idfixture.Buyer(5), idfixture.Store(9), 1).Encode())
	h.dispatch(Visible(c, idfixture.Buyer(5), idfixture.Store(9), 2).Encode())
	evs := drain(t, sub)
	if got := seqs(evs, false); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("訊息 seq %v，預期 [1 2]", got)
	}
	if got := seqs(evs, true); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("可見度更新的 seq %v，預期各重讀一次 [1 2]", got)
	}
	if got := kinds(evs); got[len(got)-1] != EventReady {
		t.Fatalf("補洞完成後交 Ready：%v", got)
	}
	h.dispatch(msgPayload(c, idfixture.Buyer(5), idfixture.Store(9), 2))
	if got := seqs(drain(t, sub), false); len(got) != 0 {
		t.Fatalf("已交出的 seq 不重複：%v", got)
	}
}

func TestUnreadIsComputedOncePerRound(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	c := uuid.NewV7()
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), map[uuid.UUID]int64{c: 0})
	if err != nil {
		t.Fatal(err)
	}
	drain(t, sub)
	base := r.calls.unread
	for q := int64(1); q <= 5; q++ {
		r.add(c, q, model.PartyStore)
		h.dispatch(msgPayload(c, idfixture.Buyer(5), idfixture.Store(9), q))
	}
	r.unread = 5
	evs := drain(t, sub)
	var unread []int64
	for _, e := range evs {
		if e.Kind == EventUnread {
			unread = append(unread, e.Unread)
		}
	}
	if !slices.Equal(unread, []int64{5}) || r.calls.unread-base != 1 {
		t.Fatalf("Unread 事件 %v、計算 %d 次，預期一次", unread, r.calls.unread-base)
	}
}

func TestOwnMessagesDoNotTriggerUnread(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	c := uuid.NewV7()
	sub, _ := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), map[uuid.UUID]int64{c: 0})
	drain(t, sub)
	r.add(c, 1, model.PartyBuyer)
	h.dispatch(msgPayload(c, idfixture.Buyer(5), idfixture.Store(9), 1))
	for _, e := range drain(t, sub) {
		if e.Kind == EventUnread {
			t.Fatal("自己寄的訊息不該有 Unread")
		}
	}
}

func TestPartyKeyIncludesKind(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	buyer5, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err != nil {
		t.Fatal(err)
	}
	store5, err := h.Subscribe(t.Context(), storeParty(ids.From[ids.StoreID](idfixture.Buyer(5).UUID())), nil)
	if err != nil {
		t.Fatal(err)
	}
	h.dispatch(msgPayload(uuid.NewV7(), idfixture.Buyer(5), idfixture.Store(9), 1))
	buyer5.mu.Lock()
	nb := len(buyer5.pending)
	buyer5.mu.Unlock()
	store5.mu.Lock()
	ns := len(store5.pending)
	store5.mu.Unlock()
	if nb != 1 || ns != 0 {
		t.Fatalf("買家 5 收到 %d、店家 5 收到 %d，預期 1、0", nb, ns)
	}
}

func TestPendingIsBoundedAndOverflowRequestsResync(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler), MaxPending: 3})
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err != nil {
		t.Fatal(err)
	}
	drain(t, sub)
	for range 10 {
		h.dispatch(msgPayload(uuid.NewV7(), idfixture.Buyer(5), idfixture.Store(9), 1))
	}
	sub.mu.Lock()
	n, over := len(sub.pending), sub.overflow
	sub.mu.Unlock()
	if n > 3 || !over {
		t.Fatalf("pending %d、overflow %v，預期有界且標記 overflow", n, over)
	}
	evs := drain(t, sub)
	if len(evs) == 0 || evs[0].Kind != EventResync || !evs[0].All {
		t.Fatalf("預期 Resync{all}：%v", evs)
	}
	if got := seqs(evs, false); len(got) != 0 {
		t.Fatalf("overflow 之後不再交訊息：%v", got)
	}
}

func TestMarkNeverBlocksOnAStalledConsumer(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler), MaxPending: 50})
	if _, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 10000 {
			h.dispatch(msgPayload(uuid.NewV7(), idfixture.Buyer(5), idfixture.Store(9), 1))
		}
	}()
	<-done
}

func TestEpochReadsFromCursorsAndResyncsDeliveredAndActiveUnknownConversations(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	known, active, quiet := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	r.add(known, 1, model.PartyStore)
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), map[uuid.UUID]int64{known: 1})
	if err != nil {
		t.Fatal(err)
	}
	drain(t, sub)
	r.add(known, 2, model.PartyStore)
	r.add(known, 3, model.PartyStore)
	r.active = []uuid.UUID{known, active}
	h.epoch(time.Unix(100, 0))
	evs := drain(t, sub)
	if got := seqs(evs, false); !slices.Equal(got, []int64{2, 3}) {
		t.Fatalf("epoch 補讀 %v，預期 [2 3]", got)
	}
	var resync []uuid.UUID
	for _, e := range evs {
		if e.Kind == EventResync {
			if e.All {
				t.Fatal("不該有 Resync{all}")
			}
			resync = append(resync, e.ConversationID)
		}
	}
	if !slices.Equal(resync, []uuid.UUID{known, active}) {
		t.Fatalf("Resync 的對話 %v，預期已交出游標的 %v 與中斷期間有訊息的 %v（安靜的 %v 沒有）", resync, known, active, quiet)
	}
}

func TestForeignCursorsAreSilentlyIgnored(t *testing.T) {
	t.Parallel()
	r := newFakeReader()
	h := newTestHub(t, r, Config{Logger: slog.New(slog.DiscardHandler)})
	foreign := uuid.NewV7()
	r.owner[foreign] = partyKey{model.PartyBuyer, idfixture.Store(99).UUID()}
	r.add(foreign, 1, model.PartyStore)
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), map[uuid.UUID]int64{foreign: 0})
	if err != nil {
		t.Fatal(err)
	}
	evs := drain(t, sub)
	if len(evs) != 1 || evs[0].Kind != EventReady {
		t.Fatalf("只該有 Ready：%v", evs)
	}
	sub.mu.Lock()
	_, kept := sub.delivered[foreign]
	sub.mu.Unlock()
	if kept {
		t.Fatal("被拒的對話游標要移除")
	}
}

func TestCursorsOverTheLimitAreRejected(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler), MaxCursors: 2})
	cur := map[uuid.UUID]int64{uuid.NewV7(): 0, uuid.NewV7(): 0, uuid.NewV7(): 0}
	if _, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), cur); err == nil {
		t.Fatal("游標超過上限要拒絕")
	}
}

func TestCloseIsIdempotentAndEndsNext(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	sub, _ := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	sub.Close()
	sub.Close()
	if _, err := sub.Next(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Close 之後 Next 回 ErrClosed，得到 %v", err)
	}
	if got := h.streams.(*fakeStreams).deleted; got != 1 {
		t.Fatalf("存活標記刪除 %d 次，預期 1", got)
	}
}

func TestShutdownEndsEverySubscription(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	a, _ := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	b, _ := h.Subscribe(t.Context(), storeParty(idfixture.Store(5)), nil)
	h.shutdown()
	for _, s := range []*Subscription{a, b} {
		var e *Ended
		if _, err := s.Next(t.Context()); !errors.As(err, &e) || e.Reason != EndShutdown {
			t.Fatalf("預期 Ended{Shutdown}，得到 %v", err)
		}
	}
	if _, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil); err == nil {
		t.Fatal("shutdown 之後 Subscribe 要失敗")
	}
}

func TestRevalidateRejectsAnotherParty(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	sub, _ := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err := sub.Revalidate(t.Context(), buyerParty(idfixture.Buyer(6).UUID())); err == nil {
		t.Fatal("換成別的身分要拒絕")
	}
	if err := sub.Revalidate(t.Context(), buyerParty(idfixture.Buyer(5).UUID())); err != nil {
		t.Fatal(err)
	}
}

func TestRevalidateReplacesThePartySnapshotAndEndsOnLostEligibility(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	old := storeParty(idfixture.Store(5))
	sub, err := h.Subscribe(t.Context(), old, nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh := storeParty(idfixture.Store(5))
	if err := sub.Revalidate(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	sub.mu.Lock()
	replaced := sub.party.Store == fresh.Store && sub.party.Store != old.Store
	sub.mu.Unlock()
	if !replaced {
		t.Fatal("Revalidate 要以新的 Party 取代舊快照")
	}
	closed := storeParty(idfixture.Store(5))
	st := *closed.Store
	st.Status = seller.Closed
	st.Conditions.Active = false
	closed.Store = &st
	var e *Ended
	if err := sub.Revalidate(t.Context(), closed); !errors.As(err, &e) || e.Reason != EndLostEligibility {
		t.Fatalf("預期 Ended{LostEligibility}，得到 %v", err)
	}
	if _, err := sub.Next(t.Context()); !errors.As(err, &e) || e.Reason != EndLostEligibility {
		t.Fatalf("Next 預期 Ended{LostEligibility}，得到 %v", err)
	}
	if h.streams.(*fakeStreams).deleted != 1 {
		t.Fatal("結束時要刪存活標記")
	}
}

func TestBeatExtendsEveryStreamWithItsIdentity(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tick := make(chan time.Time)
	streams := &fakeStreams{now: fakeDatabaseStart}
	h := newTestHubStreams(t, newFakeReader(), streams, Config{
		Logger:    slog.New(slog.DiscardHandler),
		NewTicker: func(time.Duration) (<-chan time.Time, func()) { return tick, func() {} },
	})
	a, err := h.Subscribe(ctx, buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Subscribe(ctx, storeParty(idfixture.Store(5)), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); h.beatLoop(ctx) }()
	tick <- time.Time{}
	tick <- time.Time{}
	cancel()
	<-done
	streams.mu.Lock()
	defer streams.mu.Unlock()
	if len(streams.extended) == 0 {
		t.Fatal("沒有延長")
	}
	want := map[Stream]bool{
		{ID: a.id, Kind: model.PartyBuyer, PartyID: idfixture.Buyer(5).UUID()}: true,
		{ID: b.id, Kind: model.PartyStore, PartyID: idfixture.Store(5).UUID()}: true,
	}
	got := streams.extended[0]
	if len(got) != len(want) {
		t.Fatalf("延長 %+v，預期 %+v", got, want)
	}
	for _, st := range got {
		if !want[st] {
			t.Fatalf("延長了不認得的 %+v，預期 %+v", st, want)
		}
	}
}

func TestSubscribeWithConcurrentlyCancelledContextHasNoRace(t *testing.T) {
	t.Parallel()
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	for range 200 {
		ctx, cancel := context.WithCancel(t.Context())
		go cancel()
		s, err := h.Subscribe(ctx, buyerParty(idfixture.Buyer(5).UUID()), nil)
		if err == nil {
			s.Close()
		}
		cancel()
	}
}
