package run

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/jackc/pgx/v5"

	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const MaxSubscriptions = 500

const (
	reconnectMin = time.Second
	reconnectMax = 30 * time.Second
)

type Hub struct {
	db     *db.DB
	max    int
	logger *slog.Logger

	listenFn func(ctx context.Context, ready func()) error
	sleep    func(ctx context.Context, d time.Duration) error

	mu    sync.Mutex
	subs  map[ids.AgentRunID]map[*Subscription]struct{}
	count int
}

func NewHub(d *db.DB, max int, logger *slog.Logger) *Hub {
	h := &Hub{db: d, max: max, logger: logger, sleep: sleepCtx, subs: map[ids.AgentRunID]map[*Subscription]struct{}{}}
	h.listenFn = h.listen
	return h
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type Subscription struct {
	C     chan struct{}
	runID ids.AgentRunID
	hub   *Hub
}

func (h *Hub) Subscribe(l uitext.Locale, runID ids.AgentRunID) (*Subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.count >= h.max {
		return nil, apperr.ForUser(apperr.KindResourceExhausted, proctext.ErrorTooManyWatchers(l)).WithRetryAfter(5 * time.Second)
	}
	s := &Subscription{C: make(chan struct{}, 1), runID: runID, hub: h}
	if h.subs[runID] == nil {
		h.subs[runID] = map[*Subscription]struct{}{}
	}
	h.subs[runID][s] = struct{}{}
	h.count++
	return s, nil
}

func (s *Subscription) Close() {
	h := s.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.subs[s.runID]
	if _, ok := set[s]; !ok {
		return
	}
	delete(set, s)
	if len(set) == 0 {
		delete(h.subs, s.runID)
	}
	h.count--
}

func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count
}

func wake(s *Subscription) {
	select {
	case s.C <- struct{}{}:
	default:
	}
}

func (h *Hub) notify(runID ids.AgentRunID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs[runID] {
		wake(s)
	}
}

func (h *Hub) notifyAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.subs {
		for s := range set {
			wake(s)
		}
	}
}

func (h *Hub) Run(ctx context.Context) error {
	backoff := reconnectMin
	for {
		err := h.listenFn(ctx, func() { backoff = reconnectMin })
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		h.logger.WarnContext(ctx, "procurement.listener_interrupted", "error", err, "retry_in_ms", backoff.Milliseconds())
		if err := h.sleep(ctx, backoff); err != nil {
			return err
		}
		backoff = min(backoff*2, reconnectMax)
	}
}

func (h *Hub) listen(ctx context.Context, ready func()) error {
	conn, err := pgx.ConnectConfig(ctx, h.db.Pool().Config().ConnConfig.Copy())
	if err != nil {
		return fmt.Errorf("連線：%w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN "+notifyChannel); err != nil {
		return fmt.Errorf("LISTEN：%w", err)
	}
	ready()
	h.notifyAll()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("等待通知：%w", err)
		}
		id, err := ids.Parse[ids.AgentRunID](n.Payload)
		if err != nil {
			h.notifyAll()
			continue
		}
		h.notify(id)
	}
}
