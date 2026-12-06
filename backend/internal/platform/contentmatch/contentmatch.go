package contentmatch

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "contentmatch"

const linkedIDCleanupBatchSize = 1000

var ErrCalendarCoverage = errors.New("contentmatch: business calendar does not cover the review deadline")

type Module struct {
	db       *db.DB
	calendar *bizcalendar.Store
	now      func() time.Time
	newID    func() uuid.UUID
}

type Registration struct {
	ID               uuid.UUID
	MeasureID        uuid.UUID
	RootMeasureID    uuid.UUID
	ApplicableKinds  []contentkind.Kind
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	OwnerAccountID   int64
	LinkedAccountIDs []int64
	Fingerprint      pdq.Hash
	Quality          int16
	Title            string
	EndsAt           *time.Time
	CreatedAt        time.Time
}

type Candidate struct {
	ID             uuid.UUID
	MeasureID      uuid.UUID
	RootMeasureID  uuid.UUID
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID int64
	Fingerprint    pdq.Hash
	Quality        int16
	Title          string
	EndsAt         *time.Time
}

type MatchEventInput struct {
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID int64
	Entry          Candidate
	PDQDistance    int16
	TitleJaccard   float64
	CreatedAt      time.Time
}

type MatchEvent struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	OwnerAccountID   int64
	BankEntryID      uuid.UUID
	EntryMeasureID   uuid.UUID
	RootMeasureID    uuid.UUID
	EntryContentKind contentkind.Kind
	EntryContentID   uuid.UUID
	PDQDistance      int16
	TitleJaccard     float64
}

type ReviewInput struct {
	BankEntryID    uuid.UUID
	ContentKind    contentkind.Kind
	ContentID      uuid.UUID
	OwnerAccountID int64
	PDQDistance    int16
	TitleJaccard   float64
	CreatedAt      time.Time
}

type Review struct {
	ID              uuid.UUID
	BankEntryID     *uuid.UUID
	ContentKind     contentkind.Kind
	ContentID       uuid.UUID
	OwnerAccountID  int64
	PDQDistance     int16
	TitleJaccard    float64
	DueAt           time.Time
	Status          ReviewStatus
	CreatedAt       time.Time
	ClosedAt        *time.Time
	ClosedByAdminID *int64
	ResolutionCause *ReviewResolutionCause
}

type ReviewStatus string

const (
	ReviewOpen      ReviewStatus = "OPEN"
	ReviewReleased  ReviewStatus = "RELEASED"
	ReviewConfirmed ReviewStatus = "CONFIRMED"
)

type ReviewResolutionCause string

const ReviewResolutionBankEntryRevoked ReviewResolutionCause = "BANK_ENTRY_REVOKED"

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func New(database *db.DB, calendar *bizcalendar.Store, now func() time.Time, newID func() uuid.UUID) *Module {
	if database == nil || calendar == nil || now == nil || newID == nil {
		panic("contentmatch: missing dependency")
	}
	return &Module{db: database, calendar: calendar, now: now, newID: newID}
}

func (m *Module) Register(ctx context.Context, q db.DBTX, in Registration) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("contentmatch: registration requires the caller's transaction")
	}
	if q == nil || in.ID == uuid.Nil() || in.MeasureID == uuid.Nil() || in.RootMeasureID == uuid.Nil() || in.ContentID == uuid.Nil() || in.OwnerAccountID <= 0 || !validContentKind(in.ContentKind) || in.Quality < 50 || in.Quality > 100 || in.CreatedAt.IsZero() {
		return errors.New("contentmatch: invalid bank registration")
	}
	applicableKinds := slices.Clone(in.ApplicableKinds)
	for _, kind := range applicableKinds {
		if !validContentKind(kind) {
			return errors.New("contentmatch: invalid applicable content kind")
		}
	}
	applicableKinds = append(applicableKinds, in.ContentKind)
	slices.Sort(applicableKinds)
	applicableKinds = slices.Compact(applicableKinds)
	linkedIDs := slices.Clone(in.LinkedAccountIDs)
	if linkedIDs == nil {
		linkedIDs = []int64{}
	}
	for _, id := range linkedIDs {
		if id <= 0 {
			return errors.New("contentmatch: linked account ID must be positive")
		}
	}
	linkedIDs = slices.DeleteFunc(linkedIDs, func(id int64) bool { return id == in.OwnerAccountID })
	slices.Sort(linkedIDs)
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
	return store.RegisterBankEntry(ctx, q, store.RegisterBankEntryParams{
		ID: in.ID, MeasureID: in.MeasureID, RootMeasureID: in.RootMeasureID, ApplicableKinds: applicableValues, ContentKind: string(in.ContentKind), ContentID: in.ContentID,
		OwnerAccountID: in.OwnerAccountID, LinkedAccountIDs: linkedIDs, PDQHash: in.Fingerprint[:],
		PDQQuality: in.Quality, Title: in.Title, EndsAt: in.EndsAt, CreatedAt: createdAt,
	})
}

