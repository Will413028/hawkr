//go:build integration

package sellerfixture

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func PaymentSeesClosed(t testing.TB, d *db.DB, storeID ids.StoreID) bool {
	t.Helper()
	var n int64
	if err := d.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM payment.closed_stores WHERE store_id = $1", storeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func FailPaymentStoreState(t testing.TB, d *db.DB, operation string) {
	t.Helper()
	if _, err := d.Conn(context.Background()).Exec(context.Background(), `
CREATE FUNCTION payment.fail_closed_stores() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'closed_stores unavailable'; END $$;
CREATE TRIGGER fail_closed_stores BEFORE `+operation+` ON payment.closed_stores FOR EACH ROW EXECUTE FUNCTION payment.fail_closed_stores()`); err != nil {
		t.Fatal(err)
	}
}
