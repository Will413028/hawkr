//go:build integration

package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestIntegration_OutboxPark_KeepsTheRowInTheBacklogAndBringsItBack(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewOutboxRepository(pool)

	rk := fmt.Sprintf("test.park.%d", time.Now().UnixNano())
	ev, err := repo.Insert(ctx, newOutbox(rk))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	const park = time.Hour
	now := time.Now().UTC()
	parked, err := repo.Park(ctx, ev.ID, now.Add(park), "publish hawkr.invoice/…: broker unreachable")
	if err != nil {
		t.Fatalf("Park: %v", err)
	}
	if !parked {
		t.Fatal("Park 回 rows=0：那一列不在 'pending'，本測試的前提就不成立")
	}

	n, err := repo.CountPending(ctx)
	if err != nil {
		t.Fatalf("CountPending: %v", err)
	}
	if n < 1 {
		t.Fatal("停泊之後 CountPending 看不到那一列 —— outbox_pending_rows 歸零、" +
			"outbox_oldest_pending_age_seconds 一併消失，InvoiceOutboxLag 會在卡死那一刻 resolved")
	}
	oldest, err := repo.OldestPendingCreatedAt(ctx)
	if err != nil {
		t.Fatalf("OldestPendingCreatedAt: %v", err)
	}
	if oldest == nil {
		t.Fatal("停泊之後最舊未派送列變成 nil —— 積壓年齡會被寫成 0，告警反向")
	}

	due, err := repo.FetchPending(ctx, now.Add(park-time.Minute), 100)
	if err != nil {
		t.Fatalf("FetchPending: %v", err)
	}
	if containsOutbox(due, ev.ID) {
		t.Fatal("停泊未到期就被撈回來了 —— 那是一條沒有退避的熱迴圈")
	}

	due, err = repo.FetchPending(ctx, now.Add(park+time.Minute), 100)
	if err != nil {
		t.Fatalf("FetchPending: %v", err)
	}
	if !containsOutbox(due, ev.ID) {
		t.Fatal("停泊到期之後那一列沒有回到候選集合 —— 那就是永久旗標，" +
			"broker 修好之後也不會自己排空")
	}

	var lastErr *string
	if err := pool.QueryRow(ctx,
		`SELECT last_error FROM invoice_outbox_events WHERE id=$1`, ev.ID).Scan(&lastErr); err != nil {
		t.Fatalf("read last_error: %v", err)
	}
	if lastErr == nil || !strings.Contains(*lastErr, "broker unreachable") {
		t.Fatalf("last_error = %v —— 耗盡重試那一刻正是維運唯一需要那句話的時候", lastErr)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoice_outbox_events WHERE routing_key=$1`, rk)
	})
}

func TestIntegration_ExporterStrandedQueriesRunAndDiscriminate(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	outboxQ := exporterQuery(t, "invoice_outbox_stranded_rows")
	inboxQ := exporterQuery(t, "invoice_inbox_stranded_rows")

	if !strings.Contains(outboxQ, "invoice_outbox_events") {
		t.Fatalf("invoice_outbox_stranded_rows 的 FROM 不是 invoice_outbox_events：\n%s", outboxQ)
	}
	if !strings.Contains(inboxQ, "invoice_inbox_events") {
		t.Fatalf("invoice_inbox_stranded_rows 的 FROM 不是 invoice_inbox_events：\n%s", inboxQ)
	}

	rk := fmt.Sprintf("test.stranded.%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoice_outbox_events WHERE routing_key=$1`, rk)
	})

	base := countStranded(t, ctx, pool, outboxQ)

	repo := NewOutboxRepository(pool)
	quarantined, err := repo.Insert(ctx, newOutbox(rk))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE invoice_outbox_events SET status='failed' WHERE id=$1`, quarantined.ID); err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	if got := countStranded(t, ctx, pool, outboxQ); got != base+1 {
		t.Fatalf("隔離一列之後 M31 = %.0f，want %.0f。\n"+
			"這一列結構上沒有任何執行者（FetchPending／Claim 都是 status='pending'，"+
			"DeleteDoneBefore 只刪 'done'），M31 是它唯一的能見度。查詢：\n%s", got, base+1, outboxQ)
	}

	longParked, err := repo.Insert(ctx, newOutbox(rk))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE invoice_outbox_events SET created_at = now() - interval '8 days' WHERE id=$1`,
		longParked.ID); err != nil {
		t.Fatalf("age the row: %v", err)
	}
	if got := countStranded(t, ctx, pool, outboxQ); got != base+2 {
		t.Fatalf("再加一列停泊超過 7 天之後 M31 = %.0f，want %.0f。查詢：\n%s", got, base+2, outboxQ)
	}

	fresh, err := repo.Insert(ctx, newOutbox(rk))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	_ = fresh
	if got := countStranded(t, ctx, pool, outboxQ); got != base+2 {
		t.Fatalf("一列剛建立的 pending 被算成 stranded（M31 = %.0f，want %.0f）—— "+
			"指標會恆紅，而恆紅的指標等於沒有指標", got, base+2)
	}

	countStranded(t, ctx, pool, inboxQ)
}

func containsOutbox(rows []domain.OutboxEvent, id int64) bool {
	for _, r := range rows {
		if r.ID == id {
			return true
		}
	}
	return false
}

func countStranded(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string) float64 {
	t.Helper()
	rows, err := pool.Query(ctx, query)
	if err != nil {
		t.Fatalf("exporter 查詢跑不起來（metric 會永久缺席，而 `sum(...) > 0` 對缺席的 "+
			"metric 永遠是 false ⇒ 告警看起來安安靜靜）：%v\n查詢：\n%s", err, query)
	}
	defer rows.Close()
	total := 0.0
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			t.Fatalf("讀 exporter 查詢結果：%v", err)
		}
		if len(vals) == 0 {
			t.Fatalf("exporter 查詢回了零欄的列：\n%s", query)
		}
		cnt, ok := vals[len(vals)-1].(float64)
		if !ok {
			t.Fatalf("最後一欄不是 float8（sql-exporter 的 values 只吃數值）：%T\n查詢：\n%s",
				vals[len(vals)-1], query)
		}
		total += cnt
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate exporter 查詢結果：%v", err)
	}
	return total
}
