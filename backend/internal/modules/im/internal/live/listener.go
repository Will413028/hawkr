package live

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Conn interface {
	Listen(ctx context.Context) error

	Wait(ctx context.Context, timeout time.Duration) (payload string, ok bool, err error)

	Alive(ctx context.Context) (time.Time, error)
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

func (p *pgConn) Wait(ctx context.Context, timeout time.Duration) (string, bool, error) {
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	n, err := p.c.WaitForNotification(wctx)
	switch {
	case err == nil:
		return n.Payload, true, nil
	case ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
		return "", false, nil
	}
	return "", false, err
}

func (p *pgConn) Alive(ctx context.Context) (time.Time, error) {
	var t time.Time
	err := p.c.QueryRow(ctx, "SELECT now()").Scan(&t)
	return t, err
}

func (p *pgConn) Close(ctx context.Context) { _ = p.c.Close(ctx) }

func (h *Hub) listenLoop(ctx context.Context, dial Dial) {
	bo := &Backoff{Base: h.cfg.BackoffBase, Max: h.cfg.BackoffMax, Rand: h.cfg.Rand}
	lastOK, ok := h.startTime(ctx, bo)
	if !ok {
		return
	}
	bo.Reset()
	for ctx.Err() == nil {
		c, err := h.connect(ctx, dial)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			d := bo.Next()
			h.cfg.Logger.WarnContext(ctx, "im.listener_connect_failed", "error", err, "retry_in_ms", d.Milliseconds())
			if h.cfg.Sleep(ctx, d) != nil {
				return
			}
			continue
		}
		bo.Reset()
		if !lastOK.IsZero() {
			h.epoch(lastOK)
		}
		err = h.serve(ctx, c, &lastOK)
		c.Close(context.WithoutCancel(ctx))
		if ctx.Err() != nil {
			return
		}
		d := bo.Next()
		h.cfg.Logger.WarnContext(ctx, "im.listener_interrupted", "error", err, "retry_in_ms", d.Milliseconds())
		if h.cfg.Sleep(ctx, d) != nil {
			return
		}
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

func (h *Hub) serve(ctx context.Context, c Conn, lastOK *time.Time) error {
	tick, stop := h.cfg.NewTicker(h.cfg.AliveEvery)
	defer stop()
	alive := func() error {
		t, err := c.Alive(ctx)
		if err == nil {
			*lastOK = t
		}
		return err
	}
	if err := alive(); err != nil {
		return err
	}
	for {
		payload, ok, err := c.Wait(ctx, h.cfg.AliveEvery)
		if err != nil {
			return err
		}
		if ok {
			h.dispatch(payload)
		}
		select {
		case <-tick:
			if err := alive(); err != nil {
				return err
			}
		default:
		}
	}
}

func (h *Hub) startTime(ctx context.Context, bo *Backoff) (time.Time, bool) {
	for ctx.Err() == nil {
		t, err := h.streams.DatabaseNow(ctx)
		if err == nil {
			return t, true
		}
		if ctx.Err() != nil {
			break
		}
		d := bo.Next()
		h.cfg.Logger.WarnContext(ctx, "im.database_time_unavailable", "error", err, "retry_in_ms", d.Milliseconds())
		if h.cfg.Sleep(ctx, d) != nil {
			break
		}
	}
	return time.Time{}, false
}
