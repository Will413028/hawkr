package preservation

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation/internal/register"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "preservation"

type (
	Owner       = register.Owner
	SubjectKind = register.SubjectKind
	Subject     = register.Subject
	Deadline    = register.Deadline
	HolderKind  = register.HolderKind
	Holder      = register.Holder
)

const (
	OwnerSocial   = register.OwnerSocial
	OwnerIM       = register.OwnerIM
	OwnerReview   = register.OwnerReview
	OwnerBuyer    = register.OwnerBuyer
	OwnerCatalog  = register.OwnerCatalog
	OwnerSeller   = register.OwnerSeller
	OwnerIdentity = register.OwnerIdentity

	SubjectEvidenceSnapshot = register.SubjectEvidenceSnapshot
	SubjectStore            = register.SubjectStore
	SubjectAccount          = register.SubjectAccount

	HolderMeasure        = register.HolderMeasure
	HolderReportCase     = register.HolderReportCase
	HolderAuthorityOrder = register.HolderAuthorityOrder
	HolderMatchReview    = register.HolderMatchReview
	HolderAppeal         = register.HolderAppeal
)

func Store(storeID ids.StoreID) Subject { return register.Store(storeID) }

func Account(accountID ids.AccountID) Subject { return register.Account(accountID) }

func Until(t time.Time) Deadline { return register.Until(t) }

func Indefinite() Deadline { return register.Indefinite() }

func SnapshotOwners() []Owner { return register.SnapshotOwners() }

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Module struct{ register *register.Registry }

func New(d Deps) *Module {
	required.Deps("preservation.New", map[string]bool{"DB": d.DB == nil, "Now": d.Now == nil})
	return &Module{register: register.New(d.DB, d.Now)}
}

func (m *Module) CheckPlacement(ctx context.Context, owner Owner, snapshotID uuid.UUID, holder Holder) error {
	return m.register.CheckPlacement(ctx, owner, snapshotID, holder)
}

func (m *Module) Place(ctx context.Context, owner Owner, snapshotID uuid.UUID, holder Holder) error {
	return m.register.Place(ctx, owner, snapshotID, holder)
}

func (m *Module) PlaceSubject(ctx context.Context, subject Subject, holder Holder, deadline Deadline) error {
	return m.register.PlaceSubject(ctx, subject, holder, deadline)
}

func (m *Module) ReleaseSubjectExcept(ctx context.Context, subject Subject, kind HolderKind, keep []uuid.UUID) error {
	return m.register.ReleaseSubjectExcept(ctx, subject, kind, keep)
}

func (m *Module) PeekHeldSubjects(ctx context.Context, subjects []Subject, now time.Time, holders ...HolderKind) (map[Subject]bool, error) {
	return m.register.PeekHeldSubjects(ctx, subjects, now, holders...)
}

func (m *Module) HeldPartiesForClearing(ctx context.Context, stores []ids.StoreID, accounts []ids.AccountID) (map[ids.StoreID]bool, map[ids.AccountID]bool, error) {
	return m.register.HeldPartiesForClearing(ctx, stores, accounts)
}

func (m *Module) SetUntil(ctx context.Context, owner Owner, holder Holder, until time.Time) error {
	return m.register.SetUntil(ctx, owner, holder, until)
}

func (m *Module) ShortenUntil(ctx context.Context, owner Owner, holder Holder, until time.Time) error {
	return m.register.ShortenUntil(ctx, owner, holder, until)
}

func (m *Module) SetIndefinite(ctx context.Context, owner Owner, holder Holder) error {
	return m.register.SetIndefinite(ctx, owner, holder)
}

func (m *Module) Release(ctx context.Context, owner Owner, holder Holder) error {
	return m.register.Release(ctx, owner, holder)
}

func (m *Module) ReleaseSnapshots(ctx context.Context, owner Owner, ids []uuid.UUID) error {
	return m.register.ReleaseSnapshots(ctx, owner, ids)
}

func (m *Module) PeekHeldSet(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	return m.register.PeekHeldSet(ctx, owner, ids, now)
}

func (m *Module) UnheldForClearing(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	return m.register.UnheldForClearing(ctx, owner, ids, now)
}
