//go:build integration

package preservation_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestPlaceOnMissingSnapshotFails(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	registry := preservation.New(database, func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) })
	snapshotID := uuid.NewV7()
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}
	called := false
	err := database.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Place(ctx, preservation.OwnerSocial, snapshotID, holder, func(context.Context, uuid.UUID) (bool, error) {
			called = true
			return false, nil
		})
	})
	if !called || apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing snapshot must be checked and return NotFound: called=%v err=%v", called, err)
	}
	var count int
	if err := database.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM preservation.holds").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("missing snapshot must not leave a hold: %d", count)
	}
}
