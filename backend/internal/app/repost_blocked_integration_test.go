//go:build integration

package app

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func screenWhileStoreIsHeld(t *testing.T, d *db.DB, job *moderation.Repost, args moderation.RepostArgs, storeID ids.StoreID, meanwhile func()) {
	t.Helper()
	ctx := context.Background()
	holder, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	var pid int
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid() FROM seller.stores WHERE store_id = $1 FOR NO KEY UPDATE`, storeID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- job.Screen(context.Background(), args) }()
	for {
		var blocked bool
		if err := d.Pool().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("比對工作沒有等店家鎖就結束：%v", err)
		default:
		}
	}
	meanwhile()
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func repostJobs(t *testing.T, d *db.DB, contentID any, after int64) (jobs []moderation.RepostArgs, last int64) {
	t.Helper()
	rows, err := d.Pool().Query(context.Background(), `SELECT id, args FROM river.river_job WHERE kind = 'moderation.screen_content' AND args->>'content_id' = $1::text AND id > $2 ORDER BY id`, contentID, after)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	last = after
	for rows.Next() {
		var args moderation.RepostArgs
		if err := rows.Scan(&last, &args); err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, args)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return jobs, last
}
