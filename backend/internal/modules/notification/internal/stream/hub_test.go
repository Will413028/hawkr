package stream

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func fakeRead(_ context.Context, key Key, storeID ids.StoreID) (Inbox, error) {
	return Inbox{UnreadCount: int32(idfixture.Number(storeID.UUID()) + idfixture.Number(key.AccountID.UUID())*10)}, nil
}

func buyer(account ids.AccountID) Key { return Key{AccountID: account, Audience: model.AudienceBuyer} }
func storeKey(account ids.AccountID) Key {
	return Key{AccountID: account, Audience: model.AudienceStore}
}

func next(t *testing.T, s *Subscription) Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ev, err := s.Next(ctx)
	if err != nil {
		t.Fatalf("Next：%v", err)
	}
	return ev
}

func wantNone(t *testing.T, s *Subscription) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if ev, err := s.Next(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("預期沒有訊號，實際：%+v %v", ev, err)
	}
}

func subscribe(t *testing.T, h *Hub, key Key, storeID ids.StoreID) *Subscription {
	t.Helper()
	s, err := h.Subscribe(t.Context(), key, storeID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestFirstSignalCarriesSummaryWithoutHints(t *testing.T) {
	h := newHub(fakeRead, 3, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(4)), ids.StoreID{})
	ev := next(t, s)
	if ev.Inbox == nil || ev.Inbox.UnreadCount != 40 || len(ev.Inbox.Hints) != 0 || ev.Workspace != 0 {
		t.Fatalf("第一則應是無提示的 inbox 訊號：%+v", ev)
	}
	wantNone(t, s)
}

func TestInboxSignalReachesOnlyTheSameAccountAndAudience(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	b := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	st := subscribe(t, h, storeKey(idfixture.Account(1)), idfixture.Store(7))
	other := subscribe(t, h, buyer(idfixture.Account(2)), ids.StoreID{})
	for _, s := range []*Subscription{b, st, other} {
		next(t, s)
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintOrder, ids.InboxItemID{})
	if ev := next(t, b); ev.Inbox == nil || !slices.Equal(ev.Inbox.Hints, []model.StateHint{model.StateHintOrder}) {
		t.Fatalf("買家訂閱者應收到帶提示的訊號：%+v", ev)
	}
	wantNone(t, st)
	wantNone(t, other)
}

func TestStoreInboxSignalIsScopedToTheStore(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	a := subscribe(t, h, storeKey(idfixture.Account(1)), idfixture.Store(7))
	b := subscribe(t, h, storeKey(idfixture.Account(1)), idfixture.Store(8))
	next(t, a)
	next(t, b)
	h.InboxChanged(storeKey(idfixture.Account(1)), idfixture.Store(8), model.StateHintNone, ids.InboxItemID{})
	if ev := next(t, b); ev.Inbox == nil || ev.Inbox.UnreadCount != 18 {
		t.Fatalf("店 8 的訂閱者應收到訊號：%+v", ev)
	}
	wantNone(t, a)
}

func TestSignalsCoalesceAndHintsAreAUnion(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	next(t, s)
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintOrder, ids.InboxItemID{})
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintOrder, ids.InboxItemID{})
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, ids.InboxItemID{})
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintAfterSale, ids.InboxItemID{})
	ev := next(t, s)
	if ev.Inbox == nil || !slices.Equal(ev.Inbox.Hints, []model.StateHint{model.StateHintOrder, model.StateHintAfterSale}) {
		t.Fatalf("提示應是不重複的聯集：%+v", ev)
	}
	wantNone(t, s)
}

func TestStreamCapPerAccountRejectsWithResourceExhausted(t *testing.T) {
	h := newHub(fakeRead, 2, slog.New(slog.DiscardHandler))
	subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	subscribe(t, h, storeKey(idfixture.Account(1)), idfixture.Store(7))
	_, err := h.Subscribe(t.Context(), buyer(idfixture.Account(1)), ids.StoreID{})
	if apperr.KindOf(err) != apperr.KindResourceExhausted {
		t.Fatalf("超過上限應回 resource_exhausted：%v", err)
	}
	if _, err := h.Subscribe(t.Context(), buyer(idfixture.Account(2)), ids.StoreID{}); err != nil {
		t.Fatalf("別的帳號不受影響：%v", err)
	}
}

