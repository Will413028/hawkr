//go:build integration

package sellerfixture

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

func Preservation(d *db.DB, now func() time.Time) *preservation.Module {
	return preservation.New(preservation.Deps{DB: d, Now: now})
}

func PreservationMigration() migrate.Module {
	return migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}
}

func HoldAccount(ctx context.Context, d *db.DB, accountID ids.AccountID, holderID uuid.UUID) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: holderID}
		return Preservation(d, time.Now).PlaceSubject(ctx, preservation.Account(accountID), holder, preservation.Indefinite())
	})
}

func ReleaseAccount(ctx context.Context, d *db.DB, holderID uuid.UUID) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: holderID}
		return Preservation(d, time.Now).Release(ctx, preservation.OwnerIdentity, holder)
	})
}
