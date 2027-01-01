package inbox

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "inbox"

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

const (
	maxAttempts     = 8
	dispatchTimeout = 30 * time.Second
	sweepGrace      = 5 * time.Minute
	sweepInterval   = 15 * time.Minute
	deadAfter       = 7 * 24 * time.Hour
	batch           = 500
)

var providerPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

type Event struct {
	Provider string
	EventID  string

	RouteKey   string
	Payload    []byte
	ReceivedAt time.Time
}

type Handler func(ctx context.Context, e Event) error

type Source struct {
	Provider string

	Retention time.Duration
	Handle    Handler
}

type Deps struct {
	DB     *db.DB
	Jobs   jobs.Enqueuer
	Now    func() time.Time
	Logger *slog.Logger
}

type Inbox struct {
	d       Deps
	mu      sync.RWMutex
	sources map[string]Source
}

func New(d Deps) *Inbox {
	if d.DB == nil || d.Jobs == nil || d.Now == nil || d.Logger == nil {
		panic("inbox: missing dependency")
	}
	return &Inbox{d: d, sources: map[string]Source{}}
}

func (i *Inbox) Register(s Source) {
	if !providerPattern.MatchString(s.Provider) || s.Retention <= 0 || s.Handle == nil {
		panic(fmt.Sprintf("inbox: invalid source %q", s.Provider))
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if _, ok := i.sources[s.Provider]; ok {
		panic(fmt.Sprintf("inbox: provider %q registered twice", s.Provider))
	}
	i.sources[s.Provider] = s
}

func (i *Inbox) source(provider string) (Source, bool) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	s, ok := i.sources[provider]
	return s, ok
}

var ErrUnknownProvider = errors.New("inbox: provider is not registered")

var ErrNoTransaction = errors.New("inbox: Record must run inside a transaction")

const insertEventSQL = `INSERT INTO inbox.events (provider, event_id, route_key, payload, received_at, purge_after)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (provider, event_id) DO NOTHING`

func (i *Inbox) Record(ctx context.Context, e Event) (inserted bool, err error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, ErrNoTransaction
	}
	src, ok := i.source(e.Provider)
	if !ok {
		return false, fmt.Errorf("%w: %s", ErrUnknownProvider, e.Provider)
	}
	now := i.d.Now().UTC()
	tag, err := i.d.DB.Conn(ctx).Exec(ctx, insertEventSQL, e.Provider, e.EventID, e.RouteKey, e.Payload, now, now.Add(src.Retention))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, enqueueDispatch(ctx, i.d.Jobs, e.Provider, e.EventID)
}

const markProcessedSQL = `UPDATE inbox.events SET processed_at = $3, processed_by = $4
WHERE provider = $1 AND event_id = $2 AND processed_at IS NULL AND dead_at IS NULL`

func (i *Inbox) MarkProcessed(ctx context.Context, provider, eventID, by string) error {
	_, err := i.d.DB.Conn(ctx).Exec(ctx, markProcessedSQL, provider, eventID, i.d.Now().UTC(), by)
	return err
}

const markRouteProcessedSQL = `UPDATE inbox.events SET processed_at = $4, processed_by = $5
WHERE provider = $1 AND route_key = $2 AND processed_at IS NULL AND dead_at IS NULL AND received_at <= $3`