func (m *Module) UpdateMeasureEndsAt(ctx context.Context, q db.DBTX, measureID uuid.UUID, revision int32, endsAt *time.Time) (int64, error) {
	if err := requireWrite(ctx, q); err != nil {
		return 0, err
	}
	if measureID == uuid.Nil() || revision < 1 {
		return 0, errors.New("contentmatch: invalid measure revision")
	}
	if endsAt != nil {
		utc := endsAt.UTC()
		endsAt = &utc
	}
	return store.UpdateMeasureEndsAt(ctx, q, measureID, revision, endsAt)
}

func (m *Module) EndMeasure(ctx context.Context, q db.DBTX, measureID uuid.UUID, occurredAt time.Time) (int64, error) {
	if err := requireWrite(ctx, q); err != nil {
		return 0, err
	}
	if measureID == uuid.Nil() || occurredAt.IsZero() {
		return 0, errors.New("contentmatch: invalid measure end")
	}
	return store.EndMeasureEntries(ctx, q, measureID, occurredAt.UTC())
}

func (m *Module) RevokeMeasure(ctx context.Context, q db.DBTX, measureID uuid.UUID, occurredAt time.Time) (int64, error) {
	if err := requireWrite(ctx, q); err != nil {
		return 0, err
	}
	if measureID == uuid.Nil() || occurredAt.IsZero() {
		return 0, errors.New("contentmatch: invalid measure ID")
	}
	return store.RevokeMeasureEntries(ctx, q, measureID, occurredAt.UTC())
}

func (m *Module) Candidates(ctx context.Context, q db.DBTX, at time.Time, accountID int64, kind contentkind.Kind) ([]Candidate, error) {
	if q == nil || at.IsZero() || accountID <= 0 || !validContentKind(kind) {
		return nil, errors.New("contentmatch: invalid candidate query")
	}
	rows, err := store.CandidateBankEntries(ctx, q, at.UTC(), accountID, string(kind))
	if err != nil {
		return nil, err
	}
	result := make([]Candidate, len(rows))
	for i, row := range rows {
		if len(row.PDQHash) != 32 {
			return nil, fmt.Errorf("contentmatch: bank entry %s has invalid PDQ hash length", row.ID)
		}
		var hash pdq.Hash
		copy(hash[:], row.PDQHash)
		result[i] = Candidate{
			ID: row.ID, MeasureID: row.MeasureID, RootMeasureID: row.RootMeasureID, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID,
			OwnerAccountID: row.OwnerAccountID, Fingerprint: hash, Quality: row.PDQQuality, Title: row.Title, EndsAt: row.EndsAt,
		}
	}
	return result, nil
}

func (m *Module) RecordMatchEvent(ctx context.Context, q db.DBTX, in MatchEventInput) (MatchEvent, error) {
	if err := requireWrite(ctx, q); err != nil {
		return MatchEvent{}, err
	}
	if !validContentKind(in.ContentKind) || in.ContentID == uuid.Nil() || in.OwnerAccountID <= 0 || in.Entry.ID == uuid.Nil() || in.Entry.MeasureID == uuid.Nil() || in.Entry.RootMeasureID == uuid.Nil() || in.Entry.ContentID == uuid.Nil() || !validContentKind(in.Entry.ContentKind) || in.PDQDistance < 0 || in.PDQDistance > 256 || math.IsNaN(in.TitleJaccard) || in.TitleJaccard < 0 || in.TitleJaccard > 1 || in.CreatedAt.IsZero() {
		return MatchEvent{}, errors.New("contentmatch: invalid match event")
	}
	event := MatchEvent{
		ID: m.newID(), CreatedAt: in.CreatedAt.UTC(), ContentKind: in.ContentKind, ContentID: in.ContentID,
		OwnerAccountID: in.OwnerAccountID, BankEntryID: in.Entry.ID, EntryMeasureID: in.Entry.MeasureID,
		RootMeasureID: in.Entry.RootMeasureID, EntryContentKind: in.Entry.ContentKind, EntryContentID: in.Entry.ContentID,
		PDQDistance: in.PDQDistance, TitleJaccard: in.TitleJaccard,
	}
	if event.ID == uuid.Nil() {
		return MatchEvent{}, errors.New("contentmatch: match event ID is required")
	}
	if err := store.InsertMatchEvent(ctx, q, store.InsertMatchEventParams{
		ID: event.ID, CreatedAt: event.CreatedAt, ContentKind: string(event.ContentKind), ContentID: event.ContentID,
		OwnerAccountID: event.OwnerAccountID, BankEntryID: event.BankEntryID, EntryMeasureID: event.EntryMeasureID,
		RootMeasureID: event.RootMeasureID, EntryContentKind: string(event.EntryContentKind), EntryContentID: event.EntryContentID,
		PDQDistance: event.PDQDistance, TitleJaccard: event.TitleJaccard,
	}); err != nil {
		return MatchEvent{}, err
	}
	return event, nil
}

