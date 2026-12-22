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

const storefrontActionMigration = "20261223090001_single_storefront_update_action.sql"

func TestStorefrontActionMigrationKeepsEveryAuditRow(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrationsBefore(t, storefrontActionMigration),
	))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	session := uuid.NewV7()
	exec(`INSERT INTO delegation.delegated_operation_sessions
		(id, display_code, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 reason_code, case_reference, capabilities, issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id)
		VALUES ($1, 'OPS-0000000000001', 1, '營運', 1, 17, '店', 'SELLER_REQUEST', 'HK-2026-0001', ARRAY['STOREFRONT_READ'],
		 '2026-12-01 12:00:00+00', '2026-12-01 12:30:00+00', '2026-12-01 12:00:00+00', 'ACTIVE', 'r', 'c')`, session)
	for _, action := range []string{"STOREFRONT_UPDATE", "STOREFRONT_LOGO_UPDATE", "STOREFRONT_COVER_UPDATE", "STOREFRONT_READ"} {
		exec(`INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, confirmed_at)
			VALUES ($1, $2, 1, '營運', 1, 17, '店', 'INTERACTIVE', 'STOREFRONT_READ', $3, 'STOREFRONT', 'SUCCEEDED', $3, 'c', 'LOW', now())`,
			uuid.NewV7(), session, action)
	}

	body, err := fs.ReadFile(Migrations(), storefrontActionMigration)
	if err != nil {
		t.Fatal(err)
	}
	exec(string(body))

	var updates, reads int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FILTER (WHERE action = 'STOREFRONT_UPDATE'), count(*) FILTER (WHERE action = 'STOREFRONT_READ')
		FROM delegation.admin_operation_audit_logs`).Scan(&updates, &reads); err != nil {
		t.Fatal(err)
	}
	if updates != 3 || reads != 1 {
		t.Fatalf("STOREFRONT_UPDATE = %d 列，STOREFRONT_READ = %d 列", updates, reads)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE delegation.admin_operation_audit_logs SET action = 'STOREFRONT_LOGO_UPDATE'`); err == nil {
		t.Fatal("遷移後不得再寫入已移除的動作")
	}
}
