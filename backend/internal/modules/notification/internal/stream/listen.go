package stream

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Conn interface {
	Listen(ctx context.Context) error

	Wait(ctx context.Context) (payload string, err error)
	Close(ctx context.Context)
}

type Dial func(ctx context.Context) (Conn, error)

func DialPG(cfg *pgx.ConnConfig) Dial {
	return func(ctx context.Context) (Conn, error) {
		c, err := pgx.ConnectConfig(ctx, cfg.Copy())
		if err != nil {
			return nil, err
		}
		return &pgConn{c: c}, nil
	}
}

type pgConn struct{ c *pgx.Conn }

func (p *pgConn) Listen(ctx context.Context) error {
	_, err := p.c.Exec(ctx, "LISTEN "+Channel)
	return err
}

func (p *pgConn) Wait(ctx context.Context) (string, error) {
	n, err := p.c.WaitForNotification(ctx)
	if err != nil {
		return "", err
	}
	return n.Payload, nil
}

func (p *pgConn) Close(ctx context.Context) { _ = p.c.Close(ctx) }

const stableAfter = 10 * time.Second

func (h *Hub) Run(ctx context.Context, dial Dial) error {
	defer h.shutdown()
	base, maxWait := h.backoffBase, h.backoffMax
	if base <= 0 {
		base = 500 * time.Millisecond
	}
	if maxWait <= 0 {
		maxWait = 30 * time.Second
	}
	jitter := h.jitter
	if jitter == nil {
		jitter = rand.Float64
	}
	now, sleep := h.now, h.sleep
	if now == nil {
		now = func() time.Time { return time.Time{} }
	}
	if sleep == nil {
		sleep = sleepCtx
	}
	wait := base
	for ctx.Err() == nil {
		c, err := h.connect(ctx, dial)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			h.log.WarnContext(ctx, "notification.listener_connect_failed", "error", err, "retry_in_ms", wait.Milliseconds())
		} else {
			h.resync()
			h.markListening()
			upSince := now()
			err = h.pump(ctx, c)
			c.Close(context.WithoutCancel(ctx))
			if ctx.Err() != nil {
				break
			}
			if now().Sub(upSince) >= stableAfter {
				wait = base
			}
			h.log.WarnContext(ctx, "notification.listener_interrupted", "error", err, "retry_in_ms", wait.Milliseconds())
		}
		sleep(ctx, time.Duration(float64(wait)*(0.5+0.5*jitter())))
		wait = min(wait*2, maxWait)
	}
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (h *Hub) connect(ctx context.Context, dial Dial) (Conn, error) {
	c, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.Listen(ctx); err != nil {
		c.Close(context.WithoutCancel(ctx))
		return nil, err
	}
	return c, nil
}

func (h *Hub) pump(ctx context.Context, c Conn) error {
	for {
		raw, err := c.Wait(ctx)
		if err != nil {
			return err
		}
		h.dispatch(raw)
	}
}

func (h *Hub) Listening() <-chan struct{} { return h.listening }

func (h *Hub) markListening() {
	h.listenOnce.Do(func() { close(h.listening) })
}

func (h *Hub) dispatch(raw string) {
	p, err := decode(raw)
	if err != nil {
		h.log.Warn("notification.stream_notification_invalid", "error", err)
		return
	}
	switch p.Kind {
	case kindInbox:
		var item ids.InboxItemID
		if p.Item != "" {
			item = ids.MustParse[ids.InboxItemID](p.Item)
		}
		h.InboxChanged(Key{AccountID: p.Account, Audience: model.Audience(p.Audience)}, p.Store, model.StateHint(p.Hint), item)
	case kindWorkspace:
		h.workspaceChanged(p.Store, SellerChange(p.Change))
	}
}

func (h *Hub) resync() {
	h.mu.Lock()
	subs := make([]*Subscription, 0, len(h.byAccount))
	for _, set := range h.byKey {
		for s := range set {
			subs = append(subs, s)
		}
	}
	h.mu.Unlock()
	for _, s := range subs {
		s.mark(func() {
			s.inboxDirty = true
			if !s.storeID.IsZero() {
				if !containsChange(s.changes, SellerOrder) {
					s.changes = append(s.changes, SellerOrder)
				}
			}
		})
	}
}

func containsChange(cs []SellerChange, c SellerChange) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

func (h *Hub) shutdown() {
	h.mu.Lock()
	h.down = true
	var subs []*Subscription
	for _, set := range h.byKey {
		for s := range set {
			subs = append(subs, s)
		}
	}
	h.mu.Unlock()
	for _, s := range subs {
		s.Close()
	}
}
