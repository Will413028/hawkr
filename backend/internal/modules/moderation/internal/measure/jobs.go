package measure

import (
	"time"

	"github.com/riverqueue/river"
)

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &effectWorker{service: s})
	river.AddWorker(workers, &reconcileWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileTerminationsArgs{}, nil },
			&river.PeriodicJobOpts{ID: "moderation.reconcile_terminations", RunOnStart: true},
		),
	}
}
