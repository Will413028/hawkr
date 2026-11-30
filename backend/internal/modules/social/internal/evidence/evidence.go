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

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	SourceMeasure       = "MEASURE"
	SourceReport        = "REPORT"
	holdSource          = "social.evidence_snapshot"
	indefiniteHoldUntil = "9999-12-31T23:59:59Z"
	batchSize           = 100
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	Hold(context.Context, []uuid.UUID, string, uuid.UUID, time.Time) error
	ReleaseHold(context.Context, string, uuid.UUID) error
	MarkDeleted(context.Context, []uuid.UUID) error
}

type Reader interface {
	Snapshot(context.Context, model.Target) (model.ContentSnapshot, error)
}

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

type Image struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
}

type Content struct {
	Body       string    `json:"body"`
	AuthoredAt time.Time `json:"authored_at"`
	PostID     uuid.UUID `json:"post_id"`
	ThreadID   uuid.UUID `json:"thread_id"`
	Images     []Image   `json:"images"`
}

type EvidenceImageUnavailableError struct {
	ContentID uuid.UUID
}

func (e *EvidenceImageUnavailableError) Error() string {
	return fmt.Sprintf("social: evidence image unavailable for content %s", e.ContentID)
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

type Excerpt struct {
	Source     string
	SourceID   uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    int64
	Excerpt    string
	ImageCount int32
	AuthoredAt time.Time
	PostID     uuid.UUID
	ThreadID   uuid.UUID
}

type Service struct {
	db     *db.DB
	media  Media
	reader Reader
	now    func() time.Time
	newID  func() uuid.UUID
}

func New(database *db.DB, media Media, reader Reader, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{db: database, media: media, reader: reader, now: now, newID: newID}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func targetKind(kind contentkind.Kind) (model.TargetKind, error) {
	switch kind {
	case contentkind.Post:
		return model.TargetPost, nil
	case contentkind.Comment:
		return model.TargetComment, nil
	case contentkind.ForumEntry:
		return model.TargetForumEntry, nil
	case contentkind.ChatMessage, contentkind.ReviewReply, contentkind.Product:
		return "", fmt.Errorf("social: %s is not social content", kind)
	default:
		return "", fmt.Errorf("social: %s is not social content", kind)
	}
}

func (s *Service) Freeze(ctx context.Context, in FreezeInput) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: evidence freeze requires the caller's transaction")
	}
	if in.Source != SourceMeasure && in.Source != SourceReport {
		return fmt.Errorf("social: unknown evidence source %q", in.Source)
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
	kind, err := targetKind(ref.Kind)
	if err != nil {
		return err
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
	var gone store.GoneTakedownContentsParams
	switch kind {
	case model.TargetPost:
		gone.PostIds = []uuid.UUID{ref.ID}
	case model.TargetComment:
		gone.CommentIds = []uuid.UUID{ref.ID}
	case model.TargetForumEntry:
		gone.ForumEntryIds = []uuid.UUID{ref.ID}
	}
	deleted, err := q.GoneTakedownContents(ctx, gone)
	if err != nil {
		return fmt.Errorf("social: check whether evidence content was deleted: %w", err)
	}
	if len(deleted) > 0 {
		return nil
	}
	current, err := s.reader.Snapshot(ctx, model.Target{Kind: kind, ID: ref.ID})
	if err != nil {
		return err
	}
	if !current.Exists {
		return nil
	}
	rowID := s.newID()
	content := Content{Body: current.Body, AuthoredAt: current.AuthoredAt.UTC(), PostID: current.PostID, ThreadID: current.ThreadID, Images: []Image{}}
	copyIDs := make([]uuid.UUID, 0, len(current.MediaRefs))
	for _, raw := range current.MediaRefs {
		originalID, err := uuid.Parse(raw)
		if err != nil {
			return fmt.Errorf("social: evidence media reference %q: %w", raw, err)
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, originalID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return &EvidenceImageUnavailableError{ContentID: ref.ID}
			}
			return fmt.Errorf("social: copy evidence image %s: %w", originalID, err)
		}
		content.Images = append(content.Images, Image{OriginalAssetID: originalID, SecureAssetID: secureID})
		copyIDs = append(copyIDs, secureID)
	}
	if len(copyIDs) > 0 {
		until, err := time.Parse(time.RFC3339, indefiniteHoldUntil)
		if err != nil {
			return err
		}
		if err := s.media.Hold(ctx, copyIDs, holdSource, rowID, until); err != nil {
			return fmt.Errorf("social: hold evidence copies: %w", err)
		}
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return fmt.Errorf("social: encode evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: rowID, Source: in.Source, SourceID: in.SourceID, ContentKind: string(ref.Kind), ContentID: ref.ID,
		StoreID: current.StoreID, AuthorKind: string(current.Author.Kind), AuthorID: current.Author.ID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return err
	}
	if inserted == 0 {
		return errors.New("social: evidence snapshot was concurrently created despite the content lock")
	}
	return nil
}

func (s *Service) Revoked(ctx context.Context, measureID uuid.UUID, at time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: evidence retention requires the caller's transaction")
	}
	q := s.q(ctx)
	rows, err := q.LockEvidenceSnapshotsForSource(ctx, store.LockEvidenceSnapshotsForSourceParams{Source: SourceMeasure, SourceID: measureID})
	if err != nil {
		return err
	}
	appeal, _ := retention.Until(retention.Applicable{Reason: retention.Appeal, From: at})
	for _, row := range rows {
		retainUntil := retention.Later(row.RetainUntil, &appeal)
		ids, err := secureImageIDs(row.Content)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
				return err
			}
			if retainUntil.After(s.now()) {
				if err := s.media.Hold(ctx, ids, holdSource, row.ID, *retainUntil); err != nil {
					return err
				}
			}
		}
		if err := q.UpdateEvidenceSnapshotRetention(ctx, store.UpdateEvidenceSnapshotRetentionParams{ID: row.ID, RetainUntil: retainUntil}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) StoreRetired(ctx context.Context, storeID int64, at time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: evidence retention requires the caller's transaction")
	}
	q := s.q(ctx)
	rows, err := q.LockHeldEvidenceSnapshotsOfStore(ctx, storeID)
	if err != nil {
		return err
	}
	closure, _ := retention.Until(retention.Applicable{Reason: retention.StoreClosure, From: at})
	for _, row := range rows {
		retainUntil := retention.Later(row.RetainUntil, &closure)
		ids, err := secureImageIDs(row.Content)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
				return err
			}
			if retainUntil.After(s.now()) {
				if err := s.media.Hold(ctx, ids, holdSource, row.ID, *retainUntil); err != nil {
					return err
				}
			}
		}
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
				return nil, fmt.Errorf("social：解析證據 authored_at：%w", err)
			}
		}
		var postID, threadID uuid.UUID
		if row.PostID != "" {
			postID, _ = uuid.Parse(row.PostID)
		}
		if row.ThreadID != "" {
			threadID, _ = uuid.Parse(row.ThreadID)
		}
		out = append(out, Excerpt{Source: row.Source, SourceID: row.SourceID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, Excerpt: row.Excerpt, ImageCount: row.ImageCount, AuthoredAt: authoredAt, PostID: postID, ThreadID: threadID})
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
			return nil, fmt.Errorf("social: decode evidence snapshot: %w", err)
		}
		out = append(out, Snapshot{
			Source: row.Source, SourceID: row.SourceID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID,
			AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content, RetainUntil: row.RetainUntil,
		})
	}
	return out, nil
}

