//go:build integration

package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestAdminRoleCLIRevokeEndsRunningDelegations(t *testing.T) {
	ctx := context.Background()
	url := migratedURL(t)
	t.Setenv("DATABASE_URL", url)
	d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	var adminID ids.AdminID
	if err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), 'sub-1', 'Ops@Example.com') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runAdminRole(ctx, []string{"grant", "-admin", "ops@example.com", "-role", "OWNER", "-reason", "上線前授予自己"}, &out); err != nil {
		t.Fatalf("grant：%v", err)
	}
	if err := runAdminRole(ctx, []string{"grant", "-admin", "ops@example.com", "-role", "OWNER", "-reason", "重複"}, &out); err == nil {
		t.Fatal("重複授予應該失敗")
	}

	_, err = d.Pool().Exec(ctx, `INSERT INTO delegation.delegated_operation_sessions (
		id, display_code, actor_admin_id, actor_display_name, target_store_id,
		target_seller_account_id, target_store_name, reason_code, case_reference, capabilities,
		issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id
	) VALUES (uuidv7(), 'OPS-0000000000001', $1, 'ops', '00000000-0000-7000-800c-000000000001', '00000000-0000-7000-800a-000000000002', 'store',
		'SELLER_REQUEST', 'HK-2026-0001', ARRAY['PRODUCTS_READ'],
		date_trunc('second', now()), date_trunc('second', now()) + interval '30 minutes',
		date_trunc('second', now()), 'ACTIVE', 'cli-test', 'cli-test')`, adminID)
	if err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := runAdminRole(ctx, []string{"revoke", "-admin", "ops@example.com", "-role", "OWNER", "-reason", "離職"}, &out); err != nil {
		t.Fatalf("revoke：%v", err)
	}
	if !strings.Contains(out.String(), "警告") {
		t.Errorf("撤掉最後一個 OWNER 應該警告：%q", out.String())
	}
	var status, reason string
	if err := d.Pool().QueryRow(ctx, `SELECT status, revoke_reason FROM delegation.delegated_operation_sessions WHERE actor_admin_id = $1`, adminID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "REVOKED" || reason != "admin_role_revoked" {
		t.Fatalf("代行 = %s %s", status, reason)
	}
	var intents int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM notification.intents WHERE type = 'delegation_session_ended'`).Scan(&intents); err != nil {
		t.Fatal(err)
	}
	if intents != 1 {
		t.Fatalf("離線 CLI 撤銷後 notification 的 delegation_session_ended 意圖 = %d 筆，預期 1（離線事件訂閱沒接上？）", intents)
	}
	rows, err := d.Pool().Query(ctx, `SELECT action, source, reason, os_user IS NOT NULL FROM identity.admin_role_events WHERE admin_id = $1 ORDER BY occurred_at, action`, adminID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, source, reason string
		var hasOSUser bool
		if err := rows.Scan(&action, &source, &reason, &hasOSUser); err != nil {
			t.Fatal(err)
		}
		got = append(got, action+"/"+source+"/"+reason)
	}
	if len(got) != 2 || got[0] != "GRANT/CLI/上線前授予自己" || got[1] != "REVOKE/CLI/離職" {
		t.Fatalf("事件 = %v", got)
	}
}

func TestSeedGrantsTheDevAdminOwnerOnce(t *testing.T) {
	ctx := context.Background()
	url := migratedURL(t)
	t.Setenv("DATABASE_URL", url)
	d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	seed, err := os.ReadFile(filepath.Join("..", "..", "infra", "seed-data", "01-account.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := d.Pool().Exec(ctx, string(seed)); err != nil {
			t.Fatalf("seed：%v", err)
		}
	}
	var roles, events int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM identity.admin_roles r JOIN identity.admins a ON a.id = r.admin_id WHERE a.access_subject = 'dev_ops' AND r.role = 'OWNER'`).Scan(&roles); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM identity.admin_role_events e JOIN identity.admins a ON a.id = e.admin_id WHERE a.access_subject = 'dev_ops' AND e.action = 'GRANT' AND e.source = 'CLI'`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if roles != 1 || events != 1 {
		t.Fatalf("dev_ops 的 OWNER = %d 列、GRANT 事件 = %d 筆，預期各 1", roles, events)
	}
}
