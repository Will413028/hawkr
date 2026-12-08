package bizcalendarrelay

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const (
	pastDays   = 30
	futureDays = 400
)

const reconcileInterval = 24 * time.Hour

type Client interface {
	ReplaceBusinessDayMirror(ctx context.Context, from, to time.Time, holidays []time.Time) error
}

type Loader interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

const pushRounds = 3

const pushMaxAttempts = 10

type PushArgs struct{}

func (PushArgs) Kind() string { return "legacy.bizcalendar_push" }

func (PushArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: pushMaxAttempts} }

func OnCalendarImported(q jobs.Enqueuer) func(context.Context, bizcalendar.CalendarImported) error {
	return func(ctx context.Context, _ bizcalendar.CalendarImported) error {
		return q.Enqueue(ctx, PushArgs{}, nil)
	}
}

func Batch(cal *bizcalendar.Calendar, now time.Time) (from, to time.Time, holidays []time.Time, ok bool) {
	today := twtime.Day(now)
	windowStart := today.AddDate(0, 0, -pastDays)
	windowEnd := today.AddDate(0, 0, futureDays)
	through, covered := cal.CoveredThrough(today)
	if !covered {
		return windowStart, time.Time{}, nil, false
	}
	first := today.Year()
	for cal.Covers(first - 1) {
		first--
	}
	from = windowStart
	if runStart := time.Date(first, time.January, 1, 0, 0, 0, 0, time.UTC); runStart.After(from) {
		from = runStart
	}
	to = windowEnd
	if through.Before(to) {
		to = through
	}
	return from, to, cal.HolidaysBetween(from, to), true
}

type Worker struct {
	store  Loader
	client Client
	now    func() time.Time
	log    *slog.Logger
}

func NewWorker(store Loader, client Client, now func() time.Time, log *slog.Logger) *Worker {
	if store == nil || client == nil || now == nil || log == nil {
		panic("bizcalendarrelay: missing dependency")
	}
	return &Worker{store: store, client: client, now: now, log: log}
}

type pushWorker struct {
	river.WorkerDefaults[PushArgs]
	w *Worker
}

func (p *pushWorker) Work(ctx context.Context, _ *river.Job[PushArgs]) error { return p.w.Push(ctx) }

func (w *Worker) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &pushWorker{w: w})
}

const periodicID = "legacy.bizcalendar_push"

func periodicSchedule() river.PeriodicSchedule { return river.PeriodicInterval(reconcileInterval) }

func periodicArgs() (river.JobArgs, *river.InsertOpts) { return PushArgs{}, nil }

func periodicOpts() *river.PeriodicJobOpts {
	return &river.PeriodicJobOpts{ID: periodicID, RunOnStart: true}
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(periodicSchedule(), periodicArgs, periodicOpts())}
}

type payload struct {
	from, to time.Time
	holidays []time.Time
}

func (p payload) equal(o payload) bool {
	return p.from.Equal(o.from) && p.to.Equal(o.to) && slices.EqualFunc(p.holidays, o.holidays, time.Time.Equal)
}

func (w *Worker) Push(ctx context.Context) error {
	err := w.converge(ctx)
	if err != nil {
		w.log.Error("行事曆推送給 invoice-service 失敗", "error", err)
	}
	return err
}

func (w *Worker) converge(ctx context.Context) error {
	var last *payload
	for round := 0; ; round++ {
		cal, err := w.store.Load(ctx)
		if err != nil {
			return err
		}
		from, to, holidays, ok := Batch(cal, w.now())
		if !ok {
			w.log.Warn("行事曆窗口內沒有已匯入的資料，不推送給 invoice-service", "window_start", from.Format(time.DateOnly))
			return nil
		}
		cur := payload{from, to, holidays}
		if last != nil && last.equal(cur) {
			return nil
		}
		if round == pushRounds {
			return fmt.Errorf("行事曆在 %d 輪推送內沒有穩定", pushRounds)
		}
		if err := w.client.ReplaceBusinessDayMirror(ctx, from, to, holidays); err != nil {
			return err
		}
		w.log.Info("行事曆已推送給 invoice-service", "from", from.Format(time.DateOnly), "to", to.Format(time.DateOnly), "holidays", len(holidays))
		last = &cur
	}
}
