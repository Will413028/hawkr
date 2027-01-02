package idempotency

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "idempotency"

const (
	Retention     = 24 * time.Hour
	purgeInterval = time.Hour
	hashSize      = 32
)

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

var (
	ErrInProgress = errors.New("idempotency：同一個 request_id 的請求仍在處理中")
	ErrKeyReused  = errors.New("idempotency：同一個 request_id 帶了不同的請求內容")
)

type Key struct {
	StoreID   ids.StoreID
	Method    string
	RequestID uuid.UUID
}

type ErrorCodec interface {
	Keep(err error) bool
	Encode(err error) ([]byte, error)
	Classify(err error) (kind, reason string)
}

type Result struct {
	Replayed    bool
	Response    []byte
	Error       []byte
	ErrorKind   string
	ErrorReason string
}

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Store struct{ d Deps }

func NewStore(d Deps) *Store {
	if d.DB == nil || d.Now == nil {
		panic("idempotency: missing dependency")
	}
	return &Store{d: d}
}

const lockSQL = `SELECT pg_try_advisory_xact_lock(hashtextextended('idempotency:' || $1::uuid::text || ':' || $2::text || ':' || $3::uuid::text, 0))`

const lookupSQL = `SELECT request_hash, outcome, response, error, error_kind, error_reason FROM idempotency.store_requests
WHERE store_id = $1 AND method = $2 AND request_id = $3 AND expires_at > $4`

const saveSQL = `INSERT INTO idempotency.store_requests (store_id, method, request_id, request_hash, outcome, response, error, error_kind, error_reason, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (store_id, method, request_id) DO UPDATE SET
  request_hash = EXCLUDED.request_hash, outcome = EXCLUDED.outcome, response = EXCLUDED.response, error = EXCLUDED.error,
  error_kind = EXCLUDED.error_kind, error_reason = EXCLUDED.error_reason, created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at
WHERE idempotency.store_requests.expires_at <= EXCLUDED.created_at`

const purgeSQL = `DELETE FROM idempotency.store_requests WHERE expires_at <= $1`

func (k Key) valid() error {
	if k.StoreID.IsZero() || k.Method == "" || len(k.Method) > 255 || k.RequestID == uuid.Nil() {
		return fmt.Errorf("idempotency：鍵不完整：%+v", k)
	}
	return nil
}

func (s *Store) Run(ctx context.Context, key Key, hash []byte, codec ErrorCodec, do func(ctx context.Context) ([]byte, error)) (Result, error) {
	if err := key.valid(); err != nil {
		return Result{}, err
	}
	if len(hash) != hashSize {
		return Result{}, fmt.Errorf("idempotency：請求雜湊長度 %d", len(hash))
	}
	if _, ok := db.TxFrom(ctx); ok {
		return Result{}, errors.New("idempotency：Run 必須是 transaction 的起點")
	}
	var res Result
	var kept error
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		res, kept = Result{}, nil
		conn := s.d.DB.Conn(ctx)
		var locked bool
		if err := conn.QueryRow(ctx, lockSQL, key.StoreID, key.Method, key.RequestID).Scan(&locked); err != nil {
			return err
		}
		if !locked {
			return ErrInProgress
		}
		now := s.d.Now().UTC()
		var storedHash, response, stored []byte
		var outcome string
		var storedKind, storedReason *string
		err := conn.QueryRow(ctx, lookupSQL, key.StoreID, key.Method, key.RequestID, now).Scan(&storedHash, &outcome, &response, &stored, &storedKind, &storedReason)
		switch {
		case err == nil:
			if !bytes.Equal(storedHash, hash) {
				return ErrKeyReused
			}
			res = Result{Replayed: true, Response: response, Error: stored, ErrorKind: deref(storedKind), ErrorReason: deref(storedReason)}
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		var out []byte
		doErr := s.d.DB.InSavepoint(ctx, func(ctx context.Context) error {
			var err error
			out, err = do(ctx)
			return err
		})
		if doErr != nil {
			if !codec.Keep(doErr) {
				return doErr
			}
			encoded, err := codec.Encode(doErr)
			if err != nil {
				return errors.Join(doErr, err)
			}
			kind, reason := codec.Classify(doErr)
			if err := s.save(ctx, key, hash, "ERROR", nil, encoded, &kind, optional(reason), now); err != nil {
				return err
			}
			res, kept = Result{Error: encoded, ErrorKind: kind, ErrorReason: reason}, doErr
			return nil
		}
		if out == nil {
			out = []byte{}
		}
		if err := s.save(ctx, key, hash, "OK", out, nil, nil, nil, now); err != nil {
			return err
		}
		res = Result{Response: out}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return res, kept
}

func (s *Store) save(ctx context.Context, key Key, hash []byte, outcome string, response, stored []byte, kind, reason *string, now time.Time) error {
	tag, err := s.d.DB.Conn(ctx).Exec(ctx, saveSQL, key.StoreID, key.Method, key.RequestID, hash, outcome, response, stored, kind, reason, now, now.Add(Retention))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("idempotency：%+v 已有未到期的紀錄", key)
	}
	return nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *Store) Purge(ctx context.Context) (int64, error) {
	tag, err := s.d.DB.Conn(ctx).Exec(ctx, purgeSQL, s.d.Now().UTC())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return "idempotency.purge" }

func (PurgeArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(30 * time.Minute) }

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	store *Store
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.store.Purge(ctx)
	return err
}

func (w *purgeWorker) Timeout(*river.Job[PurgeArgs]) time.Duration { return 5 * time.Minute }

func (s *Store) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &purgeWorker{store: s})
}

func (s *Store) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(purgeInterval),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{ID: "idempotency.purge", RunOnStart: true},
	)}
}
