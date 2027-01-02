//go:build integration

package delegation

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestAuditRetentionDeletesOnlyRowsOlderThan730DaysInBatches(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.db.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(request string, createdAt time.Time, rows int) {
		t.Helper()
		exec(`INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, created_at)
			SELECT gen_random_uuid(), $1::uuid, '00000000-0000-7000-8000-000000000001', 'x', $2::uuid, '00000000-0000-7000-800a-000000001092', 'x', 'INTERACTIVE', 'PRODUCTS_WRITE', 'PRODUCT_BATCH_UNPUBLISH', 'PRODUCT',
			       'SUCCEEDED', $3::text, 'c', 'LOW', $4::timestamptz
			FROM generate_series(1, $5::int)`, s.Session.ID, testStore, request, createdAt, rows)
	}
	cutoff := f.now.Add(-730 * 24 * time.Hour)
	insert("expired", cutoff.Add(-time.Microsecond), 1)
	insert("older", cutoff.Add(-24*time.Hour), model.AuditPurgeBatch)
	insert("edge", cutoff, 1)
	insert("recent", f.now, 1)
	exec(`INSERT INTO delegation.admin_operation_audit_log_items (audit_log_id, resource_id)
		SELECT id, '1' FROM delegation.admin_operation_audit_logs WHERE request_id IN ('expired', 'edge')`)
	exec(`CREATE TABLE public.audit_delete_batches (n bigint NOT NULL)`)
	exec(`CREATE FUNCTION public.record_audit_delete() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN INSERT INTO public.audit_delete_batches SELECT count(*) FROM gone; RETURN NULL; END $$`)
	exec(`CREATE TRIGGER record_audit_delete AFTER DELETE ON delegation.admin_operation_audit_logs
		REFERENCING OLD TABLE AS gone FOR EACH STATEMENT EXECUTE FUNCTION public.record_audit_delete()`)

	count := func(sql string) (n int) {
		t.Helper()
		if err := f.db.Pool().QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const (
		sessions = `SELECT count(*) FROM delegation.delegated_operation_sessions`
		history  = `SELECT count(*) FROM delegation.delegation_authorization_audit_logs`
		items    = `SELECT count(*) FROM delegation.admin_operation_audit_log_items`
	)
	sessionsBefore, historyBefore := count(sessions), count(history)
	if sessionsBefore == 0 || historyBefore == 0 {
		t.Fatalf("前置資料：工作階段 %d、授權歷史 %d", sessionsBefore, historyBefore)
	}

	deleted, err := f.m.PurgeExpiredAuditLogs(ctx)
	if err != nil || deleted != int64(model.AuditPurgeBatch)+1 {
		t.Fatalf("刪除 %d 列, %v", deleted, err)
	}
	var batches []int64
	if err := f.db.Pool().QueryRow(ctx, `SELECT array_agg(n ORDER BY n DESC) FROM public.audit_delete_batches`).Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(batches, []int64{model.AuditPurgeBatch, 1}) {
		t.Fatalf("每批刪除的列數 = %v", batches)
	}
	var left []string
	if err := f.db.Pool().QueryRow(ctx, `SELECT array_agg(request_id ORDER BY request_id) FROM delegation.admin_operation_audit_logs`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(left, []string{"edge", "recent"}) {
		t.Fatalf("留下的稽核列 = %v", left)
	}
	if n := count(items); n != 1 {
		t.Fatalf("逐項記錄留下 %d 列", n)
	}
	if count(sessions) != sessionsBefore || count(history) != historyBefore {
		t.Fatalf("工作階段 %d、授權歷史 %d，清理不該動它們", count(sessions), count(history))
	}

	again, err := f.m.PurgeExpiredAuditLogs(ctx)
	if err != nil || again != 0 || count(`SELECT count(*) FROM delegation.admin_operation_audit_logs`) != 2 {
		t.Fatalf("重跑刪除 %d 列, %v", again, err)
	}
}

func TestSessionRecordsExpireAtTheRetentionCutoff(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))

	for _, c := range []struct {
		age  time.Duration
		want bool
	}{{730 * 24 * time.Hour, false}, {730*24*time.Hour + time.Microsecond, true}} {
		f.now = s.Session.IssuedAt.Add(c.age)
		page, err := f.m.StoreDelegationSessions(ctx, testStore, DelegationPaging[ids.DelegationSessionID]{})
		if err != nil || len(page.Sessions) != 1 || page.Sessions[0].RecordsExpired != c.want || page.AuditRetentionDays != model.DelegationAuditRetentionDays {
			t.Fatalf("經過 %s：%+v, %v", c.age, page, err)
		}
		summary, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
		if err != nil || summary.RecordsExpired != c.want {
			t.Fatalf("經過 %s：摘要 records expired = %v, %v", c.age, summary.RecordsExpired, err)
		}
	}
}

func TestAuditRetentionCountsNothingWhenTheRerunFindsTheRowsGone(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	if _, err := f.db.Pool().Exec(ctx, `INSERT INTO delegation.admin_operation_audit_logs
		(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, created_at)
		VALUES (gen_random_uuid(), $1::uuid, '00000000-0000-7000-8000-000000000001', 'x', $2, '00000000-0000-7000-800a-000000001092', 'x', 'INTERACTIVE', 'PRODUCTS_WRITE', 'PRODUCT_BATCH_UNPUBLISH', 'PRODUCT',
		       'SUCCEEDED', 'expired', 'c', 'LOW', $3)`, s.Session.ID, testStore, f.now.Add(-800*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	testdb.BetweenAttempts(t, f.db, "delegation.admin_operation_audit_logs", "40001", func() {
		if _, err := f.db.Conn(ctx).Exec(ctx, "DELETE FROM delegation.admin_operation_audit_logs"); err != nil {
			t.Error(err)
		}
	})

	deleted, err := f.m.PurgeExpiredAuditLogs(ctx)

	if err != nil || deleted != 0 {
		t.Fatalf("刪除 %d 列, %v：沒有 commit 的那次不得算進筆數", deleted, err)
	}
}
