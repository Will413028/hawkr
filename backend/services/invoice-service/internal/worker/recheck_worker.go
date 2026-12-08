package worker

import (
	"context"
	"time"
)

const rcInterval = 60 * time.Second

type rcRunner interface {
	RunOnce(ctx context.Context) error
}

type recheckWorker struct{ uc rcRunner }

func (w *recheckWorker) RunOnce(ctx context.Context) error { return w.uc.RunOnce(ctx) }
