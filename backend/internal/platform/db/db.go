package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	CopyFrom(ctx context.Context, table pgx.Identifier, columns []string, src pgx.CopyFromSource) (int64, error)
}

type Config struct {
	URL      string
	MaxConns int32

	ConnectRetryBudget time.Duration

	LockTimeout      time.Duration
	StatementTimeout time.Duration

	Tracer pgx.QueryTracer
}

type DB struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, cfg Config) (*DB, error) {
	pc, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("db：解析連線字串：%w", err)
	}
	if cfg.MaxConns > 0 {
		pc.MaxConns = cfg.MaxConns
	}
	for name, limit := range map[string]time.Duration{"lock_timeout": cfg.LockTimeout, "statement_timeout": cfg.StatementTimeout} {
		if limit > 0 {
			pc.ConnConfig.RuntimeParams[name] = strconv.FormatInt(limit.Milliseconds(), 10)
		}
	}
	if cfg.Tracer != nil {
		pc.ConnConfig.Tracer = cfg.Tracer
	}
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("db：建立連線池：%w", err)
	}
	if err := pingWithRetry(ctx, pool, cfg.ConnectRetryBudget); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool}, nil
}

func pingWithRetry(ctx context.Context, pool *pgxpool.Pool, budget time.Duration) error {
	deadline := time.Now().Add(budget)
	wait := 200 * time.Millisecond
	for {
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := pool.Ping(pingCtx)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().Add(wait).After(deadline) {
			return fmt.Errorf("db：%s 內無法連線：%w", budget, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 5*time.Second)
	}
}

func (d *DB) Close() { d.pool.Close() }

func (d *DB) Pool() *pgxpool.Pool { return d.pool }

func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

type txKey struct{}

type lockWaitKey struct{}

type commitKey struct{}

type commitHooks struct {
	fns []func(context.Context) error
}

var ErrBeforeCommitWithoutTx = errors.New("db：BeforeCommit 必須在 InTx 開的 transaction 內呼叫")

func BeforeCommit(ctx context.Context, fn func(ctx context.Context) error) error {
	hooks, ok := ctx.Value(commitKey{}).(*commitHooks)
	if _, inTx := TxFrom(ctx); !inTx || !ok {
		return ErrBeforeCommitWithoutTx
	}
	hooks.fns = append(hooks.fns, fn)
	return nil
}

func WithLockWait(ctx context.Context, limit time.Duration) context.Context {
	return context.WithValue(ctx, lockWaitKey{}, limit)
}

func LockWaitFrom(ctx context.Context) (time.Duration, bool) {
	limit, ok := ctx.Value(lockWaitKey{}).(time.Duration)
	return limit, ok
}

func TxFrom(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}

func (d *DB) Conn(ctx context.Context) DBTX {
	if tx, ok := TxFrom(ctx); ok {
		return tx
	}
	return d.pool
}

const (
	maxTxAttempts = 3
	txRetryDelay  = 10 * time.Millisecond
)

func (d *DB) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := TxFrom(ctx); ok {
		return fn(ctx)
	}
	return retryTx(ctx, func() error { return d.runTx(ctx, fn) })
}

func retryTx(ctx context.Context, run func() error) error {
	for attempt := 1; ; attempt++ {
		err := run()
		if attempt == maxTxAttempts || !isRetryableTxError(err) {
			return err
		}
		ceiling := txRetryDelay << (attempt - 1)
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(ceiling/2 + rand.N(ceiling/2)): //nolint:gosec
		}
	}
}

func IsTimeLimit(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "55P03" || pg.Code == "57014" || pg.Code == "25P04")
}

func isRetryableTxError(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "40P01" || pg.Code == "40001")
}

func (d *DB) runTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("db：開始 transaction：%w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
			panic(p)
		}
		if err != nil {
			if rbErr := tx.Rollback(context.WithoutCancel(ctx)); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("db：rollback：%w", rbErr))
			}
		}
	}()
	if limit, ok := LockWaitFrom(ctx); ok {
		if _, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)", strconv.FormatInt(limit.Milliseconds(), 10)); err != nil {
			return fmt.Errorf("db：設定等鎖上限：%w", err)
		}
	}
	hooks := &commitHooks{}
	txCtx := context.WithValue(context.WithValue(ctx, txKey{}, tx), commitKey{}, hooks)
	if err := fn(txCtx); err != nil {
		return err
	}
	for i := 0; i < len(hooks.fns); i++ {
		if err := hooks.fns[i](txCtx); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("db：commit：%w", err)
	}
	return nil
}

var ErrSnapshotInTx = errors.New("db：讀取快照不能開在 transaction 內")

func (d *DB) InReadSnapshot(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if _, ok := TxFrom(ctx); ok {
		return ErrSnapshotInTx
	}
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("db：開始讀取快照：%w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
			panic(p)
		}
		if err != nil {
			if rbErr := tx.Rollback(context.WithoutCancel(ctx)); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("db：rollback：%w", rbErr))
			}
		}
	}()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("db：commit：%w", err)
	}
	return nil
}

var ErrSavepointWithoutTx = errors.New("db：savepoint 必須開在 transaction 內")

func (d *DB) InSavepoint(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	outer, ok := TxFrom(ctx)
	if !ok {
		return ErrSavepointWithoutTx
	}
	sp, err := outer.Begin(ctx)
	if err != nil {
		return fmt.Errorf("db：開始 savepoint：%w", err)
	}
	hooks, _ := ctx.Value(commitKey{}).(*commitHooks)
	registered := 0
	if hooks != nil {
		registered = len(hooks.fns)
	}
	defer func() {
		if err != nil && hooks != nil {
			hooks.fns = hooks.fns[:registered]
		}
	}()
	defer func() {
		if p := recover(); p != nil {
			_ = sp.Rollback(context.WithoutCancel(ctx))
			panic(p)
		}
		if err != nil {
			if rbErr := sp.Rollback(context.WithoutCancel(ctx)); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("db：rollback savepoint：%w", rbErr))
			}
		}
	}()
	if err := fn(context.WithValue(ctx, txKey{}, sp)); err != nil {
		return err
	}
	if err = sp.Commit(ctx); err != nil {
		return fmt.Errorf("db：release savepoint：%w", err)
	}
	return nil
}

func WithoutTx(ctx context.Context) context.Context {
	return context.WithValue(ctx, txKey{}, nil)
}

func ViolatesUniqueOn(err error, table string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.TableName == table
}

func (Config) LogValue() slog.Value { return slog.StringValue("***") }
