package devseed

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

var clearSQL = []string{
	`DELETE FROM shipping.shipping_profiles WHERE store_id = ANY($1)`,
	`DELETE FROM shipping.store_shipping_options WHERE store_id = ANY($1)`,
}

const insertShippingProfileSQL = `WITH std AS (
	INSERT INTO shipping.store_shipping_options (option_id, store_id, position, name, created_at, updated_at) VALUES (uuidv7(), $1, 1, '標準運費', $2, $2) RETURNING option_id
), express AS (
	INSERT INTO shipping.store_shipping_options (option_id, store_id, position, name, created_at, updated_at) VALUES (uuidv7(), $1, 2, '快遞', $2, $2) RETURNING option_id
), p AS (
	INSERT INTO shipping.shipping_profiles (profile_id, store_id, position, name, is_default, handling_days, created_at, updated_at) VALUES (uuidv7(), $1, 1, '預設運送設定檔', TRUE, 3, $2, $2) RETURNING profile_id
), z AS (
	INSERT INTO shipping.shipping_zones (zone_id, profile_id, position, name, is_rest_of_world)
	SELECT uuidv7(), profile_id, 1, '台灣', FALSE FROM p RETURNING zone_id
), m AS (
	INSERT INTO shipping.shipping_zone_members (zone_id, region_code) SELECT zone_id, 'TW' FROM z
), r1 AS (
	INSERT INTO shipping.shipping_rates (zone_id, option_id, kind, amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)
	SELECT z.zone_id, std.option_id, 'FLAT', 60, 1000, $3, 1, 3 FROM z, std
)
INSERT INTO shipping.shipping_rates (zone_id, option_id, kind, amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)
SELECT z.zone_id, express.option_id, 'FLAT', 150, NULL, $3, 1, 1 FROM z, express`

func Seed(ctx context.Context, d *db.DB, storeIDs []ids.StoreID, now time.Time) error {
	currency, ok := money.CurrencyForRegion(postaladdr.SellerRegion)
	if !ok {
		return fmt.Errorf("shipping：賣家國別 %s 沒有對應的幣別", postaladdr.SellerRegion)
	}
	ids := slices.SortedFunc(slices.Values(storeIDs), ids.StoreID.Compare)
	return d.InTx(ctx, func(ctx context.Context) error {
		conn := d.Conn(ctx)
		q := store.New(conn)
		for _, id := range ids {
			if err := q.LockStoreShipping(ctx, id.UUID()); err != nil {
				return err
			}
		}
		for _, query := range clearSQL {
			if _, err := conn.Exec(ctx, query, ids); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if _, err := conn.Exec(ctx, insertShippingProfileSQL, id, now, currency); err != nil {
				return err
			}
		}
		return nil
	})
}
