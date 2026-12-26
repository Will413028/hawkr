//go:build integration

package httpapitest

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func SellingStore(t testing.TB, d *db.DB, sellers *seller.Module, accountID int64, now time.Time) int64 {
	t.Helper()
	ctx := context.Background()
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, d, accountID, now, "測試店")
	if err != nil {
		t.Fatal(err)
	}
	option, err := sellerfixture.StandardOptionID(ctx, sellers, storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.CreateShippingProfile(ctx, sellerfixture.DefaultShippingProfile(storeID, option)); err != nil {
		t.Fatal(err)
	}
	return storeID
}
