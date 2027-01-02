//go:build integration

package seller_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestStoreOwnerAccountIsImmutable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	owner, store := f.open(t)
	other := f.account(t)

	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET account_id = $1 WHERE store_id = $2", other, store.StoreID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("改擁有者帳號：%v，預期 check_violation", err)
	}
	var account ids.AccountID
	must(t, f.db.Pool().QueryRow(ctx, "SELECT account_id FROM seller.stores WHERE store_id = $1", store.StoreID).Scan(&account))
	if account != owner {
		t.Fatalf("擁有者帳號 = %s，預期維持 %s", account, owner)
	}

	for name, sql := range map[string]string{
		"同一個帳號":  "UPDATE seller.stores SET account_id = account_id, support_email = NULL WHERE store_id = $1",
		"只改其他欄位": "UPDATE seller.stores SET support_email = NULL WHERE store_id = $1",
	} {
		if tag, err := f.db.Conn(ctx).Exec(ctx, sql, store.StoreID); err != nil || tag.RowsAffected() != 1 {
			t.Errorf("%s：rows = %d err = %v", name, tag.RowsAffected(), err)
		}
	}
}
