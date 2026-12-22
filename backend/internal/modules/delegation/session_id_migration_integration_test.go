//go:build integration

package delegation

import (
	"context"
	"io/fs"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

const sessionIDMigration = "20261223090000_session_uuid_id.sql"

func TestSessionIDMigrationKeepsAuditRowsWithTheirSessions(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrationsBefore(t, sessionIDMigration),
	))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	codes := []string{"OPS-0000000000001", "OPS-0000000000002", "OPS-0000000000003"}
	for i, code := range codes {
		var old int64
		if err := d.Pool().QueryRow(ctx, `INSERT INTO delegation.delegated_operation_sessions
			(display_code, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 reason_code, case_reference, capabilities, issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id)
			VALUES ($1, $2, '營運', $2, 17, '店', 'SELLER_REQUEST', 'HK-2026-0001', ARRAY['PRODUCTS_READ'],
			 '2026-12-01 12:00:00+00', '2026-12-01 12:30:00+00', '2026-12-01 12:00:00+00', 'ACTIVE', 'r', 'c')
			RETURNING id`, code, i+1).Scan(&old); err != nil {
			t.Fatal(err)
		}
		for range i {
			exec(`INSERT INTO delegation.admin_operation_audit_logs
				(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
				 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, confirmed_at)
				VALUES ($1, $2, 1, '營運', 1, 17, '店', 'INTERACTIVE', 'PRODUCTS_READ', 'PRODUCT_READ', 'PRODUCT', 'SUCCEEDED', $3, 'c', 'LOW', now())`,
				uuid.NewV7(), old, code)
		}
	}

	body, err := fs.ReadFile(Migrations(), sessionIDMigration)
	if err != nil {
		t.Fatal(err)
	}
	exec(string(body))

	rows, err := d.Pool().Query(ctx, `SELECT s.display_code, s.id, count(a.id)
		FROM delegation.delegated_operation_sessions s
		LEFT JOIN delegation.admin_operation_audit_logs a ON a.session_id = s.id AND a.request_id = s.display_code
		GROUP BY s.display_code, s.id ORDER BY s.display_code`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	i := 0
	for rows.Next() {
		var code string
		var id uuid.UUID
		var audits int
		if err := rows.Scan(&code, &id, &audits); err != nil {
			t.Fatal(err)
		}
		if i >= len(codes) || code != codes[i] || audits != i || id[6]>>4 != 7 || seen[id] {
			t.Fatalf("第 %d 個工作階段 = %s %s，稽核 %d 列", i, code, id, audits)
		}
		seen[id] = true
		i++
	}
	if err := rows.Err(); err != nil || i != len(codes) {
		t.Fatalf("工作階段 = %d 個，err=%v", i, err)
	}
	var total int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM delegation.admin_operation_audit_logs`).Scan(&total); err != nil || total != 3 {
		t.Fatalf("稽核列 = %d，err=%v", total, err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE delegation.admin_operation_audit_logs SET session_id = $1`, uuid.NewV7()); err == nil {
		t.Fatal("遷移後稽核列仍要有指向工作階段的外鍵")
	}
}
