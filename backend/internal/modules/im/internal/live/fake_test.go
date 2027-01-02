package live

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeReader struct {
	mu     sync.Mutex
	convs  map[uuid.UUID][]model.Message
	owner  map[uuid.UUID]partyKey
	unread int64
	calls  struct{ unread int }
	active []uuid.UUID
}

func newFakeReader() *fakeReader {
	return &fakeReader{convs: map[uuid.UUID][]model.Message{}, owner: map[uuid.UUID]partyKey{}}
}

func (f *fakeReader) add(c uuid.UUID, seq int64, sender model.PartyKind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.convs[c] = append(f.convs[c], model.Message{ID: uuid.NewV7(), ConversationID: c, Seq: seq, SenderKind: sender, Type: model.TypeText})
}

func (f *fakeReader) MessagesAfter(_ context.Context, c uuid.UUID, p model.Party, after int64, size int32) (model.MessagePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if o, ok := f.owner[c]; ok && o != (partyKey{p.Kind, p.ID()}) {
		return model.MessagePage{}, apperr.DeveloperOnly(apperr.KindNotFound, "not found")
	}
	var items []model.Message
	for _, m := range f.convs[c] {
		if m.Seq > after {
			items = append(items, m)
		}
	}
	slices.SortFunc(items, func(a, b model.Message) int { return int(a.Seq - b.Seq) })
	if len(items) > int(size) {
		return model.MessagePage{Items: items[:size], HasMore: true}, nil
	}
	return model.MessagePage{Items: items}, nil
}

func (f *fakeReader) UnreadTotal(context.Context, model.Party) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls.unread++
	return f.unread, nil
}

func (f *fakeReader) ActiveSince(context.Context, model.Party, time.Time, int) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.active), nil
}

type fakeStreams struct {
	mu       sync.Mutex
	open     int
	deleted  int
	extended [][]Stream
	now      time.Time
	nowErrs  int
	nowCalls int
}

func (f *fakeStreams) Open(context.Context, model.PartyKind, uuid.UUID, uuid.UUID, int, time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open++
	return nil
}
func (f *fakeStreams) Extend(_ context.Context, streams []Stream, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.extended = append(f.extended, slices.Clone(streams))
	return nil
}

func (f *fakeStreams) DatabaseNow(context.Context) (time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nowCalls++
	if f.nowErrs > 0 {
		f.nowErrs--
		return time.Time{}, errors.New("db down")
	}
	return f.now, nil
}
func (f *fakeStreams) Delete(_ context.Context, ids []uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted += len(ids)
	return nil
}

var fakeDatabaseStart = time.Unix(5000, 0)

func newTestHub(t *testing.T, r Reader, cfg Config) *Hub {
	t.Helper()
	return newTestHubStreams(t, r, &fakeStreams{now: fakeDatabaseStart}, cfg)
}

func newTestHubStreams(t *testing.T, r Reader, s Streams, cfg Config) *Hub {
	t.Helper()
	if cfg.NewID == nil {
		cfg.NewID = uuid.NewV7
	}
	return NewHub(r, s, cfg)
}

func buyerParty(id uuid.UUID) model.Party {
	return model.Party{Kind: model.PartyBuyer, BuyerID: ids.From[ids.BuyerID](id)}
}

func storeParty(id ids.StoreID) model.Party {
	st := seller.Store{
		StoreID: id, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(2000)).UUID())), Status: seller.Active, Sanctions: seller.NoSanctions(),
		Conditions: seller.Conditions{Derived: true, Active: true, NotClosing: true},
	}
	return model.Party{Kind: model.PartyStore, Store: &st}
}

func drain(t *testing.T, s *Subscription) []Event {
	t.Helper()
	var out []Event
	for {
		ev, ok, err := s.poll(t.Context())
		if err != nil {
			t.Fatalf("poll：%v", err)
		}
		if !ok {
			return out
		}
		out = append(out, ev)
	}
}

func seqs(evs []Event, updated bool) []int64 {
	var out []int64
	for _, e := range evs {
		if e.Kind == EventMessage && e.Updated == updated {
			out = append(out, e.Message.Seq)
		}
	}
	return out
}

func kinds(evs []Event) []EventKind {
	out := make([]EventKind, len(evs))
	for i, e := range evs {
		out[i] = e.Kind
	}
	return out
}
