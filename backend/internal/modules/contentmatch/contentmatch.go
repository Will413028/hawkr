package contentmatch

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/bank"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "contentmatch"

var ErrMatchEventNotFound = model.ErrMatchEventNotFound

type Registration = model.Registration

type Candidate = model.Candidate

type MatchEventInput = model.MatchEventInput

type MatchEvent = model.MatchEvent

type SampleScope = model.SampleScope

type SampleAlignment = model.SampleAlignment

type Sample = model.Sample

type SameImageSamples = model.SameImageSamples

type Clearance = model.Clearance

type PriorClearance = model.PriorClearance

type Deps struct {
	DB    *db.DB
	Now   func() time.Time
	NewID func() uuid.UUID
}

type Module struct {
	bank *bank.Service
	now  func() time.Time
}

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func New(d Deps) *Module {
	required.Deps("contentmatch.New", map[string]bool{"DB": d.DB == nil, "Now": d.Now == nil, "NewID": d.NewID == nil})
	return &Module{bank: bank.New(bank.Deps{DB: d.DB, Now: d.Now, NewID: d.NewID}), now: d.Now}
}

func (m *Module) Register(ctx context.Context, in Registration) error {
	return m.bank.Register(ctx, in)
}

func (m *Module) UpdateMeasureEndsAt(ctx context.Context, measureID ids.MeasureID, revision int32, endsAt *time.Time) (int64, error) {
	return m.bank.UpdateMeasureEndsAt(ctx, measureID, revision, endsAt)
}

func (m *Module) EndMeasure(ctx context.Context, measureID ids.MeasureID, occurredAt time.Time) (int64, error) {
	return m.bank.EndMeasure(ctx, measureID, occurredAt)
}

func (m *Module) RevokeMeasure(ctx context.Context, measureID ids.MeasureID) (int64, error) {
	return m.bank.RevokeMeasure(ctx, measureID)
}

func (m *Module) MatchesHigh(ctx context.Context, content Content) (bool, error) {
	near, err := m.near(ctx, content, ids.MeasureID{}, nil)
	return closest(near) <= maxHighDistance, err
}

func (m *Module) Match(ctx context.Context, content Content, onlyMeasureID ids.MeasureID, excluded ...ids.BankEntryID) (MatchHit, bool, error) {
	near, err := m.near(ctx, content, onlyMeasureID, excluded)
	if err != nil || len(near) == 0 {
		return MatchHit{}, false, err
	}
	contenders := decidedByTitle(near)
	ids := make([]ids.BankEntryID, len(contenders))
	for i, hit := range contenders {
		ids[i] = hit.Candidate.ID
	}
	titles, err := m.bank.Titles(ctx, ids)
	if err != nil {
		return MatchHit{}, false, err
	}
	for i := range contenders {
		contenders[i].Candidate.Title = titles[contenders[i].Candidate.ID]
	}
	hit, ok := bestMatch(contenders, content.Title)
	return hit, ok, nil
}

func (m *Module) near(ctx context.Context, content Content, onlyMeasureID ids.MeasureID, excluded []ids.BankEntryID) ([]MatchHit, error) {
	if len(usableFingerprints(content.Fingerprints)) == 0 {
		return nil, nil
	}
	candidates, err := m.bank.Candidates(ctx, m.now(), content.AccountID, content.Kind, onlyMeasureID)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	released, err := m.bank.ReleasedSamples(ctx, content.Kind, content.ID, content.Identity)
	if err != nil {
		return nil, err
	}
	return withinReview(withoutReleased(candidates, slices.Concat(released, excluded)), content.Fingerprints), nil
}

func (m *Module) RecordRelease(ctx context.Context, matchEventID ids.MatchEventID) error {
	return m.bank.RecordRelease(ctx, matchEventID)
}

