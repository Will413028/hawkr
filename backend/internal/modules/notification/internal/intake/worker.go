package intake

import (
	"context"

	"github.com/riverqueue/river"
)

type processWorker struct {
	river.WorkerDefaults[ProcessArgs]
	service *Service
}

func (w *processWorker) Work(ctx context.Context, job *river.Job[ProcessArgs]) error {
	return w.service.Process(ctx, job.Args.IntentID)
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &processWorker{service: s})
	river.AddWorker(workers, &fanoutWorker{service: s})
}
