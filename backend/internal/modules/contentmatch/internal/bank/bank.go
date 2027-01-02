package bank

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

const linkedIDCleanupBatchSize = 1000

type Deps struct {
	DB    *db.DB
	Now   func() time.Time
	NewID func() uuid.UUID
}

type Service struct {
	db    *db.DB
	now   func() time.Time
	newID func() uuid.UUID
}

func New(d Deps) *Service {
	return &Service{db: d.DB, now: d.Now, newID: d.NewID}
}

func (s *Service) queries(ctx context.Context) *store.Queries {
	return store.New(s.db.Conn(ctx))
}

func (s *Service) Register(ctx context.Context, in model.Registration) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("contentmatch: registration requires the caller's transaction")
	}
	if in.ID.IsZero() || in.MeasureID.IsZero() || in.RootMeasureID.IsZero() || in.ContentID == uuid.Nil() || in.SnapshotID == uuid.Nil() || in.AssetID.IsZero() || in.OwnerAccountID.IsZero() || !model.ValidContentKind(in.ContentKind) || in.Quality < pdq.MinUsableQuality || in.Quality > 100 || in.CreatedAt.IsZero() {
		return errors.New("contentmatch: invalid bank registration")
	}
	applicableKinds := slices.Clone(in.ApplicableKinds)
	for _, kind := range applicableKinds {
		if !model.ValidContentKind(kind) {
			return errors.New("contentmatch: invalid applicable content kind")
		}
	}
	applicableKinds = append(applicableKinds, in.ContentKind)
	slices.Sort(applicableKinds)
	applicableKinds = slices.Compact(applicableKinds)
	linkedIDs := slices.Clone(in.LinkedAccountIDs)
	if linkedIDs == nil {
		linkedIDs = []ids.AccountID{}
	}
	for _, id := range linkedIDs {
		if id.IsZero() {
			return errors.New("contentmatch: linked account ID must be positive")
		}
	}
	linkedIDs = slices.DeleteFunc(linkedIDs, func(id ids.AccountID) bool { return id == in.OwnerAccountID })
	slices.SortFunc(linkedIDs, ids.AccountID.Compare)
	linkedIDs = slices.Compact(linkedIDs)
	applicableValues := make([]string, len(applicableKinds))
	for i, kind := range applicableKinds {
		applicableValues[i] = string(kind)
	}
	createdAt := in.CreatedAt.UTC()
	if in.EndsAt != nil {
		endsAt := in.EndsAt.UTC()
		in.EndsAt = &endsAt
	}
	return s.queries(ctx).RegisterBankEntry(ctx, store.RegisterBankEntryParams{
		ID: in.ID, MeasureID: in.MeasureID, RootMeasureID: in.RootMeasureID, ApplicableKinds: applicableValues, ContentKind: string(in.ContentKind), ContentID: in.ContentID,
		OwnerAccountID: in.OwnerAccountID, LinkedAccountIds: linkedIDs, PdqHash: in.Fingerprint[:],
		PdqQuality: in.Quality, Title: in.Title, EndsAt: in.EndsAt, CreatedAt: createdAt, SnapshotID: in.SnapshotID, AssetID: in.AssetID,
	})
}

func (s *Service) UpdateMeasureEndsAt(ctx context.Context, measureID ids.MeasureID, revision int32, endsAt *time.Time) (int64, error) {
	if err := requireWrite(ctx); err != nil {
		return 0, err
	}
	if measureID.IsZero() || revision < 1 {
		return 0, errors.New("contentmatch: invalid measure revision")
	}
	if endsAt != nil {
		utc := endsAt.UTC()
		endsAt = &utc
	}
	return s.queries(ctx).UpdateMeasureEndsAt(ctx, store.UpdateMeasureEndsAtParams{EndsAt: endsAt, Revision: revision, MeasureID: measureID})
}

func (s *Service) EndMeasure(ctx context.Context, measureID ids.MeasureID, occurredAt time.Time) (int64, error) {
	if err := requireWrite(ctx); err != nil {
		return 0, err
	}
	if measureID.IsZero() || occurredAt.IsZero() {
		return 0, errors.New("contentmatch: invalid measure end")
	}
	return s.queries(ctx).EndMeasureEntries(ctx, store.EndMeasureEntriesParams{OccurredAt: occurredAt.UTC(), MeasureID: measureID})
}

