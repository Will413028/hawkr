package outbox

import (
	"context"
	"time"
)

type Scheduler struct {
	interval        time.Duration
	run             func(ctx context.Context) error
	onPanic         func(ctx context.Context, recovered any)
	onError         func(ctx context.Context, err error)
	hasInitialDelay bool
	initialDelay    time.Duration
	cancel          context.CancelFunc
	done            chan struct{}
}

type Option func(*Scheduler)

func WithInitialDelay(d time.Duration) Option {
	return func(s *Scheduler) {
		s.hasInitialDelay = true
		s.initialDelay = d
	}
}

func NewScheduler(
	interval time.Duration,
	run func(ctx context.Context) error,
	onPanic func(ctx context.Context, recovered any),
	onError func(ctx context.Context, err error),
	opts ...Option,
) *Scheduler {
	s := &Scheduler{interval: interval, run: run, onPanic: onPanic, onError: onError}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Scheduler) Start(ctx context.Context) {
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.done = done
	s.cancel = cancel
	go func() {
		defer close(done)
		s.loop(runCtx)
	}()
}

func (s *Scheduler) Stop() {
	if s.cancel == nil {
		return
	}
	s.cancel()
	<-s.done
}

func (s *Scheduler) loop(ctx context.Context) {
	if s.hasInitialDelay {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.initialDelay):
		}
		s.tick(ctx)
	}

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil && s.onPanic != nil {
			s.onPanic(ctx, r)
		}
	}()
	if err := s.run(ctx); err != nil && s.onError != nil {
		s.onError(ctx, err)
	}
}
