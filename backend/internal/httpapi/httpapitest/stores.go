//go:build integration

package httpapitest

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func SellingStore(t testing.TB, d *db.DB, accountID ids.AccountID, now time.Time) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, d, accountID, now, "測試店", shippingfixture.DefaultProfile(d, func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	return storeID
}
