package evidence

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	SourceMeasure = "MEASURE"
	SourceReport  = "REPORT"
	storeAuthor   = "STORE"
	batchSize     = 100
)

type Ref struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

type FreezeInput struct {
	Source     string
	SourceID   uuid.UUID
	AccountID  int64
	CapturedAt time.Time
	Refs       []Ref
}

type Content struct {
	Body       string    `json:"body"`
	AuthoredAt time.Time `json:"authored_at"`
}

type Excerpt struct {
	Source     string
	SourceID   uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    int64
	Excerpt    string
	ImageCount int32
	AuthoredAt time.Time
}

type Snapshot struct {
	Source      string
	SourceID    uuid.UUID
	Kind        contentkind.Kind
	ContentID   uuid.UUID
	StoreID     int64
	AuthorKind  string
	AuthorID    int64
	CapturedAt  time.Time
	Content     Content
	RetainUntil *time.Time
}

type Service struct {
	db    *db.DB
	now   func() time.Time
	newID func() uuid.UUID
}

func New(database *db.DB, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{db: database, now: now, newID: newID}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) Freeze(ctx context.Context, in FreezeInput) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("review: evidence freeze requires the caller's transaction")
	}
	if in.Source != SourceMeasure && in.Source != SourceReport {
		return fmt.Errorf("review: unknown evidence source %q", in.Source)
	}
	refs := slices.Clone(in.Refs)
	slices.SortFunc(refs, func(a, b Ref) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	refs = slices.Compact(refs)
	for _, ref := range refs {
		if err := s.freezeOne(ctx, in, ref); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) freezeOne(ctx context.Context, in FreezeInput, ref Ref) error {
	if ref.Kind != contentkind.ReviewReply {
		return fmt.Errorf("review: %s is not a review reply", ref.Kind)
	}
	q := s.q(ctx)
	exists, err := q.EvidenceSnapshotExists(ctx, store.EvidenceSnapshotExistsParams{
		Source: in.Source, SourceID: in.SourceID, ContentKind: string(ref.Kind), ContentID: ref.ID,
	})
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	r, err := q.ReplyForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if r.ReplyContent == nil || r.RepliedAt == nil {
		return nil
	}
	encoded, err := json.Marshal(Content{Body: *r.ReplyContent, AuthoredAt: r.RepliedAt.UTC()})
	if err != nil {
		return fmt.Errorf("review: encode evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: s.newID(), Source: in.Source, SourceID: in.SourceID, ContentKind: string(ref.Kind), ContentID: ref.ID,
		StoreID: r.StoreID, AuthorKind: storeAuthor, AuthorID: r.StoreID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return err
	}
	if inserted == 0 {
		return errors.New("review: evidence snapshot was concurrently created despite the review lock")
	}
	return nil
}

func (s *Service) Revoked(ctx context.Context, measureID uuid.UUID, at time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("review: evidence retention requires the caller's transaction")
	}
	q := s.q(ctx)
	rows, err := q.LockEvidenceSnapshotsForSource(ctx, store.LockEvidenceSnapshotsForSourceParams{Source: SourceMeasure, SourceID: measureID})
	if err != nil {
		return err
	}
	appeal, _ := retention.Until(retention.Applicable{Reason: retention.Appeal, From: at})
	for _, row := range rows {
		retainUntil := retention.Later(row.RetainUntil, &appeal)
		if err := q.UpdateEvidenceSnapshotRetention(ctx, store.UpdateEvidenceSnapshotRetentionParams{ID: row.ID, RetainUntil: retainUntil}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) StoreRetired(ctx context.Context, storeID int64, at time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("review: evidence retention requires the caller's transaction")
	}
	q := s.q(ctx)
	rows, err := q.LockHeldEvidenceSnapshotsOfStore(ctx, storeID)
	if err != nil {
		return err
	}
	closure, _ := retention.Until(retention.Applicable{Reason: retention.StoreClosure, From: at})
	for _, row := range rows {
		retainUntil := retention.Later(row.RetainUntil, &closure)
		if err := q.UpdateEvidenceSnapshotRetention(ctx, store.UpdateEvidenceSnapshotRetentionParams{ID: row.ID, RetainUntil: retainUntil}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Excerpts(ctx context.Context, source string, sourceIDs []uuid.UUID, excerptRunes int32) ([]Excerpt, error) {
	if len(sourceIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceExcerpts(ctx, store.ListEvidenceExcerptsParams{Source: source, SourceIds: sourceIDs, ExcerptRunes: excerptRunes})
	if err != nil {
		return nil, err
	}
	out := make([]Excerpt, 0, len(rows))
	for _, row := range rows {
		var authoredAt time.Time
		if row.AuthoredAt != "" {
			authoredAt, err = time.Parse(time.RFC3339Nano, row.AuthoredAt)
			if err != nil {
				return nil, fmt.Errorf("review：解析證據 authored_at：%w", err)
			}
		}
		out = append(out, Excerpt{Source: row.Source, SourceID: row.SourceID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, Excerpt: row.Excerpt, ImageCount: row.ImageCount, AuthoredAt: authoredAt})
	}
	return out, nil
}

func (s *Service) Snapshots(ctx context.Context, source string, sourceIDs []uuid.UUID) ([]Snapshot, error) {
	if len(sourceIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshots(ctx, store.ListEvidenceSnapshotsParams{Source: source, SourceIds: sourceIDs})
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, 0, len(rows))
	for _, row := range rows {
		var content Content
		if err := json.Unmarshal(row.Content, &content); err != nil {
			return nil, fmt.Errorf("review: decode evidence snapshot: %w", err)
		}
		out = append(out, Snapshot{
			Source: row.Source, SourceID: row.SourceID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID,
			AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content, RetainUntil: row.RetainUntil,
		})
	}
	return out, nil
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]uuid.UUID, error) {
		rows, err := q.ClaimExpiredEvidenceSnapshots(ctx, store.ClaimExpiredEvidenceSnapshotsParams{Now: &now, MaxRows: batchSize})
		out := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			out[i] = r.ID
		}
		return out, err
	})
}

func (s *Service) sweep(ctx context.Context, claim func(context.Context, *store.Queries, time.Time) ([]uuid.UUID, error)) (int64, error) {
	var total int64
	for {
		var n int
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			q := s.q(ctx)
			ids, err := claim(ctx, q, s.now().UTC())
			if err != nil {
				return err
			}
			n = len(ids)
			for _, id := range ids {
				if err := q.DeleteEvidenceSnapshot(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += int64(n)
		if n < batchSize {
			return total, nil
		}
	}
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &cleanupWorker{service: service})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: "review.cleanup_evidence_snapshots", RunOnStart: true},
	)}
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "review.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(12 * time.Hour) }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	service *Service
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	_, err := w.service.Cleanup(ctx)
	return err
}

func (w *cleanupWorker) Timeout(*river.Job[CleanupArgs]) time.Duration { return 30 * time.Minute }
