package register

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Owner string

const (
	OwnerSocial  Owner = "social"
	OwnerIM      Owner = "im"
	OwnerReview  Owner = "review"
	OwnerBuyer   Owner = "buyer"
	OwnerCatalog Owner = "catalog"
	OwnerSeller  Owner = "seller"

	OwnerIdentity Owner = "identity"
)

type SubjectKind string

const (
	SubjectEvidenceSnapshot SubjectKind = "EVIDENCE_SNAPSHOT"
	SubjectStore            SubjectKind = "STORE"
	SubjectAccount          SubjectKind = "ACCOUNT"
)

type Subject struct {
	Kind SubjectKind
	ID   int64
}

func Store(storeID int64) Subject { return Subject{Kind: SubjectStore, ID: storeID} }

func Account(accountID int64) Subject { return Subject{Kind: SubjectAccount, ID: accountID} }

func (s Subject) owner() (Owner, bool) {
	switch s.Kind {
	case SubjectStore:
		return OwnerSeller, s.ID > 0
	case SubjectAccount:
		return OwnerIdentity, s.ID > 0
	case SubjectEvidenceSnapshot:
		return "", false
	default:
		return "", false
	}
}

type Deadline struct {
	until      time.Time
	indefinite bool
}

func Until(t time.Time) Deadline { return Deadline{until: t} }

func Indefinite() Deadline { return Deadline{indefinite: true} }

type HolderKind string

const (
	HolderMeasure        HolderKind = "MEASURE"
	HolderReportCase     HolderKind = "REPORT_CASE"
	HolderAuthorityOrder HolderKind = "AUTHORITY_ORDER"
	HolderMatchReview    HolderKind = "MATCH_REVIEW"
	HolderAppeal         HolderKind = "APPEAL"
)

type Holder struct {
	Kind HolderKind
	ID   uuid.UUID
}

type Registry struct {
	db  *db.DB
	now func() time.Time
}

func New(database *db.DB, now func() time.Time) *Registry {
	return &Registry{db: database, now: now}
}

func (r *Registry) CheckPlacement(ctx context.Context, owner Owner, snapshotID uuid.UUID, holder Holder) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validSnapshotOwner(owner) || snapshotID == uuid.Nil() || !validHolder(holder) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	return nil
}

func (r *Registry) Place(ctx context.Context, owner Owner, snapshotID uuid.UUID, holder Holder) error {
	if err := r.CheckPlacement(ctx, owner, snapshotID, holder); err != nil {
		return err
	}
	return store.New(r.db.Conn(ctx)).PlaceHold(ctx, store.PlaceHoldParams{
		SubjectKind: string(SubjectEvidenceSnapshot), OwnerModule: string(owner), SubjectID: snapshotID.String(),
		HolderKind: string(holder.Kind), HolderID: holder.ID, PlacedAt: r.now().UTC(),
	})
}

func (r *Registry) PlaceSubject(ctx context.Context, subject Subject, holder Holder, deadline Deadline) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	owner, ok := subject.owner()
	if !ok || !validHolder(holder) || deadline.indefinite != deadline.until.IsZero() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	if err := store.New(r.db.Conn(ctx)).LockRegistryExclusive(ctx); err != nil {
		return err
	}
	return store.New(r.db.Conn(ctx)).PlaceHold(ctx, store.PlaceHoldParams{
		SubjectKind: string(subject.Kind), OwnerModule: string(owner), SubjectID: strconv.FormatInt(subject.ID, 10),
		HolderKind: string(holder.Kind), HolderID: holder.ID,
		Until: pgtype.Timestamptz{Time: deadline.until.UTC(), Valid: !deadline.indefinite}, PlacedAt: r.now().UTC(),
	})
}

func (r *Registry) ReleaseSubjectExcept(ctx context.Context, subject Subject, kind HolderKind, keep []uuid.UUID) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	owner, ok := subject.owner()
	if !ok {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	if keep == nil {
		keep = []uuid.UUID{}
	}
	return store.New(r.db.Conn(ctx)).ReleaseSubjectExcept(ctx, store.ReleaseSubjectExceptParams{
		SubjectKind: string(subject.Kind), OwnerModule: string(owner), SubjectID: strconv.FormatInt(subject.ID, 10),
		HolderKind: string(kind), KeepHolderIds: keep,
	})
}

func (r *Registry) PeekHeldSubjects(ctx context.Context, kind SubjectKind, ids []int64, now time.Time, holders ...HolderKind) (map[int64]bool, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	owner, ok := Subject{Kind: kind, ID: 1}.owner()
	if !ok || now.IsZero() {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation query is invalid")
	}
	held := map[int64]bool{}
	if len(ids) == 0 {
		return held, nil
	}
	params := store.HeldSetParams{SubjectKind: string(kind), OwnerModule: string(owner), SubjectIds: make([]string, len(ids)), NowAt: now.UTC()}
	for i, id := range ids {
		params.SubjectIds[i] = strconv.FormatInt(id, 10)
	}
	for _, h := range holders {
		params.HolderKinds = append(params.HolderKinds, string(h))
	}
	rows, err := store.New(r.db.Conn(ctx)).HeldSet(ctx, params)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		id, err := strconv.ParseInt(row, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("preservation: subject id %q: %w", row, err)
		}
		held[id] = true
	}
	return held, nil
}

