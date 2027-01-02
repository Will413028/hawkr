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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const storeAuthor = "STORE"

type Media interface {
	CopyToSecure(context.Context, media.Uploader, ids.AssetID) (ids.AssetID, error)
	MarkDeleted(context.Context, []ids.AssetID) error
}

var _ Media = (*media.Module)(nil)

var ErrEvidenceTargetNotFound = errors.New("review: evidence target not found")

type Ref struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

type FreezeInput struct {
	CaptureID  uuid.UUID
	Holder     preservation.Holder
	AccountID  ids.AccountID
	CapturedAt time.Time
	Refs       []Ref
}

type ReportInput struct {
	AccountID  ids.AccountID
	CapturedAt time.Time
	Ref        Ref
}

type Target struct {
	tx         db.DBTX
	accountID  ids.AccountID
	capturedAt time.Time
	ref        Ref
}

type Content struct {
	Body       string        `json:"body"`
	AuthoredAt time.Time     `json:"authored_at"`
	ProductID  ids.ProductID `json:"product_id,omitempty"`
	ReviewerID ids.BuyerID   `json:"reviewer_id,omitzero"`
	Rating     int           `json:"rating,omitempty"`
	Images     []Image       `json:"images,omitempty"`
	ReplyBody  string        `json:"reply_body,omitempty"`
}

type Image struct {
	OriginalAssetID ids.AssetID `json:"original_asset_id"`
	SecureAssetID   ids.AssetID `json:"secure_asset_id"`
}

type Excerpt struct {
	SnapshotID uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    ids.StoreID
	Excerpt    string
	ImageCount int32
	AuthoredAt time.Time
}

type Snapshot struct {
	ID         uuid.UUID
	Kind       contentkind.Kind
	ContentID  uuid.UUID
	StoreID    ids.StoreID
	AuthorKind string
	AuthorID   uuid.UUID
	CapturedAt time.Time
	Content    Content
}

type Service struct {
	db        *db.DB
	media     Media
	pres      *preservation.Module
	holds     pevidence.Holds[preservation.Owner, preservation.Holder]
	retention pevidence.Retention[preservation.Owner]
	now       func() time.Time
	newID     func() uuid.UUID
}

