package syncutil

import (
	"context"
	"fmt"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"

	"github.com/Will413028/hawkr/go-pkg/logger"
)

type Group struct {
	*errgroup.Group
	ctx           context.Context
	panicCallback func(r any)
}

type Option func(*Group)

func WithPanicCallback(cb func(r any)) Option {
	return func(g *Group) { g.panicCallback = cb }
}

func NewGroup(ctx context.Context, opts ...Option) *Group {
	g := &Group{Group: new(errgroup.Group), ctx: ctx}
	for _, opt := range opts {
		opt(g)
	}
	return g
}

func (g *Group) Go(f func() error) {
	g.Group.Go(func() error {
		return recoverPanic(g.ctx, f, g.panicCallback)
	})
}

func (g *Group) TryGo(f func() error) bool {
	return g.Group.TryGo(func() error {
		return recoverPanic(g.ctx, f, g.panicCallback)
	})
}

func SafeGo(ctx context.Context, f func()) {
	go func() {
		_ = recoverPanic(ctx, func() error {
			f()
			return nil
		}, nil)
	}()
}

func recoverPanic(ctx context.Context, f func() error, cb func(r any)) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error(ctx, "syncutil: goroutine panic recovered", zap.Any("recover", r), zap.Stack("stack"))
			if cb != nil {
				cb(r)
			}
			err = fmt.Errorf("syncutil: recovered panic: %v", r)
		}
	}()
	return f()
}
