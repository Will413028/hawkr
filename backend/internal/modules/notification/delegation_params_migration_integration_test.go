//go:build integration

package notification

import (
	"context"
	"encoding/json"
	"io/fs"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestDelegationParamsMigrationKeepsStoredSummariesReadable(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "notification", Dir: Migrations()}))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const (
		typeName = "delegation_session_ended"
		numeric  = `{"store_id":11,"session_id":41,"reason":"SELLER_REQUEST","end_kind":"ENDED","read_count":1,"change_count":2,"reveal_count":0,"occurred_at":"2026-12-01T12:00:00Z"}`
		current  = `{"store_id":11,"session_id":"0196a2b0-0000-7000-8000-000000000001","reason":"SELLER_REQUEST","end_kind":"ENDED","read_count":1,"change_count":2,"reveal_count":0,"occurred_at":"2026-12-01T12:00:00Z"}`
	)
	for i, params := range []string{numeric, current} {
		exec(`INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at)
			VALUES ($1, $2, $3, $4, now(), now())`, uuid.NewV7(), typeName, []string{"old", "new"}[i], params)
		exec(`INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, occurred_at, created_at, updated_at)
			VALUES ($1, $2, 'STORE', 11, $3, $4, now(), now(), now())`, uuid.NewV7(), i+1, typeName, params)
	}
	body, err := fs.ReadFile(Migrations(), "20261223091000_delegation_session_uuid_params.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(body))

	entry, ok := registry.Lookup(typeName)
	if !ok {
		t.Fatal("沒有這個通知型別")
	}
	read := func(sql string) string {
		t.Helper()
		var params json.RawMessage
		if err := d.Pool().QueryRow(ctx, sql).Scan(&params); err != nil {
			t.Fatal(err)
		}
		key, err := entry.IdempotencyKey(params)
		if err != nil {
			t.Fatalf("升級後讀不出參數 %s：%v", params, err)
		}
		return key
	}
	intent := read(`SELECT params FROM notification.intents WHERE idempotency_key = 'old'`)
	item := read(`SELECT params FROM notification.inbox_items WHERE account_id = 1`)
	if intent != item {
		t.Errorf("同一個工作階段在兩張表的識別不同：%s 與 %s", intent, item)
	}
	kept := read(`SELECT params FROM notification.intents WHERE idempotency_key = 'new'`)
	if again := read(`SELECT params FROM notification.inbox_items WHERE account_id = 2`); again != kept || kept == intent {
		t.Errorf("已經是 UUID 的列不該改：%s、%s", kept, again)
	}
	var stores int
	if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM notification.inbox_items WHERE params->>'store_id' = '11' AND params->>'change_count' = '2'`).Scan(&stores); err != nil {
		t.Fatal(err)
	}
	if stores != 2 {
		t.Errorf("其餘參數不變：%d 列", stores)
	}
}
