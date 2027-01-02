//go:build integration

package assistant

import (
	"context"
	"log/slog"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"
	"google.golang.org/adk/v2/session"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var retentionNow = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

const chatDays = 90

type closedBuyers struct {
	closed map[ids.BuyerID]bool
	after  map[ids.BuyerID]func()
}

func (c closedBuyers) RequireNotClosed(_ context.Context, id ids.BuyerID) error {
	if c.closed[id] {
		return apperr.DeveloperOnly(apperr.KindNotFound, "buyer closed")
	}
	if hook := c.after[id]; hook != nil {
		delete(c.after, id)
		hook()
	}
	return nil
}

type buyerAccounts struct{}

func (buyerAccounts) AccountIDByBuyerID(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
	return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(5000)))), nil
}

type recorder struct{ args []river.JobArgs }

func (r *recorder) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	r.args = append(r.args, args)
	return nil
}

func retentionWorld(t *testing.T) (*db.DB, *Module, *Retention) {
	t.Helper()
	d, m, r, _, _ := retentionWorldWith(t)
	return d, m, r
}

func retentionWorldWith(t *testing.T) (*db.DB, *Module, *Retention, closedBuyers, *recorder) {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "assistant", Dir: Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	now := func() time.Time { return retentionNow }
	closed := closedBuyers{closed: map[ids.BuyerID]bool{idfixture.Buyer(99): true}, after: map[ids.BuyerID]func(){}}
	jobs := &recorder{}
	m := newModule(ports{Logger: slog.New(slog.DiscardHandler), DB: d, LLM: llm.NewFakeModel(llm.NewFake()), Orders: stubOrders{}, Buyers: closed, Now: now})
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	return d, m, newRetention(retentionPorts{Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), DB: d, Jobs: jobs, BuyerAccounts: partyfixture.Each(buyerAccounts{}.AccountIDByBuyerID, nil).Buyers, Now: now, Logger: slog.New(slog.DiscardHandler)}), closed, jobs
}

func holdBuyer(t *testing.T, d *db.DB, buyerID ids.BuyerID) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: d, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := d.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(idfixture.Account(idfixture.Number(idfixture.Offset(buyerID.UUID(), 5000)))), holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := d.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }); err != nil {
			t.Fatal(err)
		}
	}
}

func insertSession(t *testing.T, d *db.DB, buyerID ids.BuyerID, id string, created, updated time.Time) {
	t.Helper()
	ctx := context.Background()
	userID := buyerID.String()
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

func TestErasableBuyersChatsAreQueuedThenRemovedOnlyWhenNotHeld(t *testing.T) {
	d, _, r, _, jobs := retentionWorldWith(t)
	ctx := context.Background()
	for _, buyerID := range []ids.BuyerID{idfixture.Buyer(7), idfixture.Buyer(8)} {
		insertSession(t, d, buyerID, "s", retentionNow, retentionNow)
		if _, err := d.Pool().Exec(ctx, `INSERT INTO assistant.user_states (app_name, user_id, state, updated_at) VALUES ($1, $2, '{"note":"x"}', $3)`, app, buyerID.String(), retentionNow); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.OnBuyerErasable(ctx, BuyerErasable{BuyerID: idfixture.Buyer(7)}); err != nil {
		t.Fatal(err)
	}
	if len(jobs.args) != 1 || jobs.args[0].Kind() != "assistant.purge_buyer" || countRows(t, d, "assistant.sessions") != 2 {
		t.Fatalf("可清除事件只排清除工作：%v", jobs.args)
	}
	release := holdBuyer(t, d, idfixture.Buyer(7))
	if err := r.Erase(ctx, idfixture.Buyer(7)); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sessions", "events", "user_states"} {
		if n := countRows(t, d, "assistant."+table+" WHERE user_id = '"+idfixture.Buyer(7).String()+"'"); n != 1 {
			t.Fatalf("被保留買家在 %s 有 %d 列，要 1", table, n)
		}
	}
	release()
	for range 2 {
		if err := r.Erase(ctx, idfixture.Buyer(7)); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"sessions", "events", "user_states"} {
			if n := countRows(t, d, "assistant."+table+" WHERE user_id = '"+idfixture.Buyer(7).String()+"'"); n != 0 {
				t.Fatalf("解除後 %s 還有 %d 列", table, n)
			}
			if n := countRows(t, d, "assistant."+table+" WHERE user_id = '"+idfixture.Buyer(8).String()+"'"); n != 1 {
				t.Fatalf("別的買家在 %s 有 %d 列，要 1", table, n)
			}
		}
	}
}

func TestEraseSweepQueuesOnlyErasableBuyersWithChatsOrState(t *testing.T) {
	d, _, r, _, jobs := retentionWorldWith(t)
	ctx := context.Background()
	insertSession(t, d, idfixture.Buyer(7), "s", retentionNow, retentionNow)
	insertSession(t, d, idfixture.Buyer(8), "s", retentionNow, retentionNow)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO assistant.user_states (app_name, user_id, state, updated_at) VALUES ($1, $3, '{}', $2)`, app, retentionNow, idfixture.Buyer(9).String()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{7, 9, 10} {
		if _, err := d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
			VALUES ($1, $2, 'CLOSED', 'x', now(), now(), now(), now())`, idfixture.Buyer(id), idfixture.Account(id+5000)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := r.SweepErase(ctx)
	if err != nil || n != 2 || len(jobs.args) != 2 {
		t.Fatalf("SweepErase = %d %v %v", n, err, jobs.args)
	}
}