func (m *Module) MatchEventsByEntryMeasure(ctx context.Context, q db.DBTX, measureID uuid.UUID) ([]MatchEvent, error) {
	if q == nil || measureID == uuid.Nil() {
		return nil, errors.New("contentmatch: invalid match event query")
	}
	rows, err := store.MatchEventsByEntryMeasure(ctx, q, measureID)
	if err != nil {
		return nil, err
	}
	result := make([]MatchEvent, len(rows))
	for i, row := range rows {
		result[i] = MatchEvent{
			ID: row.ID, CreatedAt: row.CreatedAt, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID,
			OwnerAccountID: row.OwnerAccountID, BankEntryID: row.BankEntryID, EntryMeasureID: row.EntryMeasureID,
			RootMeasureID: row.RootMeasureID, EntryContentKind: contentkind.Kind(row.EntryContentKind), EntryContentID: row.EntryContentID,
			PDQDistance: row.PDQDistance, TitleJaccard: row.TitleJaccard,
		}
	}
	return result, nil
}

func (m *Module) OpenReview(ctx context.Context, q db.DBTX, in ReviewInput) (Review, error) {
	if err := requireWrite(ctx, q); err != nil {
		return Review{}, err
	}
	if in.BankEntryID == uuid.Nil() || in.ContentID == uuid.Nil() || in.OwnerAccountID <= 0 || !validContentKind(in.ContentKind) || in.PDQDistance < 0 || in.PDQDistance > 256 || math.IsNaN(in.TitleJaccard) || in.TitleJaccard < 0 || in.TitleJaccard > 1 || in.CreatedAt.IsZero() {
		return Review{}, errors.New("contentmatch: invalid review")
	}
	createdAt := in.CreatedAt.UTC()
	calendar, err := m.calendar.Load(ctx)
	if err != nil {
		return Review{}, fmt.Errorf("contentmatch: load business calendar: %w", err)
	}
	dueAt, ok := calendar.AddBusinessDays(createdAt, 2)
	if !ok {
		return Review{}, ErrCalendarCoverage
	}
	review := Review{
		ID: m.newID(), ContentKind: in.ContentKind, ContentID: in.ContentID,
		OwnerAccountID: in.OwnerAccountID, PDQDistance: in.PDQDistance, TitleJaccard: in.TitleJaccard,
		DueAt: dueAt.UTC(), Status: ReviewOpen, CreatedAt: createdAt,
	}
	bankEntryID := in.BankEntryID
	review.BankEntryID = &bankEntryID
	if review.ID == uuid.Nil() {
		return Review{}, errors.New("contentmatch: review ID is required")
	}
	if err := store.InsertMatchReview(ctx, q, store.InsertMatchReviewParams{
		ID: review.ID, BankEntryID: in.BankEntryID, ContentKind: string(review.ContentKind), ContentID: review.ContentID,
		OwnerAccountID: review.OwnerAccountID, PDQDistance: review.PDQDistance, TitleJaccard: review.TitleJaccard,
		DueAt: review.DueAt, CreatedAt: review.CreatedAt,
	}); err != nil {
		return Review{}, err
	}
	return review, nil
}

func (m *Module) CleanupExpired(ctx context.Context) (int64, error) {
	var changed int64
	at := m.now().UTC()
	err := m.db.InTx(ctx, func(ctx context.Context) error {
		q := m.db.Conn(ctx)
		cleared, err := store.ClearEndedLinkedAccounts(ctx, q, at, linkedIDCleanupBatchSize)
		if err != nil {
			return err
		}
		deleted, err := store.DeleteExpiredBankEntries(ctx, q, at, linkedIDCleanupBatchSize)
		if err != nil {
			return err
		}
		changed = cleared + deleted
		return nil
	})
	return changed, err
}

func (m *Module) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &cleanupWorker{module: m})
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(15*time.Minute),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: "contentmatch.cleanup_expired_bank_entries", RunOnStart: true},
	)}
}

func validContentKind(kind contentkind.Kind) bool {
	return kind == contentkind.Product || kind == contentkind.Post
}

func requireWrite(ctx context.Context, q db.DBTX) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("contentmatch: write requires the caller's transaction")
	}
	if q == nil {
		return errors.New("contentmatch: query interface is required")
	}
	return nil
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "contentmatch.cleanup_expired_bank_entries" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(15 * time.Minute) }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	module *Module
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	_, err := w.module.CleanupExpired(ctx)
	return err
}

func (w *cleanupWorker) Timeout(*river.Job[CleanupArgs]) time.Duration { return 5 * time.Minute }
