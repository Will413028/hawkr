//go:build integration

package httpapitest

import (
	"context"
	"strconv"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func SeedBuyer(t testing.TB, d *db.DB, buyers *buyer.Module, accountID, buyerID int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Pool().Exec(ctx, `INSERT INTO identity.accounts (id) OVERRIDING SYSTEM VALUE VALUES ($1)`, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, "ALTER TABLE buyer.buyers ALTER COLUMN buyer_id RESTART WITH "+strconv.FormatInt(buyerID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
}
