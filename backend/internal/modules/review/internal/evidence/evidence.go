package evidence

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	storeAuthor = "STORE"
	batchSize   = 100
	holdSource  = "review.evidence_snapshot"
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	HoldIndefinitely(context.Context, []uuid.UUID, string, uuid.UUID) error
	ReleaseHold(context.Context, string, uuid.UUID) error
	MarkDeleted(context.Context, []uuid.UUID) error
}

var _ Media = (*media.Module)(nil)

type Ref struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

type FreezeInput struct {
	CaptureID      uuid.UUID
	Holder         preservation.Holder
	AccountID      int64
	CapturedAt     time.Time
	Refs           []Ref
	PrepareCapture func(context.Context) (uuid.UUID, error)
}

type Content struct {
	Body       string    `json:"body"`
	AuthoredAt time.Time `json:"authored_at"`
	ProductID  uuid.UUID `json:"product_id,omitempty"`
	ReviewerID int64     `json:"reviewer_id,omitempty"`
	Rating     int       `json:"rating,omitempty"`
	Images     []Image   `json:"images,omitempty"`
	ReplyBody  string    `json:"reply_body,omitempty"`
}

type Image struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
}

type Excerpt struct {
	SnapshotID uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    int64
	Excerpt    string
	ImageCount int32
	AuthoredAt time.Time
}

type Snapshot struct {
	ID         uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    int64
	AuthorKind string
	AuthorID   int64
	CapturedAt time.Time
	Content    Content
}

type Service struct {
	db    *db.DB
	media Media
	pres  *preservation.Registry
	now   func() time.Time
	newID func() uuid.UUID
}

