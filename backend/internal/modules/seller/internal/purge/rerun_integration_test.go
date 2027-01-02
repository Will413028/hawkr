//go:build integration

package purge_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noJobs struct{}

func (noJobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

type keptAssets struct{ model.Media }

func (keptAssets) MarkDeleted(context.Context, []uuid.UUID) error { return nil }

type noOwners struct{}

func (noOwners) ForgetOwners(context.Context, []ids.StoreID) error { return nil }

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func closedStore(t *testing.T, retired bool) (*db.DB, ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
	))
	account, err := sellerfixture.NewAccount(ctx, d, now)
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, d, account, now)
	if err != nil {
		t.Fatal(err)
	}
	closedAt := now.AddDate(-20, 0, 0)
	exec(t, d, `WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, $2)),
		reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders) VALUES ($1, $2, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', $2, false))
		UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2 WHERE store_id = $1`, storeID, closedAt)
	if retired {
		exec(t, d, `UPDATE seller.stores SET retired_at = $2, description = NULL, prize = NULL, website_url = NULL,
			logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL WHERE store_id = $1`, storeID, closedAt)
	}
	return d, storeID
}

func exec(t *testing.T, d *db.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Conn(context.Background()).Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestBatchesReportOnlyWhatTheCommittedRunDid(t *testing.T) {
	t.Parallel()
	type batch func(*purge.Service, context.Context) (int, int, *ids.StoreID, error)
	for name, c := range map[string]struct {
		run     batch
		table   string
		retired bool
		hashes  bool
		listed  int
	}{
		"retire":               {run: (*purge.Service).RetireBatchForTest, table: "seller.stores", listed: 1},
		"purge":                {run: (*purge.Service).PurgeBatchForTest, table: "seller.stores", retired: true},
		"expire_identity_hash": {run: (*purge.Service).ExpireIdentityHashBatchForTest, table: "seller.account_identity_hashes", hashes: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d, storeID := closedStore(t, c.retired)
			if c.hashes {
				exec(t, d, `INSERT INTO seller.account_identity_hashes (source_store_id, field, key_id, hash, account_id, created_at)
					SELECT store_id, 'TAX_ID', 'k1', sha256('x'::bytea), account_id, $2 FROM seller.stores WHERE store_id = $1`, storeID, now)
			}
			bus := events.NewBus()
			events.SubscribeNamed(bus, model.StoreRetiredMeasureSubscriber, func(context.Context, model.StoreRetired) error { return nil })
			s := purge.New(purge.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }}), DB: d, Events: bus, Jobs: noJobs{}, Media: keptAssets{}, Payment: noOwners{}, Parties: partyfixture.DB(d), Now: func() time.Time { return now }})
			testdb.BetweenAttempts(t, d, c.table, "40001", func() {
				done, candidates, _, err := c.run(s, ctx)
				if err != nil || done != 1 || candidates != 1 {
					t.Errorf("另一個 worker 應做完這一筆：done=%d candidates=%d err=%v", done, candidates, err)
				}
			})

			done, candidates, last, err := c.run(s, ctx)
			if err != nil {
				t.Fatal(err)
			}

			if done != 0 || candidates != c.listed || (last != nil) != (c.listed != 0) {
				t.Fatalf("重跑時已沒有可做的：done=%d candidates=%d last=%v", done, candidates, last)
			}
		})
	}
}
