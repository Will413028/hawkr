//go:build integration

package devseed_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/devseed"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestCheckRefusesMixedAuthorityOrdersAndListsTheirIDs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}))
	now := time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	stores := []devseed.Store{{StoreID: idfixture.Store(1009), StoreCode: 1, AccountID: idfixture.Account(100), Name: "店", Address: postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"}, LogoKey: "k", LogoAssetID: ids.New[ids.AssetID](uuid.NewV7)}}
	mixed := []string{"  主管機關來函 00000000-0000-7000-8000-000000000002：有不碰種子的對象", "  主管機關來函 00000000-0000-7000-8000-000000000003：非種子店家的措施依它而生"}
	err := devseed.CheckForTest(ctx, d.Pool(), stores, []ids.AccountID{idfixture.Account(100)}, now, devseed.Sanctions{MixedAuthorityOrders: mixed})
	if err == nil {
		t.Fatal("混合的來函必須讓前提檢查拒絕")
	}
	for _, line := range mixed {
		if !strings.Contains(err.Error(), line) {
			t.Errorf("拒絕訊息要列出混合的來函 %s：%s", line, err)
		}
	}
}