func (m *Module) AlignContentSamples(ctx context.Context, measureID ids.MeasureID, kind contentkind.Kind, contentID uuid.UUID, keep []pdq.Hash, applicable []contentkind.Kind) (SampleAlignment, error) {
	return m.bank.AlignContentSamples(ctx, measureID, kind, contentID, keep, applicable)
}

func (m *Module) SampleActive(ctx context.Context, entryID ids.BankEntryID) (bool, error) {
	return m.bank.SampleActive(ctx, entryID)
}

func (m *Module) SameImageSamples(ctx context.Context, event MatchEvent, fallbackAccounts []ids.AccountID) (SameImageSamples, error) {
	accounts, err := m.bank.HitScope(ctx, event.BankEntryID, fallbackAccounts)
	if err != nil {
		return SameImageSamples{}, err
	}
	samples, err := m.bank.EnabledSamplesOfAccounts(ctx, accounts)
	if err != nil {
		return SameImageSamples{}, err
	}
	samples = slices.DeleteFunc(samples, func(s Sample) bool { return !SameImage(event.EntryFingerprint, s.Fingerprint) })
	return SameImageSamples{Basis: event.EntryFingerprint, AccountIDs: accounts, Samples: samples}, nil
}

func (m *Module) SamplesDisabledBy(ctx context.Context, correctionID ids.MatchCorrectionID) ([]Sample, error) {
	return m.bank.SamplesDisabledBy(ctx, correctionID)
}

func (m *Module) SampleIDsOfMeasures(ctx context.Context, measureIDs []ids.MeasureID) ([]ids.BankEntryID, error) {
	return m.bank.SampleIDsOfMeasures(ctx, measureIDs)
}

func (m *Module) DisableSamples(ctx context.Context, ids []ids.BankEntryID, correctionID ids.MatchCorrectionID) (int64, error) {
	return m.bank.DisableSamples(ctx, ids, correctionID)
}

func (m *Module) EnableSamples(ctx context.Context, correctionID ids.MatchCorrectionID) ([]ids.MeasureID, error) {
	return m.bank.EnableSamples(ctx, correctionID)
}

func (m *Module) RecordClearance(ctx context.Context, in Clearance) error {
	return m.bank.RecordClearance(ctx, in)
}

func (m *Module) WithdrawClearance(ctx context.Context, id ids.ImageClearanceID, adminID ids.AdminID) error {
	return m.bank.WithdrawClearance(ctx, id, adminID)
}

func (m *Module) PriorClearances(ctx context.Context, accountID ids.AccountID) ([]PriorClearance, error) {
	return m.bank.PriorClearances(ctx, accountID)
}

func (m *Module) ContentsAffectedBy(ctx context.Context, entryIDs []ids.BankEntryID, after contentkind.ContentRef, limit int32) ([]contentkind.ContentRef, error) {
	return m.bank.ContentsAffectedBy(ctx, entryIDs, after, limit)
}

func (m *Module) DisabledSamplesOfContent(ctx context.Context, measureID ids.MeasureID, ref contentkind.ContentRef) ([]Sample, error) {
	return m.bank.DisabledSamplesOfContent(ctx, measureID, ref)
}

func (m *Module) SampleScope(ctx context.Context, measureID ids.MeasureID) (SampleScope, error) {
	return m.bank.SampleScope(ctx, measureID)
}

func (m *Module) RecordMatchEvent(ctx context.Context, in MatchEventInput) (MatchEvent, error) {
	return m.bank.RecordMatchEvent(ctx, in)
}

func (m *Module) MatchEventsByEntryMeasure(ctx context.Context, measureID ids.MeasureID) ([]MatchEvent, error) {
	return m.bank.MatchEventsByEntryMeasure(ctx, measureID)
}

func (m *Module) MatchEventByID(ctx context.Context, id ids.MatchEventID) (MatchEvent, error) {
	return m.bank.MatchEventByID(ctx, id)
}

func (m *Module) CleanupExpired(ctx context.Context) (int64, error) {
	return m.bank.CleanupExpired(ctx)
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
