//go:build integration

package app

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestOpeningAStoreCreatesOneDefaultShippingOptionInTheSameTransaction(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		subscribe bool
		sabotage  string
		opens     bool
	}{
		"訂閱接上":     {subscribe: true, opens: true},
		"訂閱沒接":     {},
		"建立預設選項失敗": {subscribe: true, sabotage: `ALTER TABLE shipping.store_shipping_options ADD CONSTRAINT refuse_all CHECK (false)`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
			bus := events.NewBus()
			r := newRealModules(t, d, bus)
			if c.subscribe {
				subscribeShippingStoreOpened(bus, r.modules.Shipping)
			}
			var accountID ids.AccountID
			if err := d.Pool().QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&accountID); err != nil {
				t.Fatal(err)
			}
			if err := sellerfixture.CreateBuyer(ctx, d, accountID); err != nil {
				t.Fatal(err)
			}
			if c.sabotage != "" {
				if _, err := d.Pool().Exec(ctx, c.sabotage); err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.sellers.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
			if (err == nil) != c.opens {
				t.Fatalf("開店 err = %v", err)
			}
			var stores, options int
			if err := d.Pool().QueryRow(ctx, "SELECT (SELECT count(*) FROM seller.stores), (SELECT count(*) FROM shipping.store_shipping_options)").Scan(&stores, &options); err != nil {
				t.Fatal(err)
			}
			want := 0
			if c.opens {
				want = 1
			}
			if stores != want || options != want {
				t.Errorf("stores = %d、options = %d，預期各 %d", stores, options, want)
			}
		})
	}
}
