package outbox

import (
	"context"
	"runtime/debug"
	"sync"
	"time"

	"go.uber.org/zap"
)

type DailyScheduler struct {
	hourUTC, minuteUTC int
	jobName            string
	run                func(ctx context.Context)
	logger             *zap.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
}

func NewDailyScheduler(hourUTC, minuteUTC int, jobName string, run func(ctx context.Context), logger *zap.Logger) *DailyScheduler {
	return &DailyScheduler{hourUTC: hourUTC, minuteUTC: minuteUTC, jobName: jobName, run: run, logger: logger}
}

func (s *DailyScheduler) Start(ctx context.Context) {
	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	go s.loop(runCtx)
}

func (s *DailyScheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *DailyScheduler) loop(ctx context.Context) {
	for {
		next := NextOccurrence(time.Now().UTC(), s.hourUTC, s.minuteUTC)
		s.logger.Info("cron next run scheduled", zap.String("job", s.jobName), zap.Time("at", next))

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}

		if ctx.Err() != nil {
			return
		}
		s.tick(ctx)
	}
}

func (s *DailyScheduler) tick(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("cron job panicked",
				zap.String("job", s.jobName),
				zap.Any("recovered", r),
				zap.ByteString("stack", debug.Stack()))
		}
	}()
	s.run(ctx)
}

func NextOccurrence(now time.Time, targetHourUTC, targetMinuteUTC int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), targetHourUTC, targetMinuteUTC, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}
