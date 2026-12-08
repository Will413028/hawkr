//go:build integration

package mq

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/database"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres"
)

func mqTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	db, _ := pg.Clone(ctx, t)
	pool, err := pgxpool.New(ctx, db.DSN)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func countInboxByType(ctx context.Context, t *testing.T, pool *pgxpool.Pool, eventType string) (total, nonTerminal int) {
	t.Helper()
	if err := pool.QueryRow(ctx,
		`SELECT count(*), count(*) FILTER (WHERE status IN ('RECEIVED','DEFERRED','FAILED'))
		   FROM invoice_inbox_events WHERE event_type = $1`, eventType).
		Scan(&total, &nonTerminal); err != nil {
		t.Fatalf("count inbox: %v", err)
	}
	return total, nonTerminal
}

type explodingCancelled struct {
	domain.CancelledOrderRepository
	boom bool
}

func (e *explodingCancelled) Insert(ctx context.Context, in domain.CancelledOrder) (bool, error) {
	if e.boom {
		return false, errors.New("integration: simulated downstream failure")
	}
	return e.CancelledOrderRepository.Insert(ctx, in)
}

func TestIntegration_OrderCancelledLeavesNoNonTerminalInboxRow(t *testing.T) {
	ctx := context.Background()
	pool := mqTestPool(t)
	tx := database.NewTxManager(pool)
	inbox := postgres.NewInboxRepository(pool)
	real := postgres.NewCancelledOrderRepository(pool)
	cancelled := &explodingCancelled{CancelledOrderRepository: real}

	c := NewOrderCancelledConsumer(tx, inbox, cancelled, nil)
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)
	body := producerShapedCancelledBody(t, map[string]any{"order_no": orderNo})
	evType := string(pkgmq.EventTypeOrderCancelled)

	cancelled.boom = true
	if err := c.Handle(ctx, pkgmq.RoutingKeyOrderCancelled, body); err == nil {
		t.Fatal("下游失敗時 handler 必須回 error（→ retry → DLQ）")
	}
	total, nonTerminal := countInboxByType(ctx, t, pool, evType)
	if total != 0 {
		t.Fatalf("rollback 之後 invoice_inbox_events 仍有 %d 列 ORDER_CANCELLED —— "+
			"去重鍵留下了，重投會被自己擋掉，訊息永遠進不了 DLQ", total)
	}
	if nonTerminal != 0 {
		t.Fatalf("留下 %d 列非終態 ORDER_CANCELLED —— 沒有任何執行者會處理它"+
			"（INV.dl 只掃 ORDER_PAID），它會在 7 天後才觸發 InvoiceInboxStranded", nonTerminal)
	}

	if err := c.Handle(ctx, pkgmq.RoutingKeyOrderCancelled, body); err == nil {
		t.Fatal("重投時下游仍然失敗，handler 卻回 nil —— 它被自己上一次留下的去重鍵擋掉了")
	}

	cancelled.boom = false
	if err := c.Handle(ctx, pkgmq.RoutingKeyOrderCancelled, body); err != nil {
		t.Fatalf("下游恢復後重投應該成功：%v", err)
	}
	total, nonTerminal = countInboxByType(ctx, t, pool, evType)
	if total != 1 {
		t.Fatalf("inbox 有 %d 列，want 1", total)
	}
	if nonTerminal != 0 {
		t.Fatalf("成功之後仍有 %d 列非終態 —— MarkProcessed 沒有在同一個交易內生效", nonTerminal)
	}

	got, err := real.IsCancelledForBuyer(ctx, orderNo, 2623900520)
	if err != nil {
		t.Fatalf("IsCancelledForBuyer: %v", err)
	}
	if !got {
		t.Fatal("業務列沒有落庫 —— 買家仍會看到「付款完成後會立即開立發票」")
	}

	if err := c.Handle(ctx, pkgmq.RoutingKeyOrderCancelled, body); err != nil {
		t.Fatalf("重複投遞應該被去重並 ACK：%v", err)
	}
	total, _ = countInboxByType(ctx, t, pool, evType)
	if total != 1 {
		t.Fatalf("重複投遞後 inbox 有 %d 列，want 1", total)
	}
}

func TestIntegration_OrderCancelledMarksProcessedInSameTx(t *testing.T) {
	ctx := context.Background()
	pool := mqTestPool(t)
	c := NewOrderCancelledConsumer(
		database.NewTxManager(pool),
		postgres.NewInboxRepository(pool),
		postgres.NewCancelledOrderRepository(pool),
		nil,
	)
	orderNo := fmt.Sprintf("O%d", time.Now().UnixNano()%1_000_000_000)
	body := producerShapedCancelledBody(t, map[string]any{"order_no": orderNo})

	if err := c.Handle(ctx, pkgmq.RoutingKeyOrderCancelled, body); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	var status string
	var processedAt *time.Time
	var aggregateRef *string
	if err := pool.QueryRow(ctx,
		`SELECT status, processed_at, aggregate_ref FROM invoice_inbox_events
		  WHERE event_type = $1 AND aggregate_ref = $2`,
		string(pkgmq.EventTypeOrderCancelled), orderNo).
		Scan(&status, &processedAt, &aggregateRef); err != nil {
		t.Fatalf("回查 inbox：%v", err)
	}
	if status != "PROCESSED" {
		t.Errorf("status = %q, want PROCESSED", status)
	}
	if processedAt == nil {
		t.Error("processed_at 是 NULL —— MarkProcessed 沒有真的跑")
	}
	if aggregateRef == nil || *aggregateRef != orderNo {
		t.Errorf("aggregate_ref = %v, want %q（ADM 靠它反查）", aggregateRef, orderNo)
	}
}
