package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/logging"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const Schema = "river"

type Enqueuer interface {
	Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error
}

type ReportingEnqueuer interface {
	Enqueuer
	EnqueueReport(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (inserted bool, err error)
}

const RescueStuckJobsAfter = 3 * time.Minute

const softStopTimeout = 30 * time.Second

type Client struct {
	river   *river.Client[pgx.Tx]
	discard bool
}

var errDiscardClient = errors.New("jobs：這個 client 不排工作")

func NewDiscard() *Client { return &Client{discard: true} }

const libraryEvent = "river.message"

func libraryLogger(log *slog.Logger) *slog.Logger {
	return logging.Library(log, libraryEvent, slog.LevelWarn)
}

func NewInsertOnly(d *db.DB, log *slog.Logger) (*Client, error) {
	required.Deps("jobs.NewInsertOnly", map[string]bool{"Logger": log == nil})
	c, err := river.NewClient(riverpgxv5.New(d.Pool()), &river.Config{Schema: Schema, Logger: libraryLogger(log)})
	if err != nil {
		return nil, fmt.Errorf("jobs：建立 client：%w", err)
	}
	return &Client{river: c}, nil
}

func NewWorker(d *db.DB, workers *river.Workers, queues map[string]int, periodic []*river.PeriodicJob, log *slog.Logger) (*Client, error) {
	required.Deps("jobs.NewWorker", map[string]bool{"Logger": log == nil})
	c, err := river.NewClient(riverpgxv5.New(d.Pool()), workerConfig(workers, queues, periodic, log))
	if err != nil {
		return nil, fmt.Errorf("jobs：建立 worker client：%w", err)
	}
	return &Client{river: c}, nil
}

func workerConfig(workers *river.Workers, queues map[string]int, periodic []*river.PeriodicJob, log *slog.Logger) *river.Config {
	qc := make(map[string]river.QueueConfig, len(queues))
	for name, n := range queues {
		qc[name] = river.QueueConfig{MaxWorkers: n}
	}
	return &river.Config{
		Schema:       Schema,
		Queues:       qc,
		Workers:      workers,
		PeriodicJobs: periodic,
		ErrorHandler: discardHandler{log: log},
		Middleware:   []rivertype.Middleware{&jobLogging{log: log}},
		Logger:       libraryLogger(log),

		RescueStuckJobsAfter: RescueStuckJobsAfter,
	}
}

func (c *Client) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	_, err := c.EnqueueReport(ctx, args, opts)
	return err
}

func (c *Client) EnqueueReport(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (bool, error) {
	if c.discard {
		return false, nil
	}
	var res *rivertype.JobInsertResult
	var err error
	if tx, ok := db.TxFrom(ctx); ok {
		res, err = c.river.InsertTx(ctx, tx, args, opts)
	} else {
		res, err = c.river.Insert(ctx, args, opts)
	}
	if err != nil {
		return false, fmt.Errorf("jobs：排入 %s：%w", args.Kind(), err)
	}
	return !res.UniqueSkippedAsDuplicate, nil
}

func (c *Client) EnqueueJob(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (int64, error) {
	if c.discard {
		return 0, errDiscardClient
	}
	var res *rivertype.JobInsertResult
	var err error
	if tx, ok := db.TxFrom(ctx); ok {
		res, err = c.river.InsertTx(ctx, tx, args, opts)
	} else {
		res, err = c.river.Insert(ctx, args, opts)
	}
	if err != nil {
		return 0, fmt.Errorf("jobs：排入 %s：%w", args.Kind(), err)
	}
	return res.Job.ID, nil
}

func (c *Client) JobState(ctx context.Context, jobID int64) (state rivertype.JobState, found bool, err error) {
	if c.discard {
		return "", false, errDiscardClient
	}
	var row *rivertype.JobRow
	if tx, ok := db.TxFrom(ctx); ok {
		row, err = c.river.JobGetTx(ctx, tx, jobID)
	} else {
		row, err = c.river.JobGet(ctx, jobID)
	}
	if gone := errors.Is(err, river.ErrNotFound); gone {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("jobs：讀 job %d：%w", jobID, err)
	}
	return row.State, true, nil
}

func (c *Client) CancelJob(ctx context.Context, jobID int64) (state rivertype.JobState, found bool, err error) {
	if c.discard {
		return "", false, errDiscardClient
	}
	var row *rivertype.JobRow
	if tx, ok := db.TxFrom(ctx); ok {
		row, err = c.river.JobCancelTx(ctx, tx, jobID)
	} else {
		row, err = c.river.JobCancel(ctx, jobID)
	}
	if errors.Is(err, river.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("jobs：取消 job %d：%w", jobID, err)
	}
	return row.State, true, nil
}

func (c *Client) Run(ctx context.Context) error {
	if c.discard {
		return errDiscardClient
	}
	if err := c.river.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("jobs：啟動：%w", err)
	}
	<-ctx.Done()

	stopCtx, cancel := context.WithTimeout(context.Background(), softStopTimeout)
	defer cancel()
	if err := c.river.Stop(stopCtx); err == nil {
		return nil
	}
	hardCtx, cancelHard := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelHard()
	if err := c.river.StopAndCancel(hardCtx); err != nil {
		return fmt.Errorf("jobs：停止：%w", err)
	}
	return nil
}

func Migrate(ctx context.Context, d *db.DB) error {
	if _, err := d.Pool().Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{Schema}.Sanitize()); err != nil {
		return fmt.Errorf("jobs：建立 schema：%w", err)
	}
	m, err := rivermigrate.New(riverpgxv5.New(d.Pool()), &rivermigrate.Config{Schema: Schema})
	if err != nil {
		return fmt.Errorf("jobs：建立 migrator：%w", err)
	}
	if _, err := m.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("jobs：套用 migration：%w", err)
	}
	return nil
}