func New(database *db.DB, media Media, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{db: database, media: media, pres: preservation.New(database, now), now: now, newID: newID}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) Freeze(ctx context.Context, in FreezeInput) ([]Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("review: evidence freeze requires the caller's transaction")
	}
	if (in.CaptureID == uuid.Nil() && in.PrepareCapture == nil) || (in.Holder.ID == uuid.Nil() && in.PrepareCapture == nil) || (in.CaptureID != uuid.Nil() && in.Holder.ID != in.CaptureID) || (in.Holder.Kind != preservation.HolderMeasure && in.Holder.Kind != preservation.HolderReportCase) {
		return nil, apperr.InvalidInput("evidence capture is invalid")
	}
	refs := slices.Clone(in.Refs)
	slices.SortFunc(refs, func(a, b Ref) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
	refs = slices.Compact(refs)
	out := make([]Snapshot, 0, len(refs))
	for _, ref := range refs {
		row, exists, err := s.freezeOne(ctx, &in, ref)
		if err != nil {
			return nil, err
		}
		if exists {
			if err := s.placeLocked(ctx, row.ID, in.Holder); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *Service) freezeOne(ctx context.Context, in *FreezeInput, ref Ref) (Snapshot, bool, error) {
	if ref.Kind != contentkind.ReviewReply && string(ref.Kind) != "REVIEW" {
		return Snapshot{}, false, fmt.Errorf("review: %s is not a review target", ref.Kind)
	}
	q := s.q(ctx)
	if _, err := q.LockReviewForEvidence(ctx, ref.ID); errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, apperr.NotFound("review evidence target not found")
	} else if err != nil {
		return Snapshot{}, false, err
	}
	if in.PrepareCapture != nil {
		id, err := in.PrepareCapture(ctx)
		if err != nil {
			return Snapshot{}, false, err
		}
		if id == uuid.Nil() {
			return Snapshot{}, false, errors.New("review: report capture returned an empty case id")
		}
		in.CaptureID = id
		in.Holder.ID = id
		in.PrepareCapture = nil
	}
	if string(ref.Kind) == "REVIEW" {
		return s.freezeReview(ctx, *in, ref)
	}
	r, err := q.ReplyForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, apperr.NotFound("review evidence target not found")
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	if r.ReplyContent == nil || r.RepliedAt == nil {
		return Snapshot{}, false, apperr.NotFound("review evidence target not found")
	}
	content := Content{Body: *r.ReplyContent, AuthoredAt: r.RepliedAt.UTC(), ProductID: r.ProductID, ReviewerID: r.BuyerID}
	contentHash, err := hashContent(ref.Kind, content, r.StoreID, storeAuthor, r.StoreID, nil)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("review: encode evidence snapshot: %w", err)
	}
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
	if err == nil {
		return s.reuseSnapshot(ctx, existing, in.CapturedAt)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, err
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("review: encode evidence snapshot: %w", err)
	}
	id := s.newID()
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: id, CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID,
		StoreID: r.StoreID, AuthorKind: storeAuthor, AuthorID: r.StoreID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, false, err
	}
	if inserted == 0 {
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, false, err
		}
		return s.reuseSnapshot(ctx, existing, in.CapturedAt)
	}
	return Snapshot{ID: id, Kind: ref.Kind, ContentID: ref.ID, StoreID: r.StoreID, AuthorKind: storeAuthor, AuthorID: r.StoreID, CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func (s *Service) freezeReview(ctx context.Context, in FreezeInput, ref Ref) (Snapshot, bool, error) {
	q := s.q(ctx)
	r, err := q.ReviewForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, apperr.NotFound("review evidence target not found")
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	content := Content{Body: "", AuthoredAt: r.CreatedAt.UTC(), ProductID: r.ProductID, Rating: int(r.Rating), Images: []Image{}}
	if r.Content != nil {
		content.Body = *r.Content
	}
	if r.ReplyContent != nil {
		content.ReplyBody = *r.ReplyContent
	}
	originalIDs := append([]uuid.UUID(nil), r.AssetIds...)
	contentHash, err := hashContent(ref.Kind, content, r.StoreID, "BUYER", r.BuyerID, originalIDs)
	if err != nil {
		return Snapshot{}, false, err
	}
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
	if err == nil {
		return s.reuseSnapshot(ctx, existing, in.CapturedAt)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, err
	}
	copyIDs := make([]uuid.UUID, 0, len(r.AssetIds))
	for _, originalID := range originalIDs {
		if s.media == nil {
			return Snapshot{}, false, errors.New("review: evidence media is unavailable")
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, originalID)
		if err != nil {
			return Snapshot{}, false, err
		}
		content.Images = append(content.Images, Image{OriginalAssetID: originalID, SecureAssetID: secureID})
		copyIDs = append(copyIDs, secureID)
	}
	rowID := s.newID()
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("review: encode evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: rowID, CaptureID: in.CaptureID, ContentKind: "REVIEW", ContentID: ref.ID,
		StoreID: r.StoreID, AuthorKind: "BUYER", AuthorID: r.BuyerID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, false, err
	}
	if inserted == 0 {
		if len(copyIDs) > 0 {
			if err := s.media.MarkDeleted(ctx, copyIDs); err != nil {
				return Snapshot{}, false, err
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, false, err
		}
		return s.reuseSnapshot(ctx, existing, in.CapturedAt)
	}
	if len(copyIDs) > 0 {
		if err := s.media.HoldIndefinitely(ctx, copyIDs, holdSource, rowID); err != nil {
			return Snapshot{}, false, err
		}
	}
	return Snapshot{ID: rowID, Kind: ref.Kind, ContentID: ref.ID, StoreID: r.StoreID, AuthorKind: "BUYER", AuthorID: r.BuyerID, CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func hashContent(kind contentkind.Kind, content Content, storeID int64, authorKind string, authorID int64, imageIDs []uuid.UUID) ([32]byte, error) {
	encoded, err := json.Marshal(struct {
		Kind       contentkind.Kind `json:"kind"`
		Content    Content          `json:"content"`
		StoreID    int64            `json:"store_id"`
		AuthorKind string           `json:"author_kind"`
		AuthorID   int64            `json:"author_id"`
		ImageIDs   []uuid.UUID      `json:"image_ids"`
	}{Kind: kind, Content: content, StoreID: storeID, AuthorKind: authorKind, AuthorID: authorID, ImageIDs: imageIDs})
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func (s *Service) reuseSnapshot(ctx context.Context, row store.LockEvidenceSnapshotByHashRow, capturedAt time.Time) (Snapshot, bool, error) {
	var content Content
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return Snapshot{}, false, err
	}
	return Snapshot{ID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content}, true, nil
}

func (s *Service) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return s.place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) place(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerReview, id, holder, func(ctx context.Context, id uuid.UUID) (bool, error) {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Service) placeLocked(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerReview, id, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
}

func (s *Service) Excerpts(ctx context.Context, ids []uuid.UUID, excerptRunes int32) ([]Excerpt, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceExcerptsByIDs(ctx, store.ListEvidenceExcerptsByIDsParams{Ids: ids, ExcerptRunes: excerptRunes})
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
		out = append(out, Excerpt{SnapshotID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, Excerpt: row.Excerpt, ImageCount: row.ImageCount, AuthoredAt: authoredAt})
	}
	return out, nil
}

func (s *Service) Snapshots(ctx context.Context, ids []uuid.UUID) ([]Snapshot, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, 0, len(rows))
	for _, row := range rows {
		var content Content
		if err := json.Unmarshal(row.Content, &content); err != nil {
			return nil, fmt.Errorf("review: decode evidence snapshot: %w", err)
		}
		out = append(out, Snapshot{ID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content})
	}
	return out, nil
}

func (s *Service) SnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]Snapshot, error) {
	return s.Snapshots(ctx, ids)
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	var after uuid.UUID
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimedSnapshot, error) {
		rows, err := q.ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: batchSize})
		if len(rows) > 0 {
			after = rows[len(rows)-1].ID
		}
		out := make([]claimedSnapshot, len(rows))
		for i, r := range rows {
			out[i] = claimedSnapshot{ID: r.ID, Content: r.Content}
		}
		return out, err
	})
}

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, buyerID int64) (int64, error) {
	var after uuid.UUID
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimedSnapshot, error) {
		rows, err := q.ClaimEvidenceSnapshotsOfAuthor(ctx, store.ClaimEvidenceSnapshotsOfAuthorParams{AuthorID: buyerID, AfterID: after, MaxRows: batchSize})
		if len(rows) > 0 {
			after = rows[len(rows)-1].ID
		}
		out := make([]claimedSnapshot, len(rows))
		for i, row := range rows {
			out[i] = claimedSnapshot{ID: row.ID, Content: row.Content}
		}
		return out, err
	})
}

