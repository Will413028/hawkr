package amego

import (
	"context"
	"sync/atomic"
	"time"
)

type Clock struct {
	offsetSec atomic.Int64
	now       func() time.Time
}

func NewClock() *Clock { return &Clock{now: time.Now} }

func newClockWithSource(now func() time.Time) *Clock { return &Clock{now: now} }

func (c *Clock) Now() time.Time {
	return c.now().Add(time.Duration(c.offsetSec.Load()) * time.Second)
}

func (c *Clock) Unix() int64 { return c.Now().Unix() }

func (c *Clock) OffsetSeconds() int64 { return c.offsetSec.Load() }

func (c *Clock) applyServerTime(serverUnix int64) {
	c.offsetSec.Store(serverUnix - c.now().Unix())
}

func (c *Clock) Resync(ctx context.Context, src ServerTimeSource) error {
	t, err := src.ServerTime(ctx)
	if err != nil {
		return err
	}
	c.applyServerTime(t.Unix())
	return nil
}

type ServerTimeSource interface {
	ServerTime(ctx context.Context) (time.Time, error)
}