func (r *Registry) HeldPartiesForClearing(ctx context.Context, stores, accounts []int64) (map[int64]bool, map[int64]bool, error) {
	if err := r.lockForClearing(ctx); err != nil {
		return nil, nil, err
	}
	now := r.now().UTC()
	heldStores, err := r.PeekHeldSubjects(ctx, SubjectStore, stores, now)
	if err != nil {
		return nil, nil, err
	}
	heldAccounts, err := r.PeekHeldSubjects(ctx, SubjectAccount, accounts, now)
	if err != nil {
		return nil, nil, err
	}
	return heldStores, heldAccounts, nil
}

func (r *Registry) SetUntil(ctx context.Context, owner Owner, holder Holder, until time.Time) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) || until.IsZero() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	if err := store.New(r.db.Conn(ctx)).LockRegistryExclusive(ctx); err != nil {
		return err
	}
	return store.New(r.db.Conn(ctx)).SetHoldUntil(ctx, store.SetHoldUntilParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID, Until: pgtype.Timestamptz{Time: until.UTC(), Valid: true},
	})
}

func (r *Registry) ShortenUntil(ctx context.Context, owner Owner, holder Holder, until time.Time) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) || until.IsZero() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	return store.New(r.db.Conn(ctx)).ShortenHoldUntil(ctx, store.ShortenHoldUntilParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID, Until: pgtype.Timestamptz{Time: until.UTC(), Valid: true},
	})
}

func (r *Registry) SetIndefinite(ctx context.Context, owner Owner, holder Holder) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	if err := store.New(r.db.Conn(ctx)).LockRegistryExclusive(ctx); err != nil {
		return err
	}
	return store.New(r.db.Conn(ctx)).SetHoldIndefinite(ctx, store.SetHoldIndefiniteParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID,
	})
}

func (r *Registry) Release(ctx context.Context, owner Owner, holder Holder) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validOwner(owner) || !validHolder(holder) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	return store.New(r.db.Conn(ctx)).ReleaseHolder(ctx, store.ReleaseHolderParams{
		OwnerModule: string(owner), HolderKind: string(holder.Kind), HolderID: holder.ID,
	})
}

func (r *Registry) ReleaseSnapshots(ctx context.Context, owner Owner, ids []uuid.UUID) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	if !validSnapshotOwner(owner) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation hold is invalid")
	}
	if len(ids) == 0 {
		return nil
	}
	params := store.ReleaseSnapshotsParams{SubjectKind: string(SubjectEvidenceSnapshot), OwnerModule: string(owner), SubjectIds: make([]string, len(ids))}
	for i, id := range ids {
		params.SubjectIds[i] = id.String()
	}
	return db.BeforeCommit(ctx, func(ctx context.Context) error {
		return store.New(r.db.Conn(ctx)).ReleaseSnapshots(ctx, params)
	})
}

func (r *Registry) PeekHeldSet(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	if !validSnapshotOwner(owner) || now.IsZero() {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation query is invalid")
	}
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	params := store.HeldSetParams{SubjectKind: string(SubjectEvidenceSnapshot), OwnerModule: string(owner), SubjectIds: make([]string, len(ids)), NowAt: now.UTC()}
	for i, id := range ids {
		params.SubjectIds[i] = id.String()
	}
	rows, err := store.New(r.db.Conn(ctx)).HeldSet(ctx, params)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		if out[i], err = uuid.Parse(row); err != nil {
			return nil, fmt.Errorf("preservation: subject id %q: %w", row, err)
		}
	}
	return out, nil
}

func (r *Registry) UnheldForClearing(ctx context.Context, owner Owner, ids []uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	if err := r.lockForClearing(ctx); err != nil {
		return nil, err
	}
	held, err := r.PeekHeldSet(ctx, owner, ids, now)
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

func (r *Registry) lockForClearing(ctx context.Context) error {
	if err := r.requireTx(ctx); err != nil {
		return err
	}
	return store.New(r.db.Conn(ctx)).LockRegistryShared(ctx)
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
	return validSnapshotOwner(owner) || owner == OwnerIdentity
}

func SnapshotOwners() []Owner {
	return []Owner{OwnerSocial, OwnerIM, OwnerReview, OwnerBuyer, OwnerCatalog, OwnerSeller}
}

func validSnapshotOwner(owner Owner) bool { return slices.Contains(SnapshotOwners(), owner) }

func validHolder(holder Holder) bool {
	return holder.ID != uuid.Nil() && (holder.Kind == HolderMeasure || holder.Kind == HolderReportCase || holder.Kind == HolderAuthorityOrder || holder.Kind == HolderMatchReview || holder.Kind == HolderAppeal)
}
