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
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	batchSize   = 100
	UnheldGrace = time.Hour
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	MarkDeleted(context.Context, []uuid.UUID) error
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

type ContentMatcher interface {
	Register(context.Context, db.DBTX, contentmatch.Registration) error
}

var _ Media = (*media.Module)(nil)

type Reader interface {
	EvidenceContent(context.Context, model.Target) (model.EvidenceContent, error)
}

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

type Image struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
	PDQHash         []byte    `json:"pdq_hash,omitempty"`
	PDQQuality      *int16    `json:"pdq_quality,omitempty"`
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

var ErrReportTargetNotFound = errors.New("report evidence target not found")

func (e *EvidenceImageUnavailableError) Error() string {
	return fmt.Sprintf("social: evidence image unavailable for content %s", e.ContentID)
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

type Excerpt struct {
	SnapshotID uuid.UUID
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
	db           *db.DB
	media        Media
	fingerprints FingerprintReader
	contentmatch ContentMatcher
	linkedIDs    func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error)
	reader       Reader
	pres         *preservation.Registry
	now          func() time.Time
	newID        func() uuid.UUID
}

func New(database *db.DB, media Media, fingerprints FingerprintReader, matcher ContentMatcher, linkedIDs func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error), reader Reader, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{db: database, media: media, fingerprints: fingerprints, contentmatch: matcher, linkedIDs: linkedIDs, reader: reader, pres: preservation.New(database, now), now: now, newID: newID}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) RegisterFingerprints(ctx context.Context, event seller.MeasureCreated) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: content fingerprints require the seller transaction")
	}
	if event.Kind != seller.MeasureContentTakedown {
		return nil
	}
	rootMeasureID := event.MeasureID
	if event.DerivedFromMeasureID != nil {
		rootMeasureID = *event.DerivedFromMeasureID
	}
	applicableKinds := event.PrimaryCategory.ApplicableContentKinds()
	postIDs := make([]uuid.UUID, 0, len(event.Contents))
	seen := make(map[uuid.UUID]struct{}, len(event.Contents))
	for _, ref := range event.Contents {
		if contentkind.Kind(ref.Kind) != contentkind.Post {
			continue
		}
		if _, ok := seen[ref.ID]; !ok {
			seen[ref.ID] = struct{}{}
			postIDs = append(postIDs, ref.ID)
		}
	}
	slices.SortFunc(postIDs, func(a, b uuid.UUID) int { return a.Compare(b) })
	q := s.db.Conn(ctx)
	for _, postID := range postIDs {
		if ref, ok := event.EvidenceSnapshots[seller.ContentRef{Kind: seller.ContentPost, ID: postID}]; ok && ref.OwnerKind == seller.EvidenceOwnerSocial {
			if err := s.registerSnapshot(ctx, event, postID, ref, rootMeasureID, applicableKinds); err != nil {
				return err
			}
			continue
		}
		current, err := s.reader.EvidenceContent(ctx, model.Target{Kind: model.TargetPost, ID: postID})
		if err != nil {
			return err
		}
		if !current.Exists || current.StoreID != event.StoreID || len(current.MediaRefs) == 0 {
			continue
		}
		assetIDs := make([]uuid.UUID, 0, len(current.MediaRefs))
		for _, raw := range current.MediaRefs {
			id, err := uuid.Parse(raw)
			if err != nil {
				return fmt.Errorf("social: invalid content image reference %q: %w", raw, err)
			}
			if !slices.Contains(assetIDs, id) {
				assetIDs = append(assetIDs, id)
			}
		}
		slices.SortFunc(assetIDs, func(a, b uuid.UUID) int { return a.Compare(b) })
		if s.fingerprints == nil {
			return errors.New("social: media fingerprint reader is required for takedown images")
		}
		fingerprints, err := s.fingerprints.ImageFingerprints(ctx, q, assetIDs)
		if err != nil {
			return err
		}
		var linkedIDs []int64
		linkedIDsLoaded := false
		for _, assetID := range assetIDs {
			fingerprint, ok := fingerprints[assetID]
			if !ok || fingerprint.Quality <= 49 {
				continue
			}
			if !linkedIDsLoaded {
				if s.linkedIDs == nil || s.contentmatch == nil {
					return errors.New("social: content match dependencies are required for takedown images")
				}
				linkedIDs, err = s.linkedIDs(ctx, q, event.MeasureID, event.AccountID)
				if err != nil {
					return err
				}
				linkedIDsLoaded = true
			}
			if err := s.contentmatch.Register(ctx, q, contentmatch.Registration{
				ID: s.newID(), MeasureID: event.MeasureID, RootMeasureID: rootMeasureID, ApplicableKinds: applicableKinds, ContentKind: contentkind.Post, ContentID: postID,
				OwnerAccountID: event.AccountID, LinkedAccountIDs: linkedIDs, Fingerprint: fingerprint.Hash,
				Quality: fingerprint.Quality, Title: current.Body, EndsAt: event.EndsAt, CreatedAt: event.OccurredAt,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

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

func (s *Service) Freeze(ctx context.Context, in FreezeInput) ([]Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("social: evidence freeze requires the caller's transaction")
	}
	if (in.CaptureID == uuid.Nil() && in.PrepareCapture == nil) || (in.Holder.ID == uuid.Nil() && in.PrepareCapture == nil) || (in.Holder.Kind != preservation.HolderMeasure && in.Holder.Kind != preservation.HolderReportCase) {
		return nil, fmt.Errorf("social: invalid evidence capture")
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
	missing := func() (Snapshot, bool, error) {
		if in.Holder.Kind == preservation.HolderReportCase {
			return Snapshot{}, false, ErrReportTargetNotFound
		}
		return Snapshot{}, false, nil
	}
	kind, err := targetKind(ref.Kind)
	if err != nil {
		return Snapshot{}, false, err
	}
	q := s.q(ctx)
	switch kind {
	case model.TargetPost:
		if _, err := q.LockPost(ctx, ref.ID); errors.Is(err, pgx.ErrNoRows) {
			return missing()
		} else if err != nil {
			return Snapshot{}, false, err
		}
	case model.TargetComment:
		if _, err := q.LockComment(ctx, ref.ID); errors.Is(err, pgx.ErrNoRows) {
			return missing()
		} else if err != nil {
			return Snapshot{}, false, err
		}
	case model.TargetForumEntry:
		if _, err := q.LockForumEntry(ctx, ref.ID); errors.Is(err, pgx.ErrNoRows) {
			return missing()
		} else if err != nil {
			return Snapshot{}, false, err
		}
	}
	if err := prepareCapture(ctx, in); err != nil {
		return Snapshot{}, false, err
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
		return Snapshot{}, false, fmt.Errorf("social: check whether evidence content was deleted: %w", err)
	}
	if len(deleted) > 0 {
		return missing()
	}
	current, err := s.reader.EvidenceContent(ctx, model.Target{Kind: kind, ID: ref.ID})
	if err != nil {
		return Snapshot{}, false, err
	}
	if !current.Exists || (in.Holder.Kind == preservation.HolderReportCase && !current.Readable) {
		return missing()
	}
	content := Content{Body: current.Body, AuthoredAt: current.AuthoredAt.UTC(), PostID: current.PostID, ThreadID: current.ThreadID, Images: []Image{}}
	originalIDs := make([]uuid.UUID, 0, len(current.MediaRefs))
	for _, raw := range current.MediaRefs {
		originalID, err := uuid.Parse(raw)
		if err != nil {
			return Snapshot{}, false, fmt.Errorf("social: evidence media reference %q: %w", raw, err)
		}
		originalIDs = append(originalIDs, originalID)
	}
	contentHashInput, err := json.Marshal(struct {
		Body       string      `json:"body"`
		AuthoredAt time.Time   `json:"authored_at"`
		PostID     uuid.UUID   `json:"post_id"`
		ThreadID   uuid.UUID   `json:"thread_id"`
		StoreID    int64       `json:"store_id"`
		AuthorKind string      `json:"author_kind"`
		AuthorID   int64       `json:"author_id"`
		ImageIDs   []uuid.UUID `json:"image_ids"`
	}{Body: content.Body, AuthoredAt: content.AuthoredAt, PostID: content.PostID, ThreadID: content.ThreadID, StoreID: current.StoreID, AuthorKind: string(current.Author.Kind), AuthorID: current.Author.ID, ImageIDs: originalIDs})
	if err != nil {
		return Snapshot{}, false, err
	}
	contentHash := sha256.Sum256(contentHashInput)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
	if err == nil {
		var existingContent Content
		if err := json.Unmarshal(existing.Content, &existingContent); err != nil {
			return Snapshot{}, false, err
		}
		return Snapshot{ID: existing.ID, Kind: contentkind.Kind(existing.ContentKind), ContentID: existing.ContentID, StoreID: existing.StoreID, AuthorKind: existing.AuthorKind, AuthorID: existing.AuthorID, CapturedAt: existing.CapturedAt, Content: existingContent}, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, err
	}
	rowID := s.newID()
	copyIDs := make([]uuid.UUID, 0, len(current.MediaRefs))
	for _, originalID := range originalIDs {
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, originalID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, false, &EvidenceImageUnavailableError{ContentID: ref.ID}
			}
			return Snapshot{}, false, fmt.Errorf("social: copy evidence image %s: %w", originalID, err)
		}
		content.Images = append(content.Images, Image{OriginalAssetID: originalID, SecureAssetID: secureID})
		copyIDs = append(copyIDs, secureID)
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("social: encode evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: rowID, CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID,
		StoreID: current.StoreID, AuthorKind: string(current.Author.Kind), AuthorID: current.Author.ID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, false, err
	}
	if inserted == 0 {
		if len(copyIDs) > 0 {
			if err := s.media.MarkDeleted(ctx, copyIDs); err != nil {
				return Snapshot{}, false, fmt.Errorf("social: delete losing evidence copies: %w", err)
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, false, err
		}
		var existingContent Content
		if err := json.Unmarshal(existing.Content, &existingContent); err != nil {
			return Snapshot{}, false, err
		}
		return Snapshot{ID: existing.ID, Kind: contentkind.Kind(existing.ContentKind), ContentID: existing.ContentID, StoreID: existing.StoreID, AuthorKind: existing.AuthorKind, AuthorID: existing.AuthorID, CapturedAt: existing.CapturedAt, Content: existingContent}, true, nil
	}
	return Snapshot{ID: rowID, Kind: ref.Kind, ContentID: ref.ID, StoreID: current.StoreID, AuthorKind: string(current.Author.Kind), AuthorID: current.Author.ID, CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func prepareCapture(ctx context.Context, in *FreezeInput) error {
	if in.PrepareCapture == nil {
		return nil
	}
	id, err := in.PrepareCapture(ctx)
	if err != nil {
		return err
	}
	if id == uuid.Nil() {
		return errors.New("social: report capture returned an empty case id")
	}
	in.CaptureID = id
	in.Holder.ID = id
	in.PrepareCapture = nil
	return nil
}

func (s *Service) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return s.place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) place(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerSocial, id, holder, func(ctx context.Context, id uuid.UUID) (bool, error) {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Service) placeLocked(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerSocial, id, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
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
		out = append(out, Excerpt{SnapshotID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, Excerpt: row.Excerpt, ImageCount: row.ImageCount, AuthoredAt: authoredAt, PostID: postID, ThreadID: threadID})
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
			return nil, fmt.Errorf("social: decode evidence snapshot: %w", err)
		}
		out = append(out, Snapshot{ID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content})
	}
	return out, nil
}

func (s *Service) SnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]Snapshot, error) {
	return s.Snapshots(ctx, ids)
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
	var after uuid.UUID
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimed, error) {
		rows, err := q.ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now.Add(-UnheldGrace), AfterID: after, MaxRows: batchSize})
		if len(rows) > 0 {
			after = rows[len(rows)-1].ID
		}
		out := make([]claimed, len(rows))
		for i, r := range rows {
			out[i] = claimed{id: r.ID, content: r.Content}
		}
		return out, err
	})
}

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, kind model.ActorKind, authorID int64) (int64, error) {
	var after uuid.UUID
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimed, error) {
		rows, err := q.ClaimEvidenceSnapshotsOfAuthor(ctx, store.ClaimEvidenceSnapshotsOfAuthorParams{
			AuthorKind: string(kind), AuthorID: authorID, AfterID: after, MaxRows: batchSize,
		})
		if len(rows) > 0 {
			after = rows[len(rows)-1].ID
		}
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
		var n, scanned int
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			rows, err := claim(ctx, s.q(ctx), s.now().UTC())
			if err != nil {
				return err
			}
			scanned = len(rows)
			ids := make([]uuid.UUID, len(rows))
			for i, row := range rows {
				ids[i] = row.id
			}
			unheld, err := s.pres.Unheld(ctx, preservation.OwnerSocial, ids, s.now().UTC())
			if err != nil {
				return err
			}
			set := make(map[uuid.UUID]struct{}, len(unheld))
			for _, id := range unheld {
				set[id] = struct{}{}
			}
			eligible := make([]claimed, 0, len(unheld))
			for _, row := range rows {
				if _, ok := set[row.id]; ok {
					eligible = append(eligible, row)
				}
			}
			n = len(eligible)
			return s.release(ctx, eligible)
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

type SnapshotNotOwnedError struct {
	SnapshotID uuid.UUID
	PostID     uuid.UUID
}

func (e *SnapshotNotOwnedError) Error() string {
	return fmt.Sprintf("social: evidence snapshot %s is not a frozen copy of post %s", e.SnapshotID, e.PostID)
}

func (s *Service) snapshotOf(ctx context.Context, ref seller.EvidenceSnapshotRef, postID uuid.UUID, storeID int64) (uuid.UUID, Content, error) {
	notOwned := &SnapshotNotOwnedError{SnapshotID: ref.SnapshotID, PostID: postID}
	if ref.OwnerKind != seller.EvidenceOwnerSocial {
		return uuid.Nil(), Content{}, notOwned
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, []uuid.UUID{ref.SnapshotID})
	if err != nil {
		return uuid.Nil(), Content{}, err
	}
	if len(rows) != 1 || rows[0].ContentKind != string(contentkind.Post) || rows[0].ContentID != postID || rows[0].StoreID != storeID {
		return uuid.Nil(), Content{}, notOwned
	}
	var content Content
	if err := json.Unmarshal(rows[0].Content, &content); err != nil {
		return uuid.Nil(), Content{}, fmt.Errorf("social: decode evidence snapshot: %w", err)
	}
	return rows[0].ID, content, nil
}

func (s *Service) registerSnapshot(ctx context.Context, event seller.MeasureCreated, postID uuid.UUID, ref seller.EvidenceSnapshotRef, rootMeasureID uuid.UUID, applicableKinds []contentkind.Kind) error {
	_, content, err := s.snapshotOf(ctx, ref, postID, event.StoreID)
	if err != nil {
		return err
	}
	q := s.db.Conn(ctx)
	var missing []uuid.UUID
	for _, image := range content.Images {
		if len(image.PDQHash) != len(pdq.Hash{}) || image.PDQQuality == nil {
			missing = append(missing, image.OriginalAssetID)
		}
	}
	var stored map[uuid.UUID]media.ImageFingerprint
	if len(missing) > 0 {
		if s.fingerprints == nil {
			return errors.New("social: media fingerprint reader is required for takedown images")
		}
		slices.SortFunc(missing, func(a, b uuid.UUID) int { return a.Compare(b) })
		if stored, err = s.fingerprints.ImageFingerprints(ctx, q, slices.Compact(missing)); err != nil {
			return err
		}
	}
	var linkedIDs []int64
	linkedIDsLoaded := false
	seen := make(map[uuid.UUID]struct{}, len(content.Images))
	for _, image := range content.Images {
		if _, dup := seen[image.OriginalAssetID]; dup {
			continue
		}
		seen[image.OriginalAssetID] = struct{}{}
		var hash pdq.Hash
		var quality int16
		if len(image.PDQHash) == len(pdq.Hash{}) && image.PDQQuality != nil {
			copy(hash[:], image.PDQHash)
			quality = *image.PDQQuality
		} else if fp, ok := stored[image.OriginalAssetID]; ok {
			hash, quality = fp.Hash, fp.Quality
		} else {
			continue
		}
		if quality <= 49 {
			continue
		}
		if !linkedIDsLoaded {
			if s.linkedIDs == nil || s.contentmatch == nil {
				return errors.New("social: content match dependencies are required for takedown images")
			}
			if linkedIDs, err = s.linkedIDs(ctx, q, event.MeasureID, event.AccountID); err != nil {
				return err
			}
			linkedIDsLoaded = true
		}
		if err := s.contentmatch.Register(ctx, q, contentmatch.Registration{
			ID: s.newID(), MeasureID: event.MeasureID, RootMeasureID: rootMeasureID, ApplicableKinds: applicableKinds, ContentKind: contentkind.Post, ContentID: postID,
			OwnerAccountID: event.AccountID, LinkedAccountIDs: linkedIDs, Fingerprint: hash,
			Quality: quality, Title: content.Body, EndsAt: event.EndsAt, CreatedAt: event.OccurredAt,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) FreezeScreened(ctx context.Context, p store.SocialPost, prints map[uuid.UUID]media.ImageFingerprint, accountID int64) (seller.EvidenceSnapshotRef, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return seller.EvidenceSnapshotRef{}, errors.New("social: screened evidence must be frozen in a transaction")
	}
	authoredAt := p.CreatedAt
	if p.PublishedAt != nil {
		authoredAt = *p.PublishedAt
	}
	content := Content{Body: p.Body, AuthoredAt: authoredAt.UTC(), PostID: p.ID, Images: []Image{}}
	if p.ImageAssetID != nil {
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: accountID}, *p.ImageAssetID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return seller.EvidenceSnapshotRef{}, &EvidenceImageUnavailableError{ContentID: p.ID}
			}
			return seller.EvidenceSnapshotRef{}, fmt.Errorf("social: copy screened evidence image %s: %w", *p.ImageAssetID, err)
		}
		image := Image{OriginalAssetID: *p.ImageAssetID, SecureAssetID: secureID}
		if fp, ok := prints[*p.ImageAssetID]; ok {
			quality := fp.Quality
			image.PDQHash, image.PDQQuality = slices.Clone(fp.Hash[:]), &quality
		}
		content.Images = append(content.Images, image)
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return seller.EvidenceSnapshotRef{}, fmt.Errorf("social: encode screened evidence snapshot: %w", err)
	}
	hashInput, err := json.Marshal(struct {
		StoreID int64
		Version int64
		Content Content
	}{p.StoreID, p.Version, content})
	if err != nil {
		return seller.EvidenceSnapshotRef{}, err
	}
	contentHash := sha256.Sum256(hashInput)
	now := s.now().UTC()
	snapshotID := s.newID()
	inserted, err := s.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: snapshotID, CaptureID: s.newID(), ContentKind: string(contentkind.Post), ContentID: p.ID,
		StoreID: p.StoreID, AuthorKind: string(model.ActorStore), AuthorID: p.StoreID,
		CapturedAt: now, Content: encoded, ContentSha256: contentHash[:], CreatedAt: now,
	})
	if err != nil {
		return seller.EvidenceSnapshotRef{}, err
	}
	if inserted == 0 {
		return seller.EvidenceSnapshotRef{}, errors.New("social: screened evidence capture id collided")
	}
	return seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerSocial, SnapshotID: snapshotID}, nil
}