func (s *Service) RevokeMeasure(ctx context.Context, measureID ids.MeasureID) (int64, error) {
	if err := requireWrite(ctx); err != nil {
		return 0, err
	}
	if measureID.IsZero() {
		return 0, errors.New("contentmatch: invalid measure ID")
	}
	return s.queries(ctx).RevokeMeasureEntries(ctx, measureID)
}

func (s *Service) Candidates(ctx context.Context, at time.Time, accountID ids.AccountID, kind contentkind.Kind, onlyMeasureID ids.MeasureID) ([]model.Candidate, error) {
	if at.IsZero() || accountID.IsZero() || !model.ValidContentKind(kind) {
		return nil, errors.New("contentmatch: invalid candidate query")
	}
	var only *ids.MeasureID
	if !onlyMeasureID.IsZero() {
		only = &onlyMeasureID
	}
	rows, err := s.queries(ctx).CandidateBankEntries(ctx, store.CandidateBankEntriesParams{AccountID: accountID.UUID(), Kind: string(kind), At: at.UTC(), OnlyMeasureID: ids.UUIDPtr(only)})
	if err != nil {
		return nil, err
	}
	result := make([]model.Candidate, len(rows))
	for i, row := range rows {
		if len(row.PdqHash) != 32 {
			return nil, fmt.Errorf("contentmatch: bank entry %s has invalid PDQ hash length", row.ID)
		}
		var hash pdq.Hash
		copy(hash[:], row.PdqHash)
		result[i] = model.Candidate{
			ID: row.ID, MeasureID: row.MeasureID, RootMeasureID: row.RootMeasureID, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID,
			OwnerAccountID: row.OwnerAccountID, Fingerprint: hash, Quality: row.PdqQuality, EndsAt: row.EndsAt,
		}
	}
	return result, nil
}

func (s *Service) Titles(ctx context.Context, entryIDs []ids.BankEntryID) (map[ids.BankEntryID]string, error) {
	rows, err := s.queries(ctx).BankEntryTitles(ctx, ids.UUIDs(entryIDs))
	if err != nil {
		return nil, err
	}
	titles := make(map[ids.BankEntryID]string, len(rows))
	for _, row := range rows {
		titles[row.ID] = row.Title
	}
	return titles, nil
}

func (s *Service) RecordMatchEvent(ctx context.Context, in model.MatchEventInput) (model.MatchEvent, error) {
	if err := requireWrite(ctx); err != nil {
		return model.MatchEvent{}, err
	}
	if !model.ValidContentKind(in.ContentKind) || in.ContentID == uuid.Nil() || in.Identity == "" || in.OwnerAccountID.IsZero() || in.Entry.ID.IsZero() || in.Entry.MeasureID.IsZero() || in.Entry.RootMeasureID.IsZero() || in.Entry.ContentID == uuid.Nil() || !model.ValidContentKind(in.Entry.ContentKind) || in.PDQDistance < 0 || in.PDQDistance > 256 || math.IsNaN(in.TitleJaccard) || in.TitleJaccard < 0 || in.TitleJaccard > 1 || in.ContentAssetID.IsZero() || in.CreatedAt.IsZero() {
		return model.MatchEvent{}, errors.New("contentmatch: invalid match event")
	}
	event := model.MatchEvent{
		ID: ids.New[ids.MatchEventID](s.newID), CreatedAt: in.CreatedAt.UTC(), ContentKind: in.ContentKind, ContentID: in.ContentID, Identity: in.Identity,
		OwnerAccountID: in.OwnerAccountID, BankEntryID: in.Entry.ID, EntryMeasureID: in.Entry.MeasureID,
		RootMeasureID: in.Entry.RootMeasureID, EntryContentKind: in.Entry.ContentKind, EntryContentID: in.Entry.ContentID,
		PDQDistance: in.PDQDistance, TitleJaccard: in.TitleJaccard, ContentAssetID: in.ContentAssetID, EntryFingerprint: in.Entry.Fingerprint,
	}
	if event.ID.IsZero() {
		return model.MatchEvent{}, errors.New("contentmatch: match event ID is required")
	}
	if err := s.queries(ctx).InsertMatchEvent(ctx, store.InsertMatchEventParams{
		ContentAssetID: event.ContentAssetID,
		ID:             event.ID, CreatedAt: event.CreatedAt, ContentKind: string(event.ContentKind), ContentID: event.ContentID, ContentIdentity: event.Identity,
		OwnerAccountID: event.OwnerAccountID, BankEntryID: event.BankEntryID, EntryMeasureID: event.EntryMeasureID,
		RootMeasureID: event.RootMeasureID, EntryContentKind: string(event.EntryContentKind), EntryContentID: event.EntryContentID,
		PdqDistance: event.PDQDistance, TitleJaccard: event.TitleJaccard, EntryPdqHash: event.EntryFingerprint[:],
	}); err != nil {
		return model.MatchEvent{}, err
	}
	return event, nil
}

