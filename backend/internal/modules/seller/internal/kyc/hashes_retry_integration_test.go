//go:build integration

package kyc_test

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/kyc"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestRehashCursorComesFromTheAttemptThatCommitted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
	))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var storeIDs []ids.StoreID
	for range 2 {
		account, err := sellerfixture.NewAccount(ctx, d, now)
		if err != nil {
			t.Fatal(err)
		}
		storeID, err := sellerfixture.ExposableStore(ctx, d, account, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, tax_id, created_at, updated_at)
			VALUES ($1, $2, 'CANCELLED', 'COMPANY', '12345675', $3, $3)`, uuid.NewV7(), storeID, now); err != nil {
			t.Fatal(err)
		}
		storeIDs = append(storeIDs, storeID)
	}
	low, high := storeIDs[0], storeIDs[1]
	if low.Compare(high) > 0 {
		low, high = high, low
	}
	mac := sealtest.MAC(t)
	var failed func() bool
	interfered := false
	s := kyc.NewForRehashTest(kyc.Deps{Logger: slog.New(slog.DiscardHandler), DB: d, MAC: mac, Now: func() time.Time {
		if failed != nil && !interfered && failed() {
			interfered = true
			if _, err := d.Pool().Exec(ctx, "UPDATE seller.kyc_applications SET tax_id = NULL WHERE store_id = $1", high); err != nil {
				t.Error(err)
			}
		}
		return now
	}})
	failed = testdb.FailFirstCommit(t, d, "seller.account_identity_hashes", "40001")

	applications, stores, last, err := s.RehashBatchForTest(ctx, mac.IDs()[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if applications != 1 || stores != 1 || last != low {
		t.Fatalf("applications = %d, stores = %d, last = %s; want 1, 1, %s", applications, stores, last, low)
	}
}
