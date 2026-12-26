//go:build integration

package httpapitest

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func SellingStore(t testing.TB, d *db.DB, accountID int64, now time.Time) int64 {
	t.Helper()
	ctx := context.Background()
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, d, accountID, now, "測試店")
	if err != nil {
		t.Fatal(err)
	}
	return storeID
}