func (s *Service) MatchEventsByEntryMeasure(ctx context.Context, measureID ids.MeasureID) ([]model.MatchEvent, error) {
	if measureID.IsZero() {
		return nil, errors.New("contentmatch: invalid match event query")
	}
	rows, err := s.queries(ctx).MatchEventsByEntryMeasure(ctx, measureID)
	if err != nil {
		return nil, err
	}
	result := make([]model.MatchEvent, len(rows))
	for i, row := range rows {
		result[i] = model.MatchEvent{
			ID: row.ID, CreatedAt: row.CreatedAt, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, Identity: row.ContentIdentity,
			OwnerAccountID: row.OwnerAccountID, BankEntryID: row.BankEntryID, EntryMeasureID: row.EntryMeasureID,
			RootMeasureID: row.RootMeasureID, EntryContentKind: contentkind.Kind(row.EntryContentKind), EntryContentID: row.EntryContentID,
			PDQDistance: row.PdqDistance, TitleJaccard: row.TitleJaccard, ContentAssetID: row.ContentAssetID, EntryFingerprint: fingerprint(row.EntryPdqHash),
		}
	}
	return result, nil
}

func (s *Service) MatchEventByID(ctx context.Context, id ids.MatchEventID) (model.MatchEvent, error) {
	if id.IsZero() {
		return model.MatchEvent{}, errors.New("contentmatch: invalid match event query")
	}
	row, err := s.queries(ctx).MatchEventByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.MatchEvent{}, model.ErrMatchEventNotFound
	}
	if err != nil {
		return model.MatchEvent{}, err
	}
	return model.MatchEvent{
		ID: row.ID, CreatedAt: row.CreatedAt, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, Identity: row.ContentIdentity,
		OwnerAccountID: row.OwnerAccountID, BankEntryID: row.BankEntryID, EntryMeasureID: row.EntryMeasureID,
		RootMeasureID: row.RootMeasureID, EntryContentKind: contentkind.Kind(row.EntryContentKind), EntryContentID: row.EntryContentID,
		PDQDistance: row.PdqDistance, TitleJaccard: row.TitleJaccard, ContentAssetID: row.ContentAssetID, EntryFingerprint: fingerprint(row.EntryPdqHash),
	}, nil
}

func (s *Service) CleanupExpired(ctx context.Context) (int64, error) {
	var changed int64
	at := s.now().UTC()
	err := s.db.InTx(ctx, func(ctx context.Context) error {
		q := s.queries(ctx)
		cleared, err := q.ClearEndedLinkedAccounts(ctx, store.ClearEndedLinkedAccountsParams{At: at, BatchSize: linkedIDCleanupBatchSize})
		if err != nil {
			return err
		}
		deleted, err := q.DeleteExpiredBankEntries(ctx, store.DeleteExpiredBankEntriesParams{At: at, BatchSize: linkedIDCleanupBatchSize})
		if err != nil {
			return err
		}
		orphaned, err := q.DeleteOrphanedMatchReleases(ctx, linkedIDCleanupBatchSize)
		if err != nil {
			return err
		}
		changed = cleared + deleted + orphaned
		return nil
	})
	return changed, err
}

