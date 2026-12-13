//go:build integration

package delegation

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

const capabilityMigration = "20261213034324_capability_storage_codes_and_drop_module_idempotency.sql"

func migrationsBefore(t *testing.T, last string) migrate.Module {
	t.Helper()
	all := Migrations()
	entries, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") || e.Name() >= last {
			continue
		}
		body, err := fs.ReadFile(all, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(body)
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	running := sha256.New()
	hashes := make([]string, len(names))
	for i, n := range names {
		running.Write([]byte(n))
		running.Write([]byte(files[n]))
		hashes[i] = base64.StdEncoding.EncodeToString(running.Sum(nil))
	}
	total := sha256.New()
	for i, n := range names {
		total.Write([]byte(n))
		total.Write([]byte(hashes[i]))
	}
	var sum strings.Builder
	fmt.Fprintf(&sum, "h1:%s\n", base64.StdEncoding.EncodeToString(total.Sum(nil)))
	for i, n := range names {
		fmt.Fprintf(&sum, "%s h1:%s\n", n, hashes[i])
	}
	fsys := fstest.MapFS{"atlas.sum": &fstest.MapFile{Data: []byte(sum.String())}}
	for n, b := range files {
		fsys[n] = &fstest.MapFile{Data: []byte(b)}
	}
	return migrate.Module{Name: "delegation", Dir: fsys}
}

func TestCapabilityMigrationMapsOldCodesToUpperSnake(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrationsBefore(t, capabilityMigration),
	))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO delegation.delegated_operation_sessions
		(display_code, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 reason_code, reason_label, case_reference, capabilities, issued_at, expires_at, last_active_at, status,
		 idempotency_key, create_request_id, create_correlation_id)
		VALUES ('OPS-0000000000001', 1, '營運 A', 10, 17, '梨山盛花園', 'SELLER_REQUEST', '賣家請求', 'HK-2026-0001',
		 ARRAY['storefront.read','products.read','products.write','products.delete','media.upload'], '2026-09-27 12:00:00+00', '2026-09-27 12:30:00+00', '2026-09-27 12:00:00+00', 'ACTIVE',
		 'k1', 'r1', 'c1')`)
	var sessionID int64
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM delegation.delegated_operation_sessions`).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO delegation.seller_delegation_authorizations
		(id, target_store_id, source, source_reference, granted_capabilities, effective_from, approved_by_admin_id, approved_at)
		VALUES ('0196a2b0-0000-7000-8000-000000000001', 10, 'CONTRACT', 'CT-2026-0001',
		 ARRAY['posts.publish','posts.read','posts.write','orders.read'], '2026-09-01 00:00:00+00', 1, '2026-09-01 00:00:00+00')`)
	exec(`INSERT INTO delegation.delegation_authorization_audit_logs
		(id, authorization_id, target_store_id, action, actor_admin_id, actor_display_name, operation_reason, source, source_reference, capabilities_before, capabilities_after)
		VALUES ('0196a2b0-0000-7000-8000-000000000002', '0196a2b0-0000-7000-8000-000000000001', 10, 'UPDATE', 1, '營運 A', '調整',
		 'CONTRACT', 'CT-2026-0001', ARRAY['posts.read','posts.write'], ARRAY['posts.publish','posts.read','posts.write','orders.read'])`)
	exec(`INSERT INTO delegation.admin_operation_audit_logs
		(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level)
		VALUES ('0196a2b0-0000-7000-8000-000000000003', $1, 1, '營運 A', 10, 17, '梨山盛花園', 'INTERACTIVE', 'products.delete', 'PRODUCT_DELETE', 'PRODUCT', 'PENDING', 'r', 'c', 'HIGH')`, sessionID)

	migrated := Migrations()
	body, err := fs.ReadFile(migrated, capabilityMigration)
	if err != nil {
		t.Fatal(err)
	}
	exec(string(body))

	var sessionCaps, authCaps, before, after []string
	var logCap string
	if err := d.Pool().QueryRow(ctx, `SELECT capabilities FROM delegation.delegated_operation_sessions WHERE id = $1`, sessionID).Scan(&sessionCaps); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool().QueryRow(ctx, `SELECT granted_capabilities FROM delegation.seller_delegation_authorizations`).Scan(&authCaps); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool().QueryRow(ctx, `SELECT capabilities_before, capabilities_after FROM delegation.delegation_authorization_audit_logs`).Scan(&before, &after); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool().QueryRow(ctx, `SELECT capability FROM delegation.admin_operation_audit_logs`).Scan(&logCap); err != nil {
		t.Fatal(err)
	}
	if want := []string{"STOREFRONT_READ", "PRODUCTS_READ", "PRODUCTS_WRITE", "PRODUCTS_DELETE", "MEDIA_UPLOAD"}; !slices.Equal(sessionCaps, want) {
		t.Fatalf("session capabilities = %v，預期 %v", sessionCaps, want)
	}
	if want := []string{"POSTS_PUBLISH", "POSTS_READ", "POSTS_WRITE", "ORDERS_READ"}; !slices.Equal(authCaps, want) {
		t.Fatalf("authorization capabilities = %v，預期 %v", authCaps, want)
	}
	if !slices.Equal(before, []string{"POSTS_READ", "POSTS_WRITE"}) || !slices.Equal(after, []string{"POSTS_PUBLISH", "POSTS_READ", "POSTS_WRITE", "ORDERS_READ"}) {
		t.Fatalf("治理歷史 = %v → %v", before, after)
	}
	if logCap != "PRODUCTS_DELETE" {
		t.Fatalf("稽核 capability = %q", logCap)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE delegation.admin_operation_audit_logs SET capability = 'products.delete'`); err == nil {
		t.Fatal("遷移後 CHECK 仍收小寫碼")
	}
	var columns int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'delegation'
		AND table_name IN ('delegated_operation_sessions', 'delegation_authorization_audit_logs') AND column_name = 'idempotency_key'`).Scan(&columns); err != nil || columns != 0 {
		t.Fatalf("idempotency_key 欄位剩 %d 個，err=%v", columns, err)
	}
}
