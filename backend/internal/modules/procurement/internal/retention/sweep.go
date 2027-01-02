package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindClearAcceptanceSweep = "procurement.clear_acceptance_sweep"
	SweepPageSize            = 200
	sweepInterval            = 24 * time.Hour
	sweepMaxAttempts         = 3
)

type Orders interface {
	ClearedQuoteAcceptances(ctx context.Context, acceptanceIDs []ids.QuoteAcceptanceID) ([]ids.QuoteAcceptanceID, error)
}

type ClearAcceptanceSweepArgs struct{}

func (ClearAcceptanceSweepArgs) Kind() string { return KindClearAcceptanceSweep }

func (ClearAcceptanceSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(sweepInterval)
	o.MaxAttempts = sweepMaxAttempts
	return o
}

type clearAcceptanceSweepWorker struct {
	river.WorkerDefaults[ClearAcceptanceSweepArgs]
	s *Service
}

func (w *clearAcceptanceSweepWorker) Work(ctx context.Context, job *river.Job[ClearAcceptanceSweepArgs]) error {
	return jobs.WorkPages(ctx, w.s.logger, w.s.SweepPage)
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(sweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ClearAcceptanceSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindClearAcceptanceSweep, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(sweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireConversationsSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindExpireConversationsSweep, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(ErasureSweepEvery),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindPurgeSweep, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(ErasureSweepEvery),
			func() (river.JobArgs, *river.InsertOpts) { return HideSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: KindHideSweep, RunOnStart: true},
		),
	}
}

func (s *Service) SweepPage(ctx context.Context, after ids.QuoteAcceptanceID) (*ids.QuoteAcceptanceID, error) {
	if s.orders == nil {
		return nil, errors.New("retention：補掃接受單需要 ordering")
	}
	ids, err := store.New(s.db.Conn(ctx)).ListUnclearedAcceptanceIDs(ctx, store.ListUnclearedAcceptanceIDsParams{AfterID: after, PageSize: SweepPageSize})
	if err != nil {
		return nil, fmt.Errorf("retention：列出尚未清除的接受單：%w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	cleared, err := s.orders.ClearedQuoteAcceptances(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("retention：查訂單是否已清除：%w", err)
	}
	var errs []error
	for _, id := range cleared {
		errs = append(errs, s.OnOrderPersonalDataCleared(ctx, &id))
	}
	if len(ids) < SweepPageSize {
		return nil, errors.Join(errs...)
	}
	return &ids[len(ids)-1], errors.Join(errs...)
}
