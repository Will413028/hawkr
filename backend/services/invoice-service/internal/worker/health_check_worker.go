package worker

import (
	"context"
	"time"
)

const hcInterval = 60 * time.Second

type hcRunner interface {
	RunOnce(ctx context.Context) error
}

type healthCheckWorker struct{ uc hcRunner }

func (w *healthCheckWorker) RunOnce(ctx context.Context) error { return w.uc.RunOnce(ctx) }