type claimed struct {
	id      uuid.UUID
	content []byte
}

func (s *Service) release(ctx context.Context, rows []claimed) error {
	q := s.q(ctx)
	for _, row := range rows {
		ids, err := secureImageIDs(row.content)
		if err != nil {
			return err
		}
		if err := s.media.ReleaseHold(ctx, holdSource, row.id); err != nil {
			return err
		}
		if err := s.media.MarkDeleted(ctx, ids); err != nil {
			return err
		}
		if err := q.DeleteEvidenceSnapshot(ctx, row.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimed, error) {
		rows, err := q.ClaimExpiredEvidenceSnapshots(ctx, store.ClaimExpiredEvidenceSnapshotsParams{Now: &now, MaxRows: batchSize})
		out := make([]claimed, len(rows))
		for i, r := range rows {
			out[i] = claimed{id: r.ID, content: r.Content}
		}
		return out, err
	})
}

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, kind model.ActorKind, authorID int64) (int64, error) {
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimed, error) {
		rows, err := q.ClaimUnheldEvidenceSnapshotsOfAuthor(ctx, store.ClaimUnheldEvidenceSnapshotsOfAuthorParams{
			AuthorKind: string(kind), AuthorID: authorID, Now: &now, MaxRows: batchSize,
		})
		out := make([]claimed, len(rows))
		for i, r := range rows {
			out[i] = claimed{id: r.ID, content: r.Content}
		}
		return out, err
	})
}

func (s *Service) sweep(ctx context.Context, claim func(context.Context, *store.Queries, time.Time) ([]claimed, error)) (int64, error) {
	var total int64
	for {
		var n int
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			rows, err := claim(ctx, s.q(ctx), s.now().UTC())
			if err != nil {
				return err
			}
			n = len(rows)
			return s.release(ctx, rows)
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

func secureImageIDs(raw []byte) ([]uuid.UUID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("social: decode evidence copies: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(content.Images))
	for _, image := range content.Images {
		if image.SecureAssetID != uuid.Nil() && !slices.Contains(ids, image.SecureAssetID) {
			ids = append(ids, image.SecureAssetID)
		}
	}
	return ids, nil
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &cleanupWorker{service: service})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: "social.cleanup_evidence_snapshots", RunOnStart: true},
	)}
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "social.cleanup_evidence_snapshots" }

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
