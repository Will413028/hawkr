//go:build integration

package views_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/views"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noStores struct{}

func (noStores) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return map[uuid.UUID]int64{}, nil
}

func TestRollupCountsNothingWhenTheRerunFindsTheEventsProcessed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
	))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if _, err := d.Conn(ctx).Exec(ctx, "INSERT INTO seller.product_view_events (event_id, product_id, occurred_at) VALUES ($1, $2, $3)", uuid.NewV7(), uuid.NewV7(), now); err != nil {
		t.Fatal(err)
	}
	s := views.New(views.Deps{DB: d, ProductStores: noStores{}, Now: func() time.Time { return now }})
	testdb.BetweenAttempts(t, d, "seller.product_view_events", "40001", func() {
		if n, err := s.Rollup(ctx); err != nil || n != 1 {
			t.Errorf("另一個 worker 應處理掉這一筆：%d %v", n, err)
		}
	})

	applied, err := s.Rollup(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if applied != 0 {
		t.Fatalf("提交的那一次沒有處理任何事件，回報 %d", applied)
	}
}