type claimedSnapshot struct {
	ID      uuid.UUID
	Content []byte
}

func (s *Service) sweep(ctx context.Context, claim func(context.Context, *store.Queries, time.Time) ([]claimedSnapshot, error)) (int64, error) {
	var total int64
	for {
		var n, scanned int
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			q := s.q(ctx)
			ids, err := claim(ctx, q, s.now().UTC())
			if err != nil {
				return err
			}
			scanned = len(ids)
			idList := make([]uuid.UUID, len(ids))
			for i, row := range ids {
				idList[i] = row.ID
			}
			unheld, err := s.pres.Unheld(ctx, preservation.OwnerReview, idList, s.now().UTC())
			if err != nil {
				return err
			}
			set := make(map[uuid.UUID]struct{}, len(unheld))
			for _, id := range unheld {
				set[id] = struct{}{}
			}
			eligible := make([]claimedSnapshot, 0, len(unheld))
			for _, row := range ids {
				if _, ok := set[row.ID]; !ok {
					continue
				}
				eligible = append(eligible, row)
			}
			n = len(eligible)
			for _, row := range eligible {
				var content Content
				if err := json.Unmarshal(row.Content, &content); err != nil {
					return err
				}
				if len(content.Images) > 0 {
					if s.media == nil {
						return errors.New("review: evidence media is unavailable")
					}
					assets := make([]uuid.UUID, len(content.Images))
					for i, image := range content.Images {
						assets[i] = image.SecureAssetID
					}
					if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
						return err
					}
					if err := s.media.MarkDeleted(ctx, assets); err != nil {
						return err
					}
				}
				if err := q.DeleteEvidenceSnapshot(ctx, row.ID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += int64(n)
		if scanned < batchSize {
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
