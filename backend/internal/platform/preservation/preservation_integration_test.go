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

func TestMatchReviewHolderCanBePlacedQueriedAndReleased(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	registry := preservation.New(database, func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) })
	snapshotID := uuid.NewV7()
	holder := preservation.Holder{Kind: preservation.HolderMatchReview, ID: uuid.NewV7()}
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Place(ctx, preservation.OwnerSocial, snapshotID, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
	}); err != nil {
		t.Fatal(err)
	}
	var held []uuid.UUID
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.HeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, time.Now().UTC())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0] != snapshotID {
		t.Fatalf("MatchReview holder was not returned as held: %v", held)
	}
	if err := database.InTx(context.Background(), func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSocial, holder) }); err != nil {
		t.Fatal(err)
	}
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.HeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, time.Now().UTC())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 0 {
		t.Fatalf("released MatchReview holder remained held: %v", held)
	}
}

func TestInvalidHolderKindIsRejectedByDatabaseCheck(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	_, err := database.Pool().Exec(context.Background(), `
INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, placed_at)
VALUES ('EVIDENCE_SNAPSHOT', 'social', ($1::uuid)::text, 'INVALID', $2, now())`, uuid.NewV7(), uuid.NewV7())
	if err == nil {
		t.Fatal("database accepted an invalid holder kind")
	}
}
