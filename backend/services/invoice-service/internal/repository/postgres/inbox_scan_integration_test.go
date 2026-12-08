//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func scanInbox(eventType string, nextAttemptAt time.Time) domain.NewInboxEvent {
	now := time.Now().UTC()
	stamp := fmt.Sprintf("%s-%d", eventType, time.Now().UnixNano())
	return domain.NewInboxEvent{
		EventID:          "evt-" + stamp,
		EventType:        eventType,
		RoutingKey:       eventType,
		Exchange:         "hawkr.order",
		BusinessDedupKey: "biz-" + stamp,
		Payload:          json.RawMessage(`{"orderNo":"O1"}`),
		Status:           "RECEIVED",
		NextAttemptAt:    nextAttemptAt,
		OccurredAt:       now,
		Now:              now,
	}
}

func containsInboxID(evs []domain.InboxEvent, id int64) bool {
	for _, e := range evs {
		if e.ID == id {
			return true
		}
	}
	return false
}

func inboxStatusOf(ctx context.Context, t *testing.T, repo *InboxRepository, id int64) string {
	t.Helper()
	var status string
	if err := repo.pool.QueryRow(ctx, `SELECT status FROM invoice_inbox_events WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatalf("scan status: %v", err)
	}
	return status
}

func TestIntegration_Inbox_ClaimIsALeaseNotAPermanentFlag(t *testing.T) {
	ctx := context.Background()
	repo := NewInboxRepository(testPool(t))

	now := time.Now().UTC()
	id, inserted, err := repo.Insert(ctx, scanInbox("order.paid", now.Add(-time.Minute)))
	if err != nil || !inserted {
		t.Fatalf("Insert: id=%d inserted=%v err=%v", id, inserted, err)
	}

	due, err := repo.FetchDueByType(ctx, "order.paid", now, 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if !containsInboxID(due, id) {
		t.Fatal("已到期的 RECEIVED 列不在候選集合裡")
	}

	lease := 5 * time.Minute
	ok, err := repo.Claim(ctx, id, now.Add(lease), now)
	if err != nil || !ok {
		t.Fatalf("第一次 claim 應成功：ok=%v err=%v", ok, err)
	}

	if ok, err := repo.Claim(ctx, id, now.Add(lease), now); err != nil || ok {
		t.Fatalf("第二次 claim 應失敗（ok=%v err=%v）—— 租約 CAS 沒有生效，"+
			"兩個副本會同時重跑同一列", ok, err)
	}

	due, err = repo.FetchDueByType(ctx, "order.paid", now, 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if containsInboxID(due, id) {
		t.Fatal("claim 之後該列仍在候選集合裡 —— 這不是搶佔，兩個 pod 都會撈到")
	}

	due, err = repo.FetchDueByType(ctx, "order.paid", now.Add(lease+time.Second), 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if !containsInboxID(due, id) {
		t.Fatal("租約到期後該列沒有回到候選集合 —— 這是永久旗標，持有者崩潰即永久卡死")
	}

	if got := inboxStatusOf(ctx, t, repo, id); got != "RECEIVED" {
		t.Fatalf("claim 動了 status（%s）：狀態欄是可觀測資訊不是閘門", got)
	}
}

func TestIntegration_Inbox_ClaimRejectsRowsThatLeftTheCandidateSet(t *testing.T) {
	ctx := context.Background()
	repo := NewInboxRepository(testPool(t))

	now := time.Now().UTC()
	id, _, err := repo.Insert(ctx, scanInbox("order.paid", now.Add(-time.Minute)))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if ok, err := repo.MarkProcessed(ctx, id, now); err != nil || !ok {
		t.Fatalf("MarkProcessed: ok=%v err=%v", ok, err)
	}

	var nextAttemptAt time.Time
	if err := repo.pool.QueryRow(ctx,
		`SELECT next_attempt_at FROM invoice_inbox_events WHERE id=$1`, id).Scan(&nextAttemptAt); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !nextAttemptAt.Before(now) {
		t.Fatalf("MarkProcessed 動了租約欄（next_attempt_at=%v）—— 本測試失去鑑別力", nextAttemptAt)
	}

	if ok, err := repo.Claim(ctx, id, now.Add(5*time.Minute), now); err != nil || ok {
		t.Fatalf("已離開候選集合（PROCESSED）的列仍 claim 成功（ok=%v err=%v）—— "+
			"CAS 少了 status 那一項", ok, err)
	}
}

func TestIntegration_Inbox_FetchDueByTypeFiltersInSQL(t *testing.T) {
	ctx := context.Background()
	repo := NewInboxRepository(testPool(t))

	now := time.Now().UTC()
	paidID, _, err := repo.Insert(ctx, scanInbox("order.paid", now.Add(-time.Minute)))
	if err != nil {
		t.Fatalf("Insert paid: %v", err)
	}
	refundID, _, err := repo.Insert(ctx, scanInbox("order.refund.finalized", now.Add(-time.Minute)))
	if err != nil {
		t.Fatalf("Insert refund: %v", err)
	}

	due, err := repo.FetchDueByType(ctx, "order.paid", now, 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if !containsInboxID(due, paidID) {
		t.Fatal("order.paid 的列不在候選集合裡")
	}
	if containsInboxID(due, refundID) {
		t.Fatal("order.refund.finalized 的列被撈進來了 —— 它的 AdjustmentApplier 仍是 " +
			"Unimplemented，掃它只會空轉燒 attempt 並把 DEFERRED 翻成 FAILED")
	}
}

func TestIntegration_Inbox_UpdateAttemptBacksOffWithoutTouchingStatus(t *testing.T) {
	ctx := context.Background()
	repo := NewInboxRepository(testPool(t))

	now := time.Now().UTC()
	id, _, err := repo.Insert(ctx, scanInbox("order.paid", now.Add(-time.Minute)))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	msg := "order-service unavailable"
	ok, err := repo.UpdateAttempt(ctx, id, 1, now.Add(2*time.Minute), &msg)
	if err != nil || !ok {
		t.Fatalf("UpdateAttempt: ok=%v err=%v", ok, err)
	}

	if got := inboxStatusOf(ctx, t, repo, id); got != "RECEIVED" {
		t.Fatalf("UpdateAttempt 動了 status（%s）—— 第一次失敗就變 FAILED，ADM 工作台會看到"+
			"一批其實還在自動重試的「失敗」", got)
	}

	var attempts int32
	var lastError *string
	if err := repo.pool.QueryRow(ctx,
		`SELECT attempt_count, last_error FROM invoice_inbox_events WHERE id=$1`, id).Scan(&attempts, &lastError); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if attempts != 1 {
		t.Errorf("attempt_count = %d，want 1（絕對值）", attempts)
	}
	if lastError == nil || *lastError != msg {
		t.Errorf("last_error = %v，want %q", lastError, msg)
	}

	if due, err := repo.FetchDueByType(ctx, "order.paid", now, 10); err != nil || containsInboxID(due, id) {
		t.Fatalf("退避期間仍在候選集合裡（err=%v）", err)
	}
	if due, err := repo.FetchDueByType(ctx, "order.paid", now.Add(3*time.Minute), 10); err != nil || !containsInboxID(due, id) {
		t.Fatalf("退避到期後沒有回到候選集合（err=%v）", err)
	}
}

func TestIntegration_Inbox_FailedStaysInCandidateSet(t *testing.T) {
	ctx := context.Background()
	repo := NewInboxRepository(testPool(t))

	now := time.Now().UTC()
	id, _, err := repo.Insert(ctx, scanInbox("order.paid", now.Add(-time.Minute)))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	park := 6 * time.Hour
	if ok, err := repo.MarkFailed(ctx, id, "gave up", now.Add(park)); err != nil || !ok {
		t.Fatalf("MarkFailed: ok=%v err=%v", ok, err)
	}
	if got := inboxStatusOf(ctx, t, repo, id); got != "FAILED" {
		t.Fatalf("status = %s，want FAILED", got)
	}
	if due, err := repo.FetchDueByType(ctx, "order.paid", now, 10); err != nil || containsInboxID(due, id) {
		t.Fatalf("停泊期間仍在候選集合裡（err=%v）", err)
	}
	if due, err := repo.FetchDueByType(ctx, "order.paid", now.Add(park+time.Second), 10); err != nil || !containsInboxID(due, id) {
		t.Fatalf("FAILED 的列在停泊到期後沒有回到候選集合（err=%v）—— 發票是法定義務，"+
			"「永遠不再試」沒有合法終點", err)
	}
}
