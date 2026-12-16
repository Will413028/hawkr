package preservation

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation/internal/store"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "preservation"

type Owner string

const (
	OwnerSocial  Owner = "social"
	OwnerIM      Owner = "im"
	OwnerReview  Owner = "review"
	OwnerBuyer   Owner = "buyer"
	OwnerCatalog Owner = "catalog"
)

type HolderKind string

const (
	HolderMeasure        HolderKind = "MEASURE"
	HolderReportCase     HolderKind = "REPORT_CASE"
	HolderAuthorityOrder HolderKind = "AUTHORITY_ORDER"
	HolderMatchReview    HolderKind = "MATCH_REVIEW"
)

type Holder struct {
	Kind HolderKind
	ID   uuid.UUID
}

type SnapshotExists func(context.Context, uuid.UUID) (bool, error)

type Registry struct {
	db  *db.DB
	now func() time.Time
}

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func New(database *db.DB, now func() time.Time) *Registry {
	return &Registry{db: database, now: now}
}

func (r *Registry) Place(ctx context.Context, owner Owner, snapshotID uuid.UUID, holder Holder, exists SnapshotExists) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || snapshotID == uuid.Nil() || !validHolder(holder) || exists == nil {
		return apperr.InvalidInput("preservation hold is invalid")
	}
	found, err := exists(ctx, snapshotID)
	if err != nil {
		return fmt.Errorf("preservation: verify snapshot: %w", err)
	}
	if !found {
		return apperr.NotFound("evidence snapshot not found")
	}
	return store.New(r.db.Conn(ctx)).PlaceHold(ctx, store.PlaceHoldParams{
		OwnerModule: string(owner), SnapshotID: snapshotID, HolderKind: string(holder.Kind), HolderID: holder.ID, PlacedAt: r.now().UTC(),
	})
}

func (r *Registry) SetUntil(ctx context.Context, owner Owner, holder Holder, until time.Time) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) || until.IsZero() {
		return apperr.InvalidInput("preservation hold is invalid")
	}
	return store.New(r.db.Conn(ctx)).SetHoldUntil(ctx, store.SetHoldUntilParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID, Until: pgtype.Timestamptz{Time: until.UTC(), Valid: true},
	})
}

func (r *Registry) Release(ctx context.Context, owner Owner, holder Holder) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) {
		return apperr.InvalidInput("preservation hold is invalid")
	}
	return store.New(r.db.Conn(ctx)).ReleaseHolder(ctx, store.ReleaseHolderParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID,
	})
}

func (r *Registry) HeldSet(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	if !validOwner(owner) || now.IsZero() {
		return nil, apperr.InvalidInput("preservation query is invalid")
	}
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	return store.New(r.db.Conn(ctx)).HeldSet(ctx, store.HeldSetParams{
		OwnerModule: string(owner), SnapshotIds: ids, NowAt: pgtype.Timestamptz{Time: now.UTC(), Valid: true},
	})
}

func (r *Registry) Unheld(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	held, err := r.HeldSet(ctx, owner, ids, now)
	if err != nil {
		return nil, err
	}
	set := make(map[uuid.UUID]struct{}, len(held))
	for _, id := range held {
		set[id] = struct{}{}
	}
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	ids = slices.Compact(ids)
	out := make([]uuid.UUID, 0, len(ids)-len(held))
	for _, id := range ids {
		if _, ok := set[id]; !ok {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *Registry) requireTx(ctx context.Context) error {
	if r.db == nil || r.now == nil {
		return errors.New("preservation operation requires a database and clock")
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("preservation operation requires the caller's transaction")
	}
	return nil
}

func validOwner(owner Owner) bool {
	switch owner {
	case OwnerSocial, OwnerIM, OwnerReview, OwnerBuyer, OwnerCatalog:
		return true
	default:
		return false
	}
}

func validHolder(holder Holder) bool {
	return holder.ID != uuid.Nil() && (holder.Kind == HolderMeasure || holder.Kind == HolderReportCase || holder.Kind == HolderAuthorityOrder || holder.Kind == HolderMatchReview)
}