func (s *Service) RecordRelease(ctx context.Context, matchEventID ids.MatchEventID) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	if matchEventID.IsZero() {
		return errors.New("contentmatch: invalid match release")
	}
	return s.queries(ctx).InsertMatchRelease(ctx, matchEventID)
}

func (s *Service) ReleasedSamples(ctx context.Context, kind contentkind.Kind, contentID uuid.UUID, identity string) ([]ids.BankEntryID, error) {
	ids, err := s.queries(ctx).ReleasedSamples(ctx, store.ReleasedSamplesParams{ContentKind: string(kind), ContentID: contentID, ContentIdentity: identity})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return ids, err
}

func (s *Service) AlignContentSamples(ctx context.Context, measureID ids.MeasureID, kind contentkind.Kind, contentID uuid.UUID, keep []pdq.Hash, applicable []contentkind.Kind) (model.SampleAlignment, error) {
	var alignment model.SampleAlignment
	if err := requireWrite(ctx); err != nil {
		return alignment, err
	}
	if measureID.IsZero() || contentID == uuid.Nil() || !model.ValidContentKind(kind) {
		return alignment, errors.New("contentmatch: invalid sample alignment")
	}
	kinds, err := applicableKinds(kind, applicable)
	if err != nil {
		return alignment, err
	}
	hashes := make([][]byte, len(keep))
	for i := range keep {
		hashes[i] = keep[i][:]
	}
	q := s.queries(ctx)
	if err := q.DropContentEntries(ctx, store.DropContentEntriesParams{MeasureID: measureID, ContentKind: string(kind), ContentID: contentID, KeptHashes: hashes}); err != nil {
		return alignment, err
	}
	rows, err := q.ContentEntries(ctx, store.ContentEntriesParams{MeasureID: measureID, ContentKind: string(kind), ContentID: contentID})
	if err != nil || len(rows) == 0 {
		return alignment, err
	}
	for _, row := range rows {
		var hash pdq.Hash
		copy(hash[:], row.PdqHash)
		alignment.Retained = append(alignment.Retained, hash)
		alignment.Reenabled = alignment.Reenabled || row.DisabledAt != nil
		alignment.Widened = alignment.Widened || slices.ContainsFunc(kinds, func(k string) bool { return !slices.Contains(row.ApplicableKinds, k) })
	}
	return alignment, q.SetContentEntryKinds(ctx, store.SetContentEntryKindsParams{ApplicableKinds: kinds, MeasureID: measureID, ContentKind: string(kind), ContentID: contentID})
}

func (s *Service) SampleActive(ctx context.Context, entryID ids.BankEntryID) (bool, error) {
	return s.queries(ctx).BankEntryActive(ctx, entryID)
}

func applicableKinds(own contentkind.Kind, declared []contentkind.Kind) ([]string, error) {
	kinds := []string{string(own)}
	for _, kind := range declared {
		if !model.ValidContentKind(kind) {
			return nil, errors.New("contentmatch: invalid applicable content kind")
		}
		kinds = append(kinds, string(kind))
	}
	slices.Sort(kinds)
	return slices.Compact(kinds), nil
}

func (s *Service) SampleScope(ctx context.Context, measureID ids.MeasureID) (model.SampleScope, error) {
	var scope model.SampleScope
	if measureID.IsZero() {
		return scope, errors.New("contentmatch: invalid sample query")
	}
	rows, err := s.queries(ctx).MeasureSamples(ctx, measureID)
	if err != nil {
		return scope, err
	}
	for _, row := range rows {
		scope.AccountIDs = append(append(scope.AccountIDs, row.OwnerAccountID), row.LinkedAccountIds...)
		for _, kind := range row.ApplicableKinds {
			scope.Kinds = append(scope.Kinds, contentkind.Kind(kind))
		}
	}
	slices.SortFunc(scope.AccountIDs, ids.AccountID.Compare)
	scope.AccountIDs = slices.Compact(scope.AccountIDs)
	slices.Sort(scope.Kinds)
	scope.Kinds = slices.Compact(scope.Kinds)
	return scope, nil
}

func fingerprint(raw []byte) pdq.Hash {
	var hash pdq.Hash
	copy(hash[:], raw)
	return hash
}

func requireWrite(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("contentmatch: write requires the caller's transaction")
	}
	return nil
}
