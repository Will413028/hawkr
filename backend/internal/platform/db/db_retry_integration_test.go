//go:build integration

package db_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func raise(ctx context.Context, d *db.DB, sqlstate string) error {
	_, err := d.Conn(ctx).Exec(ctx, "DO $$ BEGIN RAISE EXCEPTION USING ERRCODE = '"+sqlstate+"'; END $$")
	return err
}

func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

func TestInTxBothSidesOfADeadlockEventuallyCommit(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d, err := db.Open(ctx, db.Config{URL: pg.NewURL(t), MaxConns: 4, ConnectRetryBudget: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.Conn(ctx).Exec(ctx, "CREATE TABLE counters (id int PRIMARY KEY, n int NOT NULL); INSERT INTO counters VALUES (1, 0), (2, 0)"); err != nil {
		t.Fatal(err)
	}
	firstHeld := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	announce := [2]func(){sync.OnceFunc(func() { close(firstHeld[0]) }), sync.OnceFunc(func() { close(firstHeld[1]) })}
	var runs atomic.Int32
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, order := range [2][2]int{{1, 2}, {2, 1}} {
		wg.Go(func() {
			errs[i] = d.InTx(ctx, func(ctx context.Context) error {
				runs.Add(1)
				if _, err := d.Conn(ctx).Exec(ctx, "UPDATE counters SET n = n + 1 WHERE id = $1", order[0]); err != nil {
					return err
				}
				announce[i]()
				select {
				case <-firstHeld[1-i]:
				case <-ctx.Done():
					return ctx.Err()
				}
				_, err := d.Conn(ctx).Exec(ctx, "UPDATE counters SET n = n + 1 WHERE id = $1", order[1])
				return err
			})
		})
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("兩邊都要提交：%v / %v", errs[0], errs[1])
	}
	if got := runs.Load(); got < 3 {
		t.Fatalf("runs = %d，預期至少有一邊因死結重跑", got)
	}
	var total int
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT sum(n) FROM counters").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 4 {
		t.Fatalf("sum = %d，預期兩邊各寫兩列", total)
	}
}

func TestInTxRerunsTheWholeClosureWhenTheCommitFails(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"40001", "40P01"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			d := setup(t)
			testdb.FailFirstCommit(t, d, "items", state)
			runs := 0
			if err := d.InTx(context.Background(), func(ctx context.Context) error {
				runs++
				return insert(ctx, d, 1)
			}); err != nil {
				t.Fatal(err)
			}
			if runs != 2 || count(t, d) != 1 {
				t.Fatalf("runs = %d, rows = %d", runs, count(t, d))
			}
		})
	}
}

func TestInTxReturnsTheOriginalErrorWhenRetriesAreExhausted(t *testing.T) {
	t.Parallel()
	d := setup(t)
	runs := 0
	err := d.InTx(context.Background(), func(ctx context.Context) error {
		runs++
		if err := insert(ctx, d, 1); err != nil {
			return err
		}
		return raise(ctx, d, "40001")
	})
	if runs != 3 || sqlState(err) != "40001" || count(t, d) != 0 {
		t.Fatalf("runs = %d, err = %v, rows = %d", runs, err, count(t, d))
	}
}

func TestInTxRunsOnceForErrorsThatAreNotRetryable(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]func(context.Context, *db.DB) error{
		"應用錯誤": func(context.Context, *db.DB) error { return errBoom },
		"唯一鍵":  func(ctx context.Context, d *db.DB) error { return insert(ctx, d, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setup(t)
			runs := 0
			err := d.InTx(context.Background(), func(ctx context.Context) error {
				runs++
				if err := insert(ctx, d, 1); err != nil {
					return err
				}
				return fail(ctx, d)
			})
			if err == nil || runs != 1 || count(t, d) != 0 {
				t.Fatalf("runs = %d, err = %v", runs, err)
			}
		})
	}
}

func TestNestedInTxDoesNotRetryOnItsOwn(t *testing.T) {
	t.Parallel()
	d := setup(t)
	outer, inner := 0, 0
	err := d.InTx(context.Background(), func(ctx context.Context) error {
		outer++
		return d.InTx(ctx, func(context.Context) error {
			inner++
			if inner == 1 {
				return &pgconn.PgError{Code: "40001"}
			}
			return nil
		})
	})
	if err != nil || outer != 2 || inner != 2 {
		t.Fatalf("err = %v, outer = %d, inner = %d；預期由最外層重跑整個閉包", err, outer, inner)
	}
}
