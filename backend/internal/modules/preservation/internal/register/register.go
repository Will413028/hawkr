package register

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	ID   uuid.UUID
}

func Store(storeID ids.StoreID) Subject { return Subject{Kind: SubjectStore, ID: storeID.UUID()} }

func (s Subject) Store() (ids.StoreID, bool) {
	if s.Kind != SubjectStore {
		return ids.StoreID{}, false
	}
	return ids.From[ids.StoreID](s.ID), true
}

func Account(accountID ids.AccountID) Subject {
	return Subject{Kind: SubjectAccount, ID: accountID.UUID()}
}

func (s Subject) Account() (ids.AccountID, bool) {
	if s.Kind != SubjectAccount {
		return ids.AccountID{}, false
	}
	return ids.From[ids.AccountID](s.ID), true
}

func (s Subject) key() string {
	return s.ID.String()
}

func (s Subject) owner() (Owner, bool) {
	owner, ok := s.Kind.owner()
	switch s.Kind {
	case SubjectStore, SubjectAccount:
		return owner, ok && s.ID != uuid.Nil()
	case SubjectEvidenceSnapshot:
		return owner, ok
	default:
		return owner, ok
	}
}

func (k SubjectKind) owner() (Owner, bool) {
	switch k {
	case SubjectStore:
		return OwnerSeller, true
	case SubjectAccount:
		return OwnerIdentity, true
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
		SubjectKind: string(subject.Kind), OwnerModule: string(owner), SubjectID: subject.key(),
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
		SubjectKind: string(subject.Kind), OwnerModule: string(owner), SubjectID: subject.key(),
		HolderKind: string(kind), KeepHolderIds: keep,
	})
}

func (r *Registry) PeekHeldSubjects(ctx context.Context, subjects []Subject, now time.Time, holders ...HolderKind) (map[Subject]bool, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	if now.IsZero() {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation query is invalid")
	}
	held := map[Subject]bool{}
	if len(subjects) == 0 {
		return held, nil
	}
	kind := subjects[0].Kind
	owner, ok := kind.owner()
	if !ok {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation query is invalid")
	}
	byKey := make(map[string]Subject, len(subjects))
	params := store.HeldSetParams{SubjectKind: string(kind), OwnerModule: string(owner), SubjectIds: make([]string, len(subjects)), NowAt: now.UTC()}
	for i, subject := range subjects {
		if subject.Kind != kind {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "preservation query is invalid")
		}
		params.SubjectIds[i] = subject.key()
		byKey[params.SubjectIds[i]] = subject
	}
	for _, h := range holders {
		params.HolderKinds = append(params.HolderKinds, string(h))
	}
	rows, err := store.New(r.db.Conn(ctx)).HeldSet(ctx, params)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		subject, ok := byKey[row]
		if !ok {
			return nil, fmt.Errorf("preservation: unexpected subject id %q", row)
		}
		held[subject] = true
	}
	return held, nil
}

func (r *Registry) HeldPartiesForClearing(ctx context.Context, stores []ids.StoreID, accounts []ids.AccountID) (map[ids.StoreID]bool, map[ids.AccountID]bool, error) {
	if err := r.lockForClearing(ctx); err != nil {
		return nil, nil, err
	}
	now := r.now().UTC()
	storeSubjects := make([]Subject, len(stores))
	for i, id := range stores {
		storeSubjects[i] = Store(id)
	}
	accountSubjects := make([]Subject, len(accounts))
	for i, id := range accounts {
		accountSubjects[i] = Account(id)
	}
	heldStoreSubjects, err := r.PeekHeldSubjects(ctx, storeSubjects, now)
	if err != nil {
		return nil, nil, err
	}
	heldAccountSubjects, err := r.PeekHeldSubjects(ctx, accountSubjects, now)
	if err != nil {
		return nil, nil, err
	}
	heldStores := make(map[ids.StoreID]bool, len(heldStoreSubjects))
	for subject := range heldStoreSubjects {
		if id, ok := subject.Store(); ok {
			heldStores[id] = true
		}
	}
	heldAccounts := make(map[ids.AccountID]bool, len(heldAccountSubjects))
	for subject := range heldAccountSubjects {
		if id, ok := subject.Account(); ok {
			heldAccounts[id] = true
		}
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