func New(database *db.DB, pres *preservation.Module, media Media, parties retention.PartyAccounts, now func() time.Time, newID func() uuid.UUID) *Service {
	s := &Service{db: database, media: media, pres: pres, now: now, newID: newID}
	s.holds = pevidence.Holds[preservation.Owner, preservation.Holder]{Registry: pres, Owner: preservation.OwnerReview, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention[preservation.Owner]{Gate: retention.NewGate(pres, parties), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerReview, Media: media, Now: now, SecureIDs: secureImageIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) Freeze(ctx context.Context, in FreezeInput) ([]Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("review: evidence freeze requires the caller's transaction")
	}
	if in.CaptureID == uuid.Nil() || in.Holder.ID == uuid.Nil() || (in.CaptureID != uuid.Nil() && in.Holder.ID != in.CaptureID) || (in.Holder.Kind != preservation.HolderMeasure && in.Holder.Kind != preservation.HolderReportCase) {
		return nil, errors.New("review: invalid evidence capture")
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
		row, exists, err := s.freezeOne(ctx, in, ref)
		if err != nil {
			return nil, err
		}
		if exists {
			if err := s.holds.Place(ctx, row.ID, in.Holder); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *Service) LockTarget(ctx context.Context, in ReportInput) (Target, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return Target{}, errors.New("review: evidence freeze requires the caller's transaction")
	}
	if err := s.lockRef(ctx, in.Ref); err != nil {
		return Target{}, err
	}
	return Target{tx: tx, accountID: in.AccountID, capturedAt: in.CapturedAt, ref: in.Ref}, nil
}

func (s *Service) FreezeReport(ctx context.Context, current Target, caseID ids.CaseID) (Snapshot, error) {
	if tx, ok := db.TxFrom(ctx); !ok || current.tx != tx {
		return Snapshot{}, errors.New("review: evidence freeze requires the transaction that locked the target")
	}
	if caseID.IsZero() {
		return Snapshot{}, errors.New("review: report capture returned an empty case id")
	}
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()}
	row, _, err := s.freezeLocked(ctx, FreezeInput{CaptureID: caseID.UUID(), Holder: holder, AccountID: current.accountID, CapturedAt: current.capturedAt}, current.ref)
	if err != nil {
		return Snapshot{}, err
	}
	return row, s.holds.Place(ctx, row.ID, holder)
}

func (s *Service) lockRef(ctx context.Context, ref Ref) error {
	if ref.Kind != contentkind.ReviewReply && string(ref.Kind) != "REVIEW" {
		return fmt.Errorf("review: %s is not a review target", ref.Kind)
	}
	if _, err := s.q(ctx).LockReviewForEvidence(ctx, ref.ID); errors.Is(err, pgx.ErrNoRows) {
		return ErrEvidenceTargetNotFound
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) freezeOne(ctx context.Context, in FreezeInput, ref Ref) (Snapshot, bool, error) {
	if err := s.lockRef(ctx, ref); err != nil {
		return Snapshot{}, false, err
	}
	return s.freezeLocked(ctx, in, ref)
}

func (s *Service) freezeLocked(ctx context.Context, in FreezeInput, ref Ref) (Snapshot, bool, error) {
	q := s.q(ctx)
	if string(ref.Kind) == "REVIEW" {
		return s.freezeReview(ctx, in, ref)
	}
	r, err := q.ReplyForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, fmt.Errorf("review: locked review %s is missing", ref.ID)
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	if r.ReplyContent == nil || r.RepliedAt == nil {
		return Snapshot{}, false, ErrEvidenceTargetNotFound
	}
	content := Content{Body: *r.ReplyContent, AuthoredAt: r.RepliedAt.UTC(), ProductID: r.ProductID, ReviewerID: r.BuyerID}
	contentHash, err := hashContent(ref.Kind, content, r.StoreID, storeAuthor, r.StoreID.UUID(), nil)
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
		StoreID: r.StoreID, AuthorKind: storeAuthor, AuthorID: r.StoreID.UUID(),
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
	return Snapshot{ID: id, Kind: ref.Kind, ContentID: ref.ID, StoreID: r.StoreID, AuthorKind: storeAuthor, AuthorID: r.StoreID.UUID(), CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func (s *Service) freezeReview(ctx context.Context, in FreezeInput, ref Ref) (Snapshot, bool, error) {
	q := s.q(ctx)
	r, err := q.ReviewForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, fmt.Errorf("review: locked review %s is missing", ref.ID)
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
	originalIDs := append([]ids.AssetID(nil), ids.FromSlice[ids.AssetID](r.AssetIds)...)
	contentHash, err := hashContent(ref.Kind, content, r.StoreID, "BUYER", r.BuyerID.UUID(), originalIDs)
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
	copyIDs := make([]ids.AssetID, 0, len(r.AssetIds))
	for _, originalID := range originalIDs {
		if s.media == nil {
			return Snapshot{}, false, errors.New("review: evidence media is unavailable")
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{AccountID: in.AccountID}, originalID)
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
		StoreID: r.StoreID, AuthorKind: "BUYER", AuthorID: r.BuyerID.UUID(),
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
	return Snapshot{ID: rowID, Kind: ref.Kind, ContentID: ref.ID, StoreID: r.StoreID, AuthorKind: "BUYER", AuthorID: r.BuyerID.UUID(), CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func hashContent(kind contentkind.Kind, content Content, storeID ids.StoreID, authorKind string, authorID uuid.UUID, imageIDs []ids.AssetID) ([32]byte, error) {
	encoded, err := json.Marshal(struct {
		Kind       contentkind.Kind `json:"kind"`
		Content    Content          `json:"content"`
		StoreID    ids.StoreID      `json:"store_id"`
		AuthorKind string           `json:"author_kind"`
		AuthorID   uuid.UUID        `json:"author_id"`
		ImageIDs   []ids.AssetID    `json:"image_ids"`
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
	return s.holds.Place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) Excerpts(ctx context.Context, idList []uuid.UUID, excerptRunes int32) ([]Excerpt, error) {
	if len(idList) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceExcerptsByIDs(ctx, store.ListEvidenceExcerptsByIDsParams{Ids: idList, ExcerptRunes: excerptRunes})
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
		out = append(out, Excerpt{SnapshotID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: ids.From[ids.StoreID](row.StoreID), Excerpt: row.Excerpt, ImageCount: row.ImageCount, AuthoredAt: authoredAt})
	}
	return out, nil
}

func (s *Service) Snapshots(ctx context.Context, idList []uuid.UUID) ([]Snapshot, error) {
	if len(idList) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, idList)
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

func (s *Service) SnapshotsByIDs(ctx context.Context, idList []uuid.UUID) ([]Snapshot, error) {
	return s.Snapshots(ctx, idList)
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: limit})
		out := make([]pevidence.Row, len(rows))
		for i, r := range rows {
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID), Buyers: pevidence.Parties(ids.From[ids.BuyerID](r.AuthorBuyerID), ids.From[ids.BuyerID](r.ReviewBuyerID))}
		}
		return out, err
	})
}

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, buyerID ids.BuyerID) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, _ time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimEvidenceSnapshotsOfAuthor(ctx, store.ClaimEvidenceSnapshotsOfAuthorParams{AuthorID: buyerID.UUID(), AfterID: after, MaxRows: limit})
		out := make([]pevidence.Row, len(rows))
		for i, r := range rows {
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID), Buyers: pevidence.Parties(ids.From[ids.BuyerID](r.AuthorBuyerID), ids.From[ids.BuyerID](r.ReviewBuyerID))}
		}
		return out, err
	})
}

func (s Snapshot) SecureImageIDs() []ids.AssetID { return s.Content.secureImageIDs() }

func (c Content) secureImageIDs() []ids.AssetID {
	idList := make([]ids.AssetID, len(c.Images))
	for i, image := range c.Images {
		idList[i] = image.SecureAssetID
	}
	return pevidence.ImageIDs(idList...)
}

func secureImageIDs(raw []byte) ([]ids.AssetID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("review: decode evidence copies: %w", err)
	}
	return content.secureImageIDs(), nil
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }

type CleanupArgs struct{}

var cleanupHolds = retention.Policy[pevidence.Row]{Job: "review.cleanup_evidence_snapshots", Buyers: pevidence.BuyersOf, Stores: pevidence.StoresOf}

func (CleanupArgs) Kind() string { return "review.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }
