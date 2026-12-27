//go:build integration

package identity_test

import (
	"context"
	"strings"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestTheSessionLookupReadsSuspensionsThroughThePartialIndex(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "identity", Dir: Migrations()}))
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN (COSTS OFF) SELECT x.suspended_at FROM identity.sessions s
		JOIN identity.accounts a ON a.id = s.account_id
		LEFT JOIN identity.account_suspensions x ON x.account_id = a.id AND x.released_at IS NULL AND (x.ends_at IS NULL OR x.ends_at > now())
		WHERE s.token_hash = '\x00' ORDER BY x.suspended_at, x.measure_id LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "account_suspensions_unreleased") {
		t.Fatalf("session 查詢沒有走停權的部分索引：\n%s", plan.String())
	}
}