func (s *Service) OnMatchReviewOpened(ctx context.Context, event seller.MatchReviewOpened) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("social: MatchReviewOpened requires the seller transaction")
	}
	if event.Content.Kind != seller.ContentPost {
		return nil
	}
	ref, ok := event.EvidenceSnapshots[event.Content]
	if !ok {
		return fmt.Errorf("social: match review for post %s carries no frozen evidence", event.Content.ID)
	}
	id, _, err := s.snapshotOf(ctx, ref, event.Content.ID, event.StoreID)
	if err != nil {
		return err
	}
	return s.place(ctx, id, preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID})
}

func (s *Service) Unchanged(ctx context.Context, current store.SocialPost, evidence seller.EvidenceSnapshotRef) (bool, error) {
	if evidence.OwnerKind != seller.EvidenceOwnerSocial {
		return false, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, []uuid.UUID{evidence.SnapshotID})
	if err != nil || len(rows) != 1 || rows[0].ContentID != current.ID {
		return false, err
	}
	var frozen Content
	if err := json.Unmarshal(rows[0].Content, &frozen); err != nil {
		return false, fmt.Errorf("social: decode evidence snapshot: %w", err)
	}
	if frozen.Body != current.Body {
		return false, nil
	}
	var before, after []uuid.UUID
	for _, image := range frozen.Images {
		before = append(before, image.OriginalAssetID)
	}
	if current.ImageAssetID != nil {
		after = append(after, *current.ImageAssetID)
	}
	slices.SortFunc(before, func(a, b uuid.UUID) int { return a.Compare(b) })
	return slices.Equal(slices.Compact(before), after), nil
}