func TestClosingASubscriptionFreesItsSlot(t *testing.T) {
	h := newHub(fakeRead, 1, slog.New(slog.DiscardHandler))
	s, err := h.Subscribe(t.Context(), buyer(idfixture.Account(1)), ids.StoreID{})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s.Close()
	if _, err := s.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("關閉後 Next 應回 ErrClosed：%v", err)
	}
	if _, err := h.Subscribe(t.Context(), buyer(idfixture.Account(1)), ids.StoreID{}); err != nil {
		t.Fatalf("關閉後應能再開：%v", err)
	}
}

func TestSellerWorkspaceReachesOnlyThatStoresSubscribers(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	mine := subscribe(t, h, storeKey(idfixture.Account(1)), idfixture.Store(7))
	otherStore := subscribe(t, h, storeKey(idfixture.Account(2)), idfixture.Store(8))
	buyerSide := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	for _, s := range []*Subscription{mine, otherStore, buyerSide} {
		next(t, s)
	}
	h.workspaceChanged(idfixture.Store(7), SellerOrder)
	h.workspaceChanged(idfixture.Store(7), SellerOrder)
	if ev := next(t, mine); ev.Workspace != SellerOrder || ev.Inbox != nil {
		t.Fatalf("應先收到訂單訊號：%+v", ev)
	}
	wantNone(t, mine)
	wantNone(t, otherStore)
	wantNone(t, buyerSide)
}

func TestSubscribeValidatesAudienceAndStore(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	for name, tc := range map[string]struct {
		key     Key
		storeID ids.StoreID
	}{
		"STORE 沒有店": {storeKey(idfixture.Account(1)), ids.StoreID{}},
		"BUYER 帶了店": {buyer(idfixture.Account(1)), idfixture.Store(3)},
		"沒有帳號":      {buyer(idfixture.Account(0)), ids.StoreID{}},
		"未知受眾":      {Key{AccountID: idfixture.Account(1), Audience: "X"}, ids.StoreID{}},
	} {
		if _, err := h.Subscribe(t.Context(), tc.key, tc.storeID); err == nil {
			t.Errorf("%s：應被拒絕", name)
		}
	}
}

func TestFailedReadKeepsTheDirtyMarkAndHints(t *testing.T) {
	fail := true
	h := newHub(func(ctx context.Context, key Key, storeID ids.StoreID) (Inbox, error) {
		if fail {
			return Inbox{}, errors.New("db down")
		}
		return fakeRead(ctx, key, storeID)
	}, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	if _, err := s.Next(context.Background()); err == nil {
		t.Fatal("第一則讀取失敗應回錯誤")
	}
	fail = false
	if ev := next(t, s); ev.Inbox == nil {
		t.Fatalf("重試應再送第一則：%+v", ev)
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintOrder, ids.InboxItemID{})
	fail = true
	if _, err := s.Next(context.Background()); err == nil {
		t.Fatal("讀取失敗應回錯誤")
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintAfterSale, ids.InboxItemID{})
	fail = false
	ev := next(t, s)
	if ev.Inbox == nil || !slices.Equal(ev.Inbox.Hints, []model.StateHint{model.StateHintOrder, model.StateHintAfterSale}) {
		t.Fatalf("失敗前取走的提示不該遺失，期間新來的也要合併：%+v", ev)
	}
	wantNone(t, s)
}

func numberedIDs(n int) []ids.InboxItemID {
	out := make([]ids.InboxItemID, n)
	for i := range out {
		out[i] = ids.New[ids.InboxItemID](uuid.NewV7)
	}
	return out
}

func TestNewItemIDsAreAnOrderedDeduplicatedUnionAcrossCoalescedSignals(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	if ev := next(t, s); len(ev.Inbox.NewItemIDs) != 0 || ev.Inbox.NewItemsTruncated {
		t.Fatalf("連線建立的第一則不帶新通知 ID：%+v", ev.Inbox)
	}
	x := numberedIDs(2)
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[0])
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[1])
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[0])
	ev := next(t, s)
	if !slices.Equal(ev.Inbox.NewItemIDs, x) || ev.Inbox.NewItemsTruncated {
		t.Fatalf("合併的訊號應帶不重複的 ID 聯集（依到達順序）：%+v", ev.Inbox)
	}
	wantNone(t, s)
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[0])
	if ev := next(t, s); !slices.Equal(ev.Inbox.NewItemIDs, x[:1]) {
		t.Fatalf("聚合更新在下一則訊號再次帶同一個 ID：%+v", ev.Inbox)
	}
}