func TestAClosedBuyersSessionTakesNoMoreEvents(t *testing.T) {
	d, m, _, closed, _ := retentionWorldWith(t)
	ctx := context.Background()
	insertSession(t, d, idfixture.Buyer(7), "s", retentionNow, retentionNow)
	got, err := m.sessions.Get(ctx, &session.GetRequest{AppName: app, UserID: idfixture.Buyer(7).String(), SessionID: "s", ExcludeEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	closed.closed[idfixture.Buyer(7)] = true
	err = m.sessions.AppendEvent(ctx, got.Session, &session.Event{ID: "e2", Author: "user", InvocationID: "i", Timestamp: retentionNow})
	if n := countRows(t, d, "assistant.events"); n != 1 || apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉買家的對話多寫了事件：%d 個，err = %v", n, err)
	}
}

func TestExpiryKeepsHeldBuyersChatsAndStillReachesTheOnesBehindThem(t *testing.T) {
	d, _, r := retentionWorld(t)
	old := retentionNow.AddDate(0, 0, -chatDays-10)
	for i := range PurgePageSize {
		insertSession(t, d, idfixture.Buyer(7), strconv.Itoa(i), old, old)
	}
	insertSession(t, d, idfixture.Buyer(8), "behind", old.Add(time.Hour), old.Add(time.Hour))
	release := holdBuyer(t, d, idfixture.Buyer(7))
	runExpiry := func() {
		var after ExpiredChatCursor
		for range 10 {
			next, err := r.PurgeExpiredPage(context.Background(), after)
			if err != nil {
				t.Fatal(err)
			}
			if next == nil {
				return
			}
			after = *next
		}
		t.Fatal("翻頁沒有結束")
	}
	runExpiry()
	if held, other := countRows(t, d, "assistant.sessions WHERE user_id = '"+idfixture.Buyer(7).String()+"'"), countRows(t, d, "assistant.sessions WHERE user_id = '"+idfixture.Buyer(8).String()+"'"); held != PurgePageSize || other != 0 {
		t.Fatalf("保留的 %d 段要留著、後面的要刪掉（剩 %d）", held, other)
	}
	release()
	runExpiry()
	if n := countRows(t, d, "assistant.sessions"); n != 0 {
		t.Fatalf("解除後還有 %d 段", n)
	}
}

func TestChatsExpireNinetyDaysAfterTheLastActivity(t *testing.T) {
	d, m, r := retentionWorld(t)
	ctx := context.Background()
	edge := retentionNow.AddDate(0, 0, -chatDays)
	insertSession(t, d, idfixture.Buyer(7), "due", edge, edge)
	insertSession(t, d, idfixture.Buyer(7), "not-yet", edge.Add(-time.Hour), edge.Add(time.Second))
	insertSession(t, d, idfixture.Buyer(7), "old-but-active", edge.AddDate(-1, 0, 0), retentionNow)
	insertSession(t, d, idfixture.Buyer(7), "resumed", edge.AddDate(-1, 0, 0), edge.Add(-time.Hour))
	got, err := m.sessions.Get(ctx, &session.GetRequest{AppName: app, UserID: idfixture.Buyer(7).String(), SessionID: "resumed", ExcludeEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.sessions.AppendEvent(ctx, got.Session, &session.Event{ID: "e2", Author: "user", InvocationID: "i", Timestamp: retentionNow}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if next, err := r.PurgeExpiredPage(ctx, ExpiredChatCursor{}); err != nil || next != nil {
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
		insertSession(t, d, idfixture.Buyer(7), strconv.Itoa(i), old, old)
	}
	pages := 0
	for after := (ExpiredChatCursor{}); ; pages++ {
		next, err := r.PurgeExpiredPage(context.Background(), after)
		if err != nil {
			t.Fatal(err)
		}
		if next == nil {
			break
		}
		after = *next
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
	_, err := m.sessions.Create(context.Background(), &session.CreateRequest{AppName: app, UserID: idfixture.Buyer(99).String()})
	if n := countRows(t, d, "assistant.sessions"); n != 0 || apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家建出 %d 段對話，err = %v", n, err)
	}
}

func closeBuyerOutside(d *db.DB, buyerID ids.BuyerID) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", buyerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), updated_at = now(), version = version + 1 WHERE buyer_id = $1", buyerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestAChatCommittedAfterTheBuyerClosedIsErasedByTheSweep(t *testing.T) {
	d, m, r, closed, jobs := retentionWorldWith(t)
	ctx := context.Background()
	if _, err := d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at)
		VALUES ('00000000-0000-7000-800b-000000000007', '00000000-0000-7000-800a-00000000138f', 'x', now(), now())`); err != nil {
		t.Fatal(err)
	}
	var closeErr error
	closed.after[idfixture.Buyer(7)] = func() { closeErr = closeBuyerOutside(d, idfixture.Buyer(7)) }

	if _, err := m.sessions.Create(ctx, &session.CreateRequest{AppName: app, UserID: idfixture.Buyer(7).String()}); err != nil || closeErr != nil {
		t.Fatalf("關閉不等對話寫入：create=%v close=%v", err, closeErr)
	}
	if n := countRows(t, d, "assistant.sessions"); n != 1 {
		t.Fatalf("晚寫入的對話已提交：%d", n)
	}
	if _, err := d.Pool().Exec(ctx, "UPDATE buyer.buyers SET erasable_at = now() WHERE buyer_id = '00000000-0000-7000-800b-000000000007'"); err != nil {
		t.Fatal(err)
	}
	if n, err := r.SweepErase(ctx); err != nil || n != 1 || len(jobs.args) != 1 {
		t.Fatalf("補掃要排清除：n=%d jobs=%v err=%v", n, jobs.args, err)
	}
	if err := r.Erase(ctx, idfixture.Buyer(7)); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, d, "assistant.sessions"); n != 0 {
		t.Fatalf("清除後還有 %d 段", n)
	}
}
