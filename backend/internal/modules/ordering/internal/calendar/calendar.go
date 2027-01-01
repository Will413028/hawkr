package calendar

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const (
	CoverageCheckInterval = 24 * time.Hour
	CoverageCheckKind     = "ordering.calendar_coverage_check"
)

type Loader interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Deps struct {
	Calendar Loader
	Now      func() time.Time
	Logger   *slog.Logger
}

type Service struct {
	d Deps
}

func New(d Deps) *Service {
	if d.Calendar == nil {
		panic("ordering/calendar: missing Calendar")
	}
	if d.Now == nil {
		panic("ordering/calendar: missing Now")
	}
	required.Deps("calendar.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

func (s *Service) CheckCoverage(ctx context.Context) error {
	today := twtime.Day(s.d.Now())
	if today.Month() != time.December {
		return nil
	}
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return err
	}
	nextYear := today.Year() + 1
	if !cal.Covers(nextYear) {
		s.d.Logger.ErrorContext(ctx, "ordering.calendar_next_year_missing", "next_year", nextYear, "ordering_calendar_next_year_missing", 1)
	}
	return nil
}

type CoverageCheckArgs struct{}

func (CoverageCheckArgs) Kind() string { return CoverageCheckKind }

func (CoverageCheckArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(CoverageCheckInterval)
}

type coverageCheckWorker struct {
	river.WorkerDefaults[CoverageCheckArgs]
	svc *Service
}

func (w *coverageCheckWorker) Work(ctx context.Context, _ *river.Job[CoverageCheckArgs]) error {
	return w.svc.CheckCoverage(ctx)
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &coverageCheckWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(CoverageCheckInterval),
			func() (river.JobArgs, *river.InsertOpts) { return CoverageCheckArgs{}, nil },
			&river.PeriodicJobOpts{ID: CoverageCheckKind, RunOnStart: true},
		),
	}
}
