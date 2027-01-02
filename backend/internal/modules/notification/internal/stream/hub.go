package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const MaxPerAccount = 8

const retryAfter = 5 * time.Second

const MaxNewItemIDs = 20

type SellerChange int

const (
	SellerOrder SellerChange = iota + 1
)

func (c SellerChange) valid() bool { return c == SellerOrder }

type Key struct {
	AccountID ids.AccountID
	Audience  model.Audience
}

type Inbox struct {
	UnreadCount int32

	LatestItemID *ids.InboxItemID

	Hints []model.StateHint

	NewItemIDs []ids.InboxItemID

	NewItemsTruncated bool
}

type Event struct {
	Inbox     *Inbox
	Workspace SellerChange
}

type Hub struct {
	read  func(ctx context.Context, key Key, storeID ids.StoreID) (Inbox, error)
	limit int
	log   *slog.Logger

	backoffBase, backoffMax time.Duration
	jitter                  func() float64
	now                     func() time.Time
	sleep                   func(ctx context.Context, d time.Duration)
	listening               chan struct{}
	listenOnce              sync.Once

	mu        sync.Mutex
	down      bool
	byKey     map[Key]map[*Subscription]struct{}
	byStore   map[ids.StoreID]map[*Subscription]struct{}
	byAccount map[ids.AccountID]int
}

func NewHub(read func(ctx context.Context, key Key, storeID ids.StoreID) (Inbox, error), log *slog.Logger, now func() time.Time) *Hub {
	required.Deps("stream.NewHub", map[string]bool{"Logger": log == nil})
	h := newHub(read, MaxPerAccount, log)
	h.now = now
	return h
}

func newHub(read func(context.Context, Key, ids.StoreID) (Inbox, error), limit int, log *slog.Logger) *Hub {
	return &Hub{
		log:  log,
		read: read, limit: limit, listening: make(chan struct{}),
		byKey: map[Key]map[*Subscription]struct{}{}, byStore: map[ids.StoreID]map[*Subscription]struct{}{}, byAccount: map[ids.AccountID]int{},
	}
}

func (h *Hub) Subscribe(ctx context.Context, key Key, storeID ids.StoreID) (*Subscription, error) {
	switch {
	case key.AccountID.IsZero():
		return nil, fmt.Errorf("notification/stream：帳號 %s 不合法", key.AccountID)
	case key.Audience == model.AudienceStore && storeID.IsZero():
		return nil, fmt.Errorf("notification/stream：STORE 受眾需要店家")
	case key.Audience == model.AudienceBuyer && !storeID.IsZero():
		return nil, fmt.Errorf("notification/stream：BUYER 受眾不帶店家")
	case key.Audience != model.AudienceBuyer && key.Audience != model.AudienceStore:
		return nil, fmt.Errorf("notification/stream：受眾 %q 不合法", key.Audience)
	}
	s := &Subscription{hub: h, key: key, storeID: storeID, wake: make(chan struct{}, 1), first: true}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.down {
		return nil, ErrClosed
	}
	if h.byAccount[key.AccountID] >= h.limit {
		return nil, apperr.ForUser(apperr.KindResourceExhausted, text.StreamTooMany(uitext.LocaleFrom(ctx))).WithRetryAfter(retryAfter)
	}
	h.byAccount[key.AccountID]++
	add(h.byKey, key, s)
	if !storeID.IsZero() {
		add(h.byStore, storeID, s)
	}
	return s, nil
}

func add[K comparable](m map[K]map[*Subscription]struct{}, k K, s *Subscription) {
	set := m[k]
	if set == nil {
		set = map[*Subscription]struct{}{}
		m[k] = set
	}
	set[s] = struct{}{}
}

func remove[K comparable](m map[K]map[*Subscription]struct{}, k K, s *Subscription) {
	set := m[k]
	delete(set, s)
	if len(set) == 0 {
		delete(m, k)
	}
}

func (h *Hub) InboxChanged(key Key, storeID ids.StoreID, hint model.StateHint, itemID ids.InboxItemID) {
	h.mu.Lock()
	subs := make([]*Subscription, 0, len(h.byKey[key]))
	for s := range h.byKey[key] {
		if s.storeID == storeID {
			subs = append(subs, s)
		}
	}
	h.mu.Unlock()
	for _, s := range subs {
		s.mark(func() {
			s.inboxDirty = true
			if hint != model.StateHintNone && !slices.Contains(s.hints, hint) {
				s.hints = append(s.hints, hint)
			}
			s.addItem(itemID)
		})
	}
}

func (h *Hub) workspaceChanged(storeID ids.StoreID, change SellerChange) {
	h.mu.Lock()
	subs := make([]*Subscription, 0, len(h.byStore[storeID]))
	for s := range h.byStore[storeID] {
		subs = append(subs, s)
	}
	h.mu.Unlock()
	for _, s := range subs {
		s.mark(func() {
			if !slices.Contains(s.changes, change) {
				s.changes = append(s.changes, change)
			}
		})
	}
}

type Subscription struct {
	hub     *Hub
	key     Key
	storeID ids.StoreID
	wake    chan struct{}

	mu         sync.Mutex
	closed     bool
	first      bool
	inboxDirty bool
	hints      []model.StateHint
	newItems   []ids.InboxItemID
	truncated  bool
	changes    []SellerChange
}

func (s *Subscription) addItem(id ids.InboxItemID) {
	if id.IsZero() || s.truncated || slices.Contains(s.newItems, id) {
		return
	}
	if len(s.newItems) >= MaxNewItemIDs {
		s.truncated = true
		s.newItems = nil
		return
	}
	s.newItems = append(s.newItems, id)
}

var ErrClosed = errors.New("notification/stream：訂閱已關閉")

func (s *Subscription) mark(update func()) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	update()
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Subscription) Next(ctx context.Context) (Event, error) {
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return Event{}, ErrClosed
		}
		switch {
		case s.first || s.inboxDirty:
			s.first, s.inboxDirty = false, false
			hints, items, truncated := s.hints, s.newItems, s.truncated
			s.hints, s.newItems, s.truncated = nil, nil, false
			s.mu.Unlock()
			in, err := s.hub.read(ctx, s.key, s.storeID)
			if err != nil {
				s.restoreInbox(hints, items, truncated)
				return Event{}, err
			}
			in.Hints = hints
			in.NewItemIDs, in.NewItemsTruncated = items, truncated
			return Event{Inbox: &in}, nil
		case len(s.changes) > 0:
			c := s.changes[0]
			s.changes = s.changes[1:]
			s.mu.Unlock()
			return Event{Workspace: c}, nil
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return Event{}, ctx.Err()
		case <-s.wake:
		}
	}
}

func (s *Subscription) restoreInbox(hints []model.StateHint, items []ids.InboxItemID, truncated bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inboxDirty = true
	for _, h := range hints {
		if !slices.Contains(s.hints, h) {
			s.hints = append(s.hints, h)
		}
	}
	pending := s.newItems
	s.newItems = nil
	if truncated {
		s.truncated = true
	}
	for _, id := range append(slices.Clone(items), pending...) {
		s.addItem(id)
	}
}

func (s *Subscription) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	h := s.hub
	h.mu.Lock()
	remove(h.byKey, s.key, s)
	if !s.storeID.IsZero() {
		remove(h.byStore, s.storeID, s)
	}
	if h.byAccount[s.key.AccountID]--; h.byAccount[s.key.AccountID] <= 0 {
		delete(h.byAccount, s.key.AccountID)
	}
	h.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
