package worker

import (
	"context"
	"time"
)

const pdfInterval = 60 * time.Second

type pdfRunner interface {
	RunOnce(ctx context.Context) error
}

type pdfWorker struct{ uc pdfRunner }

func (w *pdfWorker) RunOnce(ctx context.Context) error { return w.uc.RunOnce(ctx) }
