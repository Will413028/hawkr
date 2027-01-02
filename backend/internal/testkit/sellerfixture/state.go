//go:build integration

package sellerfixture

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func EffectiveAt(t testing.TB, d *db.DB, accountID ids.AccountID, at time.Time) bool {
	t.Helper()
	var n int64
	if err := d.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM seller.effective_restrictions($2::timestamptz) WHERE account_id = $1", accountID, at).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func WantViolates(t testing.TB, d *db.DB, name, constraint, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	_, err := d.Conn(ctx).Exec(ctx, sql, args...)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		t.Errorf("%s：要被約束 %s 擋下，得到的不是資料庫的錯誤：%v：%s", name, constraint, err, sql)
		return
	}
	if pg.ConstraintName != constraint {
		t.Errorf("%s：被約束 %s 擋下（%s），要是 %s：%s", name, pg.ConstraintName, pg.Message, constraint, sql)
		return
	}
	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var isConstraint bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = $1 AND conrelid = $2::regclass)", constraint, pgx.Identifier{pg.SchemaName, pg.TableName}.Sanitize()).Scan(&isConstraint); err != nil {
		t.Fatal(err)
	}
	drop := "DROP INDEX " + pgx.Identifier{pg.SchemaName, constraint}.Sanitize()
	if isConstraint {
		drop = "ALTER TABLE " + pgx.Identifier{pg.SchemaName, pg.TableName}.Sanitize() + " DROP CONSTRAINT " + pgx.Identifier{constraint}.Sanitize()
	}
	if _, err := tx.Exec(ctx, drop); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Errorf("%s：拿掉 %s 之後語句仍被擋下（同時違反另一條約束，那一條被遮住了）：%v：%s", name, constraint, err, sql)
	}
}