func TestSignalsWithoutANewItemCarryNoIDs(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	next(t, s)
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, ids.InboxItemID{})
	if ev := next(t, s); len(ev.Inbox.NewItemIDs) != 0 || ev.Inbox.NewItemsTruncated {
		t.Fatalf("已讀或刪除的訊號不帶 ID：%+v", ev.Inbox)
	}
}

func TestMoreThanTheCapMarksTruncatedAndDropsTheIDs(t *testing.T) {
	h := newHub(fakeRead, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	next(t, s)
	for _, id := range numberedIDs(MaxNewItemIDs) {
		h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, id)
	}
	if ev := next(t, s); len(ev.Inbox.NewItemIDs) != MaxNewItemIDs || ev.Inbox.NewItemsTruncated {
		t.Fatalf("剛好等於上限不算超過：%d 個、truncated=%v", len(ev.Inbox.NewItemIDs), ev.Inbox.NewItemsTruncated)
	}
	for _, id := range numberedIDs(MaxNewItemIDs + 1) {
		h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, id)
	}
	ev := next(t, s)
	if len(ev.Inbox.NewItemIDs) != 0 || !ev.Inbox.NewItemsTruncated {
		t.Fatalf("超過上限應標 truncated 且不帶 ID：%d 個、truncated=%v", len(ev.Inbox.NewItemIDs), ev.Inbox.NewItemsTruncated)
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, ids.New[ids.InboxItemID](uuid.NewV7))
	if ev := next(t, s); ev.Inbox.NewItemsTruncated || len(ev.Inbox.NewItemIDs) != 1 {
		t.Fatalf("truncated 只管那一則訊號：%+v", ev.Inbox)
	}
}

func TestRestoreAfterReadFailureKeepsTheIDsAndMergesLaterOnes(t *testing.T) {
	fail := false
	h := newHub(func(ctx context.Context, key Key, storeID ids.StoreID) (Inbox, error) {
		if fail {
			return Inbox{}, errors.New("read failed")
		}
		return fakeRead(ctx, key, storeID)
	}, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	next(t, s)
	x := numberedIDs(3)
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[0])
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[1])
	fail = true
	if _, err := s.Next(context.Background()); err == nil {
		t.Fatal("讀取失敗應回錯誤")
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, x[2])
	fail = false
	if ev := next(t, s); !slices.Equal(ev.Inbox.NewItemIDs, x) {
		t.Fatalf("失敗前取走的 ID 不該遺失，期間新來的接在後面：%+v", ev.Inbox)
	}
	wantNone(t, s)
}

func TestRestoreOverTheCapBecomesTruncated(t *testing.T) {
	fail := false
	h := newHub(func(ctx context.Context, key Key, storeID ids.StoreID) (Inbox, error) {
		if fail {
			return Inbox{}, errors.New("read failed")
		}
		return fakeRead(ctx, key, storeID)
	}, 8, slog.New(slog.DiscardHandler))
	s := subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	next(t, s)
	for _, id := range numberedIDs(MaxNewItemIDs) {
		h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, id)
	}
	fail = true
	if _, err := s.Next(context.Background()); err == nil {
		t.Fatal("讀取失敗應回錯誤")
	}
	h.InboxChanged(buyer(idfixture.Account(1)), ids.StoreID{}, model.StateHintNone, ids.New[ids.InboxItemID](uuid.NewV7))
	fail = false
	if ev := next(t, s); !ev.Inbox.NewItemsTruncated || len(ev.Inbox.NewItemIDs) != 0 {
		t.Fatalf("放回的 ID 加上新來的超過上限應標 truncated：%+v", ev.Inbox)
	}
}

func TestStreamCapAnswersInTheRequestLocale(t *testing.T) {
	h := newHub(fakeRead, 1, slog.New(slog.DiscardHandler))
	subscribe(t, h, buyer(idfixture.Account(1)), ids.StoreID{})
	_, err := h.Subscribe(uitext.WithLocale(t.Context(), uitext.EN), buyer(idfixture.Account(1)), ids.StoreID{})
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %q %v", sentence, locale, ok)
	}
}