func (i *Inbox) MarkRouteProcessed(ctx context.Context, provider, routeKey string, receivedBefore time.Time, by string) (int64, error) {
	tag, err := i.d.DB.Conn(ctx).Exec(ctx, markRouteProcessedSQL, provider, routeKey, receivedBefore, i.d.Now().UTC(), by)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

const routePendingSQL = `SELECT EXISTS (SELECT 1 FROM inbox.events WHERE provider = $1 AND route_key = $2 AND processed_at IS NULL AND dead_at IS NULL)`

func (i *Inbox) RoutePending(ctx context.Context, provider, routeKey string) (bool, error) {
	var pending bool
	err := i.d.DB.Conn(ctx).QueryRow(ctx, routePendingSQL, provider, routeKey).Scan(&pending)
	return pending, err
}

const staleRoutesSQL = `SELECT DISTINCT route_key FROM inbox.events
WHERE provider = $1 AND processed_at IS NULL AND dead_at IS NULL AND received_at < $2 AND route_key > $3
ORDER BY route_key
LIMIT $4`

func (i *Inbox) StaleRoutes(ctx context.Context, provider string, receivedBefore time.Time, after string, limit int) ([]string, error) {
	rows, err := i.d.DB.Conn(ctx).Query(ctx, staleRoutesSQL, provider, receivedBefore, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

const loadEventSQL = `SELECT route_key, payload, received_at, processed_at IS NOT NULL OR dead_at IS NOT NULL FROM inbox.events WHERE provider = $1 AND event_id = $2`

const markDispatchedSQL = `UPDATE inbox.events SET dispatched_at = $3 WHERE provider = $1 AND event_id = $2`

func (i *Inbox) Dispatch(ctx context.Context, provider, eventID string) error {
	src, ok := i.source(provider)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownProvider, provider)
	}
	return i.d.DB.InTx(ctx, func(ctx context.Context) error {
		conn := i.d.DB.Conn(ctx)
		e := Event{Provider: provider, EventID: eventID}
		var processed bool
		err := conn.QueryRow(ctx, loadEventSQL, provider, eventID).Scan(&e.RouteKey, &e.Payload, &e.ReceivedAt, &processed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if processed {
			return nil
		}
		if err := src.Handle(ctx, e); err != nil {
			return err
		}
		_, err = conn.Exec(ctx, markDispatchedSQL, provider, eventID, i.d.Now().UTC())
		return err
	})
}

const undispatchedSQL = `SELECT provider, event_id FROM inbox.events
WHERE processed_at IS NULL AND dead_at IS NULL AND dispatched_at IS NULL AND received_at < $1 AND (provider, event_id) > ($2, $3)
ORDER BY provider, event_id
LIMIT $4`

func (i *Inbox) Sweep(ctx context.Context) (int, error) {
	before := i.d.Now().UTC().Add(-sweepGrace)
	afterProvider, afterID := "", ""
	n := 0
	for {
		rows, err := i.d.DB.Conn(ctx).Query(ctx, undispatchedSQL, before, afterProvider, afterID, batch)
		if err != nil {
			return n, err
		}
		type key struct{ provider, eventID string }
		keys, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (key, error) {
			var k key
			err := r.Scan(&k.provider, &k.eventID)
			return k, err
		})
		if err != nil {
			return n, err
		}
		err = i.d.DB.InTx(ctx, func(ctx context.Context) error {
			for _, k := range keys {
				if err := enqueueDispatch(ctx, i.d.Jobs, k.provider, k.eventID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return n, err
		}
		n += len(keys)
		if len(keys) < batch {
			return n, nil
		}
		afterProvider, afterID = keys[len(keys)-1].provider, keys[len(keys)-1].eventID
	}
}

const purgeSQL = `DELETE FROM inbox.events WHERE ctid IN (
    SELECT ctid FROM inbox.events WHERE (processed_at IS NOT NULL OR dead_at IS NOT NULL) AND purge_after <= $1 LIMIT $2
)`

func (i *Inbox) Purge(ctx context.Context) (int64, error) {
	now := i.d.Now().UTC()
	var total int64
	for {
		tag, err := i.d.DB.Conn(ctx).Exec(ctx, purgeSQL, now, batch)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < batch {
			return total, nil
		}
	}
}

const buryDeadSQL = `UPDATE inbox.events SET dead_at = $2,
    dead_reason = CASE WHEN dispatched_at IS NULL THEN 'undispatched' ELSE 'unprocessed' END
WHERE ctid IN (
    SELECT ctid FROM inbox.events WHERE processed_at IS NULL AND dead_at IS NULL AND received_at < $1 LIMIT $3
)
RETURNING provider`

func (i *Inbox) Bury(ctx context.Context) (map[string]int, error) {
	now := i.d.Now().UTC()
	out := map[string]int{}
	for {
		rows, err := i.d.DB.Conn(ctx).Query(ctx, buryDeadSQL, now.Add(-deadAfter), now, batch)
		if err != nil {
			return out, err
		}
		providers, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return out, err
		}
		for _, p := range providers {
			out[p]++
		}
		if len(providers) < batch {
			return out, nil
		}
	}
}

type DeadEvent struct {
	Provider   string
	EventID    string
	RouteKey   string
	Reason     string
	ReceivedAt time.Time
	DeadAt     time.Time
}

const deadSQL = `SELECT provider, event_id, route_key, dead_reason, received_at, dead_at FROM inbox.events
WHERE provider = $1 AND dead_at IS NOT NULL ORDER BY dead_at DESC, event_id LIMIT $2`

func (i *Inbox) Dead(ctx context.Context, provider string, limit int) ([]DeadEvent, error) {
	rows, err := i.d.DB.Conn(ctx).Query(ctx, deadSQL, provider, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeadEvent, error) {
		var d DeadEvent
		err := r.Scan(&d.Provider, &d.EventID, &d.RouteKey, &d.Reason, &d.ReceivedAt, &d.DeadAt)
		return d, err
	})
}

type DispatchArgs struct {
	Provider string `json:"provider" river:"unique"`
	EventID  string `json:"event_id" river:"unique"`
}

func (DispatchArgs) Kind() string { return "inbox.dispatch" }

func (DispatchArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(maxAttempts)
}

func enqueueDispatch(ctx context.Context, jc jobs.Enqueuer, provider, eventID string) error {
	args := DispatchArgs{Provider: provider, EventID: eventID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "inbox.sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(10 * time.Minute)
}

type dispatchWorker struct {
	river.WorkerDefaults[DispatchArgs]
	inbox *Inbox
}

func (w *dispatchWorker) Work(ctx context.Context, job *river.Job[DispatchArgs]) error {
	err := w.inbox.Dispatch(ctx, job.Args.Provider, job.Args.EventID)
	if errors.Is(err, ErrUnknownProvider) {
		return river.JobCancel(err)
	}
	return err
}

func (w *dispatchWorker) Timeout(*river.Job[DispatchArgs]) time.Duration { return dispatchTimeout }

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	inbox *Inbox
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	dead, err := w.inbox.Bury(ctx)
	for p, n := range dead {
		w.inbox.d.Logger.ErrorContext(ctx, "inbox.events_dead_lettered", "provider", p, "event_count", n)
	}
	if err != nil {
		return err
	}
	n, err := w.inbox.Sweep(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		w.inbox.d.Logger.WarnContext(ctx, "inbox.events_redispatched", "event_count", n)
	}
	_, err = w.inbox.Purge(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 5 * time.Minute }

func (i *Inbox) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &dispatchWorker{inbox: i})
	river.AddWorker(workers, &sweepWorker{inbox: i})
}

func (i *Inbox) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(sweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "inbox.sweep", RunOnStart: true},
	)}
}
