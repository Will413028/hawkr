package testdb

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func BetweenAttempts(t *testing.T, d *db.DB, table, sqlstate string, between func()) {
	t.Helper()
	failed := FailFirstCommit(t, d, table, sqlstate)
	cfg := d.Pool().Config()
	tracer := &betweenTracer{next: cfg.ConnConfig.Tracer, failed: failed, between: between}
	hooked, err := db.Open(context.Background(), db.Config{URL: cfg.ConnString(), MaxConns: cfg.MaxConns, ConnectRetryBudget: 10 * time.Second, Tracer: tracer})
	if err != nil {
		t.Fatalf("testdb：開重跑攔截用的連線池：%v", err)
	}
	original := *d
	*d = *hooked
	t.Cleanup(func() {
		hooked.Close()
		*d = original
		if !tracer.ran.Load() {
			t.Errorf("testdb：%s 提交失敗後沒有重跑，兩次之間的函式沒有執行", table)
		}
	})
}

type betweenTracer struct {
	next    pgx.QueryTracer
	failed  func() bool
	between func()
	ran     atomic.Bool
}

func (b *betweenTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if data.SQL == "begin" && !b.ran.Load() && b.failed() && b.ran.CompareAndSwap(false, true) {
		b.between()
	}
	if b.next != nil {
		return b.next.TraceQueryStart(ctx, conn, data)
	}
	return ctx
}

func (b *betweenTracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	if b.next != nil {
		b.next.TraceQueryEnd(ctx, conn, data)
	}
}

func (b *betweenTracer) TraceBatchStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	if next, ok := b.next.(pgx.BatchTracer); ok {
		return next.TraceBatchStart(ctx, conn, data)
	}
	return ctx
}

func (b *betweenTracer) TraceBatchQuery(ctx context.Context, conn *pgx.Conn, data pgx.TraceBatchQueryData) {
	if next, ok := b.next.(pgx.BatchTracer); ok {
		next.TraceBatchQuery(ctx, conn, data)
	}
}

func (b *betweenTracer) TraceBatchEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceBatchEndData) {
	if next, ok := b.next.(pgx.BatchTracer); ok {
		next.TraceBatchEnd(ctx, conn, data)
	}
}
