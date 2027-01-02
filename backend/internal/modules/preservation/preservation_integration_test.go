//go:build integration

package preservation_test

import (
	"context"
	"maps"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestPlaceOnMissingSnapshotFails(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	registry := preservation.New(preservation.Deps{DB: database, Now: func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }})
	snapshotID := uuid.NewV7()
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}
	holds := evidence.Holds[preservation.Owner, preservation.Holder]{Registry: registry, Owner: preservation.OwnerSocial, Lock: func(context.Context, uuid.UUID) error {
		return pgx.ErrNoRows
	}}
	err := database.InTx(context.Background(), func(ctx context.Context) error {
		return holds.Place(ctx, snapshotID, holder)
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing snapshot must return NotFound: %v", err)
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
	registry := preservation.New(preservation.Deps{DB: database, Now: func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) }})
	snapshotID := uuid.NewV7()
	holder := preservation.Holder{Kind: preservation.HolderMatchReview, ID: uuid.NewV7()}
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Place(ctx, preservation.OwnerSocial, snapshotID, holder)
	}); err != nil {
		t.Fatal(err)
	}
	var held []uuid.UUID
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, time.Now().UTC())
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
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, time.Now().UTC())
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

func TestHeldPartiesKeepsStoreAndAccountHoldsApart(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	registry := preservation.New(preservation.Deps{DB: database, Now: func() time.Time { return now }})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	var stores map[ids.StoreID]bool
	var accounts map[ids.AccountID]bool
	if err := database.InTx(context.Background(), func(ctx context.Context) error {
		for subject, deadline := range map[preservation.Subject]preservation.Deadline{
			preservation.Store(idfixture.Store(1)):     preservation.Indefinite(),
			preservation.Account(idfixture.Account(2)): preservation.Indefinite(),
			preservation.Store(idfixture.Store(3)):     preservation.Until(now.Add(-time.Hour)),
			preservation.Account(idfixture.Account(4)): preservation.Until(now.Add(time.Hour)),
		} {
			if err := registry.PlaceSubject(ctx, subject, holder, deadline); err != nil {
				return err
			}
		}
		var err error
		stores, accounts, err = registry.HeldPartiesForClearing(ctx, []ids.StoreID{idfixture.Store(1), idfixture.Store(2), idfixture.Store(3), idfixture.Store(4)}, []ids.AccountID{idfixture.Account(1), idfixture.Account(2), idfixture.Account(3), idfixture.Account(4)})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(stores, map[ids.StoreID]bool{idfixture.Store(1): true}) || !maps.Equal(accounts, map[ids.AccountID]bool{idfixture.Account(2): true, idfixture.Account(4): true}) {
		t.Fatalf("stores=%v accounts=%v", stores, accounts)
	}
	if _, _, err := registry.HeldPartiesForClearing(context.Background(), nil, nil); err == nil {
		t.Fatal("HeldPartiesForClearing ran without a transaction")
	}
}
