package testdb

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const waitLimit = 30 * time.Second

func WaitsBehind(t *testing.T, d *db.DB, first, second func(context.Context) error) (waited bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	pids, commit, held := make(chan int32, 1), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- d.InTx(ctx, func(ctx context.Context) error {
			if err := first(ctx); err != nil {
				return err
			}
			var pid int32
			if err := d.Conn(ctx).QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			select {
			case pids <- pid:
			default:
			}
			select {
			case <-commit:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	var pid int32
	select {
	case pid = <-pids:
	case err := <-held:
		t.Fatalf("先開的 transaction 失敗：%v", err)
	}
	done := make(chan error, 1)
	go func() { done <- second(ctx) }()
	finished := false
	var secondErr error
	for !waited && !finished {
		if err := d.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))", pid).Scan(&waited); err != nil {
			close(commit)
			t.Fatalf("查等鎖狀態：%v", err)
		}
		select {
		case secondErr = <-done:
			finished = true
		default:
		}
	}
	close(commit)
	if err := <-held; err != nil {
		t.Fatalf("先開的 transaction：%v", err)
	}
	if !finished {
		secondErr = <-done
	}
	if secondErr != nil {
		t.Fatalf("後到的工作：%v", secondErr)
	}
	return waited
}
