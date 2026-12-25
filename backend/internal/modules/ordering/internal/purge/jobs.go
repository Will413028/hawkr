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
	KindSyncVisibility    = "ordering.sync_recipient_visibility"
	purgeMaxAttempts      = 3
	purgeInterval         = 24 * time.Hour
	visibilityInterval    = 5 * time.Minute
)

type PersonalDataArgs struct {
	BuyerID int64 `json:"buyer_id,omitempty"`
}

func (PersonalDataArgs) Kind() string { return KindPurgePersonalData }

func (PersonalDataArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(purgeMaxAttempts)
}

type VisibilityArgs struct {
	BuyerID int64 `json:"buyer_id,omitempty"`
}

func (VisibilityArgs) Kind() string { return KindSyncVisibility }

func (VisibilityArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(purgeMaxAttempts)
}

type visibilityWorker struct {
	river.WorkerDefaults[VisibilityArgs]
	svc *Service
}

func (w *visibilityWorker) Work(ctx context.Context, job *river.Job[VisibilityArgs]) error {
	return jobs.WorkPages(ctx, w.svc.d.Logger, job.JobRow, func(ctx context.Context, cursor uuid.UUID) (*uuid.UUID, error) {
		return w.svc.SyncVisibilityPage(ctx, job.Args.BuyerID, cursor)
	})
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
	river.AddWorker(workers, &visibilityWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(purgeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PersonalDataArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindPurgePersonalData, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(visibilityInterval),
			func() (river.JobArgs, *river.InsertOpts) { return VisibilityArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindSyncVisibility, RunOnStart: true},
		),
	}
}
