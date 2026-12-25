package purge

import (
	"context"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindPurgePersonalData = "ordering.purge_personal_data"
	purgeMaxAttempts      = 3
	purgeInterval         = 24 * time.Hour
)

type PersonalDataArgs struct {
	BuyerID     int64 `json:"buyer_id,omitempty"`
	Deactivated bool  `json:"deactivated,omitempty"`
}

func (PersonalDataArgs) Kind() string { return KindPurgePersonalData }

func (PersonalDataArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(purgeMaxAttempts)
}

type personalDataWorker struct {
	river.WorkerDefaults[PersonalDataArgs]
	svc *Service
}

func (w *personalDataWorker) Work(ctx context.Context, job *river.Job[PersonalDataArgs]) error {
	return jobs.WorkPages(ctx, w.svc.d.Logger, job.JobRow, func(ctx context.Context, cursor uuid.UUID) (*uuid.UUID, error) {
		return w.svc.PurgePage(ctx, job.Args.BuyerID, cursor)
	})
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &personalDataWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(purgeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PersonalDataArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindPurgePersonalData, RunOnStart: true},
		),
	}
}
