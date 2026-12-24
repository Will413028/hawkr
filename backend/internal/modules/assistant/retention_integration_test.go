//go:build integration

package assistant

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"google.golang.org/adk/v2/session"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

var retentionNow = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

const chatDays = 90

type closedBuyers struct{ closed int64 }

func (c closedBuyers) LockNotClosed(_ context.Context, id int64) error {
	if id == c.closed {
		return apperr.NotFound("買家已關閉")
	}
	return nil
}

func retentionWorld(t *testing.T) (*db.DB, *Module, *Retention) {
	t.Helper()
	d := newDB(t)
	now := func() time.Time { return retentionNow }
	m := New(Deps{DB: d, LLM: stubLLM{}, Orders: stubOrders{}, Buyers: closedBuyers{closed: 99}, Now: now})
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	return d, m, NewRetention(RetentionDeps{DB: d, Now: now, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

func insertSession(t *testing.T, d *db.DB, buyerID int64, id string, created, updated time.Time) {
	t.Helper()
	ctx := context.Background()
	userID := strconv.FormatInt(buyerID, 10)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO assistant.sessions (app_name, user_id, id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)`, app, userID, id, created, updated); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO assistant.events (app_name, user_id, session_id, id, timestamp, event) VALUES ($1, $2, $3, 'e1', $4, '{}')`, app, userID, id, updated); err != nil {
		t.Fatal(err)
	}
}

func countRows(t *testing.T, d *db.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM "+sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBuyerDeletedRemovesOnlyThatBuyersChats(t *testing.T) {
	d, _, r := retentionWorld(t)
	ctx := context.Background()
	for _, buyerID := range []int64{7, 8} {
		insertSession(t, d, buyerID, "s", retentionNow, retentionNow)
		if _, err := d.Pool().Exec(ctx, `INSERT INTO assistant.user_states (app_name, user_id, state, updated_at) VALUES ($1, $2, '{"note":"x"}', $3)`, app, strconv.FormatInt(buyerID, 10), retentionNow); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := d.InTx(ctx, func(ctx context.Context) error { return r.OnBuyerDeleted(ctx, BuyerDeleted{BuyerID: 7}) }); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"sessions", "events", "user_states"} {
			if n := countRows(t, d, "assistant."+table+" WHERE user_id = '7'"); n != 0 {
				t.Fatalf("刪除的買家在 %s 還有 %d 列", table, n)
			}
			if n := countRows(t, d, "assistant."+table+" WHERE user_id = '8'"); n != 1 {
				t.Fatalf("別的買家在 %s 有 %d 列，要 1", table, n)
			}
		}
	}
}

func TestChatsExpireNinetyDaysAfterTheLastActivity(t *testing.T) {
	d, m, r := retentionWorld(t)
	ctx := context.Background()
	edge := retentionNow.AddDate(0, 0, -chatDays)
	insertSession(t, d, 7, "due", edge, edge)
	insertSession(t, d, 7, "not-yet", edge.Add(-time.Hour), edge.Add(time.Second))
	insertSession(t, d, 7, "old-but-active", edge.AddDate(-1, 0, 0), retentionNow)
	insertSession(t, d, 7, "resumed", edge.AddDate(-1, 0, 0), edge.Add(-time.Hour))
	got, err := m.sessions.Get(ctx, &session.GetRequest{AppName: app, UserID: "7", SessionID: "resumed", ExcludeEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.sessions.AppendEvent(ctx, got.Session, &session.Event{ID: "e2", Author: "user", InvocationID: "i", Timestamp: retentionNow}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if next, err := r.PurgeExpiredPage(ctx, 0); err != nil || next != nil {
			t.Fatalf("PurgeExpiredPage = %v, %v", next, err)
		}
		for id, want := range map[string]int{"due": 0, "not-yet": 1, "old-but-active": 1, "resumed": 1} {
			if n := countRows(t, d, "assistant.sessions WHERE id = $1", id); n != want {
				t.Errorf("到期清除後對話 %s 有 %d 列，要 %d", id, n, want)
			}
		}
		if n := countRows(t, d, "assistant.events WHERE session_id = 'due'"); n != 0 {
			t.Errorf("到期對話的事件還有 %d 列", n)
		}
	}
}

func TestExpiredChatsAreClearedAcrossPages(t *testing.T) {
	d, _, r := retentionWorld(t)
	old := retentionNow.AddDate(0, 0, -chatDays-1)
	for i := range PurgePageSize + 5 {
		insertSession(t, d, 7, strconv.Itoa(i), old, old)
	}
	pages := 0
	for page := 0; ; pages++ {
		next, err := r.PurgeExpiredPage(context.Background(), page)
		if err != nil {
			t.Fatal(err)
		}
		if next == nil {
			break
		}
		page = *next
	}
	if pages != 1 {
		t.Errorf("翻了 %d 次下一頁，要 1", pages)
	}
	if n := countRows(t, d, "assistant.sessions"); n != 0 {
		t.Fatalf("多頁清除後還剩 %d 段對話", n)
	}
}

func TestNoSessionIsCreatedForAClosedBuyer(t *testing.T) {
	d, m, _ := retentionWorld(t)
	_, err := m.sessions.Create(context.Background(), &session.CreateRequest{AppName: app, UserID: "99"})
	if n := countRows(t, d, "assistant.sessions"); n != 0 || apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家建出 %d 段對話，err = %v", n, err)
	}
}
