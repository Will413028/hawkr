//go:build integration

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func openWith(t *testing.T, cfg db.Config) *db.DB {
	t.Helper()
	cfg.MaxConns, cfg.ConnectRetryBudget = 4, 10*time.Second
	d, err := db.Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func settings(t *testing.T, d *db.DB) (lock, statement string) {
	t.Helper()
	if err := d.Pool().QueryRow(context.Background(), "SELECT current_setting('lock_timeout'), current_setting('statement_timeout')").Scan(&lock, &statement); err != nil {
		t.Fatal(err)
	}
	return lock, statement
}

func TestOpenAppliesTheConfiguredTimeoutsToEveryConnection(t *testing.T) {
	t.Parallel()
	url := pg.NewURL(t)
	if lock, statement := settings(t, openWith(t, db.Config{URL: url, LockTimeout: 5 * time.Second, StatementTimeout: 60 * time.Second})); lock != "5s" || statement != "1min" {
		t.Fatalf("lock_timeout = %q、statement_timeout = %q，預期 5s、1min", lock, statement)
	}
	if lock, statement := settings(t, openWith(t, db.Config{URL: url})); lock != "0" || statement != "0" {
		t.Fatalf("沒設定時 lock_timeout = %q、statement_timeout = %q，預期都是 0", lock, statement)
	}
}

func TestWaitingForAHeldLockEndsWithALockTimeout(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d := openWith(t, db.Config{URL: pg.NewURL(t), LockTimeout: 200 * time.Millisecond})
	if _, err := d.Conn(ctx).Exec(ctx, "CREATE TABLE held (id int PRIMARY KEY, n int NOT NULL); INSERT INTO held VALUES (1, 0)"); err != nil {
		t.Fatal(err)
	}
	holder, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := holder.Exec(ctx, "UPDATE held SET n = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}

	runs := 0
	err = d.InTx(ctx, func(ctx context.Context) error {
		runs++
		_, err := d.Conn(ctx).Exec(ctx, "UPDATE held SET n = 2 WHERE id = 1")
		return err
	})

	if !db.IsTimeLimit(err) || runs != 1 {
		t.Fatalf("err = %v、執行 %d 次，預期等鎖逾時而且只執行 1 次", err, runs)
	}
}

func TestATransactionCanWaitLongerForLocksThanItsConnection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := openWith(t, db.Config{URL: pg.NewURL(t), LockTimeout: 5 * time.Second})
	inside := func(ctx context.Context) (got string) {
		if err := d.InTx(ctx, func(ctx context.Context) error {
			return d.Conn(ctx).QueryRow(ctx, "SELECT current_setting('lock_timeout')").Scan(&got)
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := inside(db.WithLockWait(ctx, 15*time.Second)); got != "15s" {
		t.Fatalf("lock_timeout = %q，預期交易自己的 15s", got)
	}
	if got := inside(ctx); got != "5s" {
		t.Fatalf("下一個交易的 lock_timeout = %q，預期回到連線的 5s", got)
	}
}
