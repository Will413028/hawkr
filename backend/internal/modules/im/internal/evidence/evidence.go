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

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	holdSource = "im.evidence_snapshot"
	batchSize  = 100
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

type Image struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
}

type Content struct {
	Body           string    `json:"body"`
	AuthoredAt     time.Time `json:"authored_at"`
	ConversationID uuid.UUID `json:"conversation_id"`
	Seq            int64     `json:"seq"`
	Images         []Image   `json:"images,omitempty"`
	Context        []Context `json:"context,omitempty"`
}

type Context struct {
	Seq        int64     `json:"seq"`
	SenderKind string    `json:"sender_kind"`
	SenderID   int64     `json:"sender_id"`
	Type       string    `json:"type"`
	Body       string    `json:"body,omitempty"`
	SentAt     time.Time `json:"sent_at"`
	Hidden     bool      `json:"hidden"`
	Erased     bool      `json:"erased"`
	Images     []Image   `json:"images,omitempty"`
}

type EvidenceImageUnavailableError struct {
	ContentID uuid.UUID
}

func (e *EvidenceImageUnavailableError) Error() string {
	return fmt.Sprintf("im: evidence image unavailable for content %s", e.ContentID)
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

func (s *Service) LockReportTarget(ctx context.Context, id uuid.UUID) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("im: report evidence target lock requires the caller's transaction")
	}
	_, err := s.q(ctx).LockReportTarget(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("chat report target not found")
	}
	return err
}

func (s *Service) Freeze(ctx context.Context, in FreezeInput) ([]Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("im: evidence freeze requires the caller's transaction")
	}
	if (in.CaptureID == uuid.Nil() && in.PrepareCapture == nil) || (in.Holder.ID == uuid.Nil() && in.PrepareCapture == nil) || (in.Holder.Kind != preservation.HolderMeasure && in.Holder.Kind != preservation.HolderReportCase) {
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

func (s *Service) FreezeReported(ctx context.Context, in FreezeInput, reported model.ReportedMessage) (Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return Snapshot{}, errors.New("im: report evidence freeze requires the caller's transaction")
	}
	if in.Holder.Kind != preservation.HolderReportCase || (in.CaptureID == uuid.Nil() && in.PrepareCapture == nil) || (in.CaptureID != uuid.Nil() && in.Holder.ID != in.CaptureID) || in.AccountID <= 0 || in.CapturedAt.IsZero() {
		return Snapshot{}, errors.New("im: invalid report evidence freeze input")
	}
	q := s.q(ctx)
	content := Content{Body: reported.Message.Text, AuthoredAt: reported.Message.CreatedAt.UTC(), ConversationID: reported.ConversationID, Seq: reported.Message.Seq, Images: []Image{}, Context: make([]Context, len(reported.Context))}
	if in.PrepareCapture != nil {
		id, err := in.PrepareCapture(ctx)
		if err != nil {
			return Snapshot{}, err
		}
		if id == uuid.Nil() {
			return Snapshot{}, errors.New("im: report capture returned an empty case id")
		}
		in.CaptureID = id
		in.Holder.ID = id
		in.PrepareCapture = nil
	}
	type contextHash struct {
		Seq        int64
		SenderKind string
		SenderID   int64
		Type       string
		Body       string
		SentAt     time.Time
		Hidden     bool
		Erased     bool
		ImageIDs   []uuid.UUID
	}
	contextHashes := make([]contextHash, len(reported.Context))
	var targetImageID *uuid.UUID
	if reported.Message.AssetID != "" {
		id, err := uuid.Parse(reported.Message.AssetID)
		if err != nil {
			return Snapshot{}, fmt.Errorf("im: evidence media reference %q: %w", reported.Message.AssetID, err)
		}
		targetImageID = &id
	}
	for i, message := range reported.Context {
		entry := contextHash{Seq: message.Seq, SenderKind: string(message.SenderKind), SenderID: message.SenderID, Type: string(message.Type), SentAt: message.CreatedAt.UTC(), Hidden: message.Hidden, Erased: message.Erased, ImageIDs: []uuid.UUID{}}
		if !message.Hidden && !message.Erased {
			entry.Body = message.Text
			if message.AssetID != "" {
				id, err := uuid.Parse(message.AssetID)
				if err != nil {
					return Snapshot{}, fmt.Errorf("im: evidence media reference %q: %w", message.AssetID, err)
				}
				entry.ImageIDs = append(entry.ImageIDs, id)
			}
		}
		contextHashes[i] = entry
	}
	authorID, authorKind := reported.StoreID, string(model.PartyStore)
	if reported.Message.SenderKind == model.PartyBuyer {
		authorID, authorKind = reported.BuyerID, string(model.PartyBuyer)
	}
	hashBytes, err := json.Marshal(struct {
		Content    Content       `json:"content"`
		ImageIDs   []uuid.UUID   `json:"image_ids"`
		Context    []contextHash `json:"context"`
		StoreID    int64         `json:"store_id"`
		AuthorKind string        `json:"author_kind"`
		AuthorID   int64         `json:"author_id"`
	}{Content: content, ImageIDs: func() []uuid.UUID {
		if targetImageID == nil {
			return []uuid.UUID{}
		}
		return []uuid.UUID{*targetImageID}
	}(), Context: contextHashes, StoreID: reported.StoreID, AuthorKind: authorKind, AuthorID: authorID})
	if err != nil {
		return Snapshot{}, err
	}
	contentHash := sha256.Sum256(hashBytes)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(contentkind.ChatMessage), ContentID: reported.Message.ID, ContentSha256: contentHash[:]})
	if err == nil {
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.placeLocked(ctx, snapshot.ID, in.Holder)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, err
	}
	copyIDs := make([]uuid.UUID, 0, len(reported.Context)+1)
	secureByOriginal := map[uuid.UUID]uuid.UUID{}
	copyImage := func(contentID uuid.UUID, raw string) (Image, error) {
		originalID, err := uuid.Parse(raw)
		if err != nil {
			return Image{}, fmt.Errorf("im: evidence media reference %q: %w", raw, err)
		}
		if secureID, ok := secureByOriginal[originalID]; ok {
			return Image{OriginalAssetID: originalID, SecureAssetID: secureID}, nil
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, originalID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Image{}, &EvidenceImageUnavailableError{ContentID: contentID}
			}
			return Image{}, err
		}
		secureByOriginal[originalID] = secureID
		copyIDs = append(copyIDs, secureID)
		return Image{OriginalAssetID: originalID, SecureAssetID: secureID}, nil
	}
	if reported.Message.AssetID != "" {
		image, err := copyImage(reported.Message.ID, reported.Message.AssetID)
		if err != nil {
			return Snapshot{}, err
		}
		content.Images = append(content.Images, image)
	}
	for i, message := range reported.Context {
		contextMessage := Context{Seq: message.Seq, SenderKind: string(message.SenderKind), SenderID: message.SenderID, Type: string(message.Type), SentAt: message.CreatedAt.UTC(), Hidden: message.Hidden, Erased: message.Erased}
		if !message.Hidden && !message.Erased {
			contextMessage.Body = message.Text
			if message.AssetID != "" {
				image, err := copyImage(message.ID, message.AssetID)
				if err != nil {
					return Snapshot{}, err
				}
				contextMessage.Images = []Image{image}
			}
		}
		content.Context[i] = contextMessage
	}
	rowID := s.newID()
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, fmt.Errorf("im: encode report evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: rowID, CaptureID: in.CaptureID, ContentKind: string(contentkind.ChatMessage), ContentID: reported.Message.ID,
		StoreID: reported.StoreID, AuthorKind: authorKind, AuthorID: authorID, CapturedAt: in.CapturedAt.UTC(), Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, err
	}
	if inserted == 0 {
		if len(copyIDs) > 0 {
			if err := s.media.MarkDeleted(ctx, copyIDs); err != nil {
				return Snapshot{}, err
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(contentkind.ChatMessage), ContentID: reported.Message.ID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, err
		}
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.placeLocked(ctx, snapshot.ID, in.Holder)
	}
	if len(copyIDs) > 0 {
		if err := s.media.HoldIndefinitely(ctx, copyIDs, holdSource, rowID); err != nil {
			return Snapshot{}, err
		}
	}
	if err := s.placeLocked(ctx, rowID, in.Holder); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: rowID, Kind: contentkind.ChatMessage, ContentID: reported.Message.ID, StoreID: reported.StoreID, AuthorKind: authorKind, AuthorID: authorID, CapturedAt: in.CapturedAt.UTC(), Content: content}, nil
}

func (s *Service) freezeOne(ctx context.Context, in *FreezeInput, ref Ref) (Snapshot, bool, error) {
	if ref.Kind != contentkind.ChatMessage {
		return Snapshot{}, false, fmt.Errorf("im: %s is not a chat message", ref.Kind)
	}
	q := s.q(ctx)
	m, err := q.MessageForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		if in.Holder.Kind == preservation.HolderReportCase {
			return Snapshot{}, false, apperr.NotFound("chat evidence target not found")
		}
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	if m.ErasedAt != nil {
		if in.Holder.Kind == preservation.HolderReportCase {
			return Snapshot{}, false, apperr.NotFound("chat evidence target not found")
		}
		return Snapshot{}, false, nil
	}
	if in.PrepareCapture != nil {
		id, err := in.PrepareCapture(ctx)
		if err != nil {
			return Snapshot{}, false, err
		}
		if id == uuid.Nil() {
			return Snapshot{}, false, errors.New("im: report capture returned an empty case id")
		}
		in.CaptureID = id
		in.Holder.ID = id
		in.PrepareCapture = nil
	}
	body := ""
	if m.Content != nil {
		body = *m.Content
	}
	content := Content{Body: body, AuthoredAt: m.CreatedAt.UTC(), ConversationID: m.ConversationID, Seq: m.Seq, Images: []Image{}}
	var originalIDs []uuid.UUID
	if m.ImageAssetID != nil {
		originalIDs = append(originalIDs, *m.ImageAssetID)
	}
	authorID := m.StoreID
	if m.SenderKind == "BUYER" {
		authorID = m.BuyerID
	}
	hashBytes, err := json.Marshal(struct {
		Content    Content     `json:"content"`
		ImageIDs   []uuid.UUID `json:"image_ids"`
		StoreID    int64       `json:"store_id"`
		AuthorKind string      `json:"author_kind"`
		AuthorID   int64       `json:"author_id"`
	}{Content: content, ImageIDs: originalIDs, StoreID: m.StoreID, AuthorKind: m.SenderKind, AuthorID: authorID})
	if err != nil {
		return Snapshot{}, false, err
	}
	contentHash := sha256.Sum256(hashBytes)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
	if err == nil {
		row, err := s.reuseSnapshot(ctx, existing)
		return row, err == nil, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, false, err
	}
	rowID := s.newID()
	copyIDs := make([]uuid.UUID, 0, 1)
	if m.ImageAssetID != nil {
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, *m.ImageAssetID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, false, &EvidenceImageUnavailableError{ContentID: ref.ID}
			}
			return Snapshot{}, false, fmt.Errorf("im: copy evidence image %s: %w", *m.ImageAssetID, err)
		}
		content.Images = append(content.Images, Image{OriginalAssetID: *m.ImageAssetID, SecureAssetID: secureID})
		copyIDs = append(copyIDs, secureID)
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("im: encode evidence snapshot: %w", err)
	}
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: rowID, CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID,
		StoreID: m.StoreID, AuthorKind: m.SenderKind, AuthorID: authorID,
		CapturedAt: in.CapturedAt.UTC(), Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, false, err
	}
	if inserted == 0 {
		if len(copyIDs) > 0 {
			if err := s.media.MarkDeleted(ctx, copyIDs); err != nil {
				return Snapshot{}, false, fmt.Errorf("im: delete losing evidence copies: %w", err)
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, ContentKind: string(ref.Kind), ContentID: ref.ID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, false, err
		}
		row, err := s.reuseSnapshot(ctx, existing)
		return row, err == nil, err
	}
	if len(copyIDs) > 0 {
		if err := s.media.HoldIndefinitely(ctx, copyIDs, holdSource, rowID); err != nil {
			return Snapshot{}, false, fmt.Errorf("im: hold evidence copies: %w", err)
		}
	}
	return Snapshot{ID: rowID, Kind: ref.Kind, ContentID: ref.ID, StoreID: m.StoreID, AuthorKind: m.SenderKind, AuthorID: authorID, CapturedAt: in.CapturedAt.UTC(), Content: content}, true, nil
}

func (s *Service) reuseSnapshot(ctx context.Context, row store.LockEvidenceSnapshotByHashRow) (Snapshot, error) {
	var content Content
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: row.ID, Kind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID, StoreID: row.StoreID, AuthorKind: row.AuthorKind, AuthorID: row.AuthorID, CapturedAt: row.CapturedAt, Content: content}, nil
}

func (s *Service) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return s.place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) place(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerIM, id, holder, func(ctx context.Context, id uuid.UUID) (bool, error) {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Service) placeLocked(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerIM, id, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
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
				return nil, fmt.Errorf("im：解析證據 authored_at：%w", err)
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
			return nil, fmt.Errorf("im: decode evidence snapshot: %w", err)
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
	var after uuid.UUID
	return s.sweep(ctx, func(ctx context.Context, q *store.Queries, now time.Time) ([]claimed, error) {
		rows, err := q.ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: batchSize})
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

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, kind model.PartyKind, authorID int64) (int64, error) {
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
			unheld, err := s.pres.Unheld(ctx, preservation.OwnerIM, ids, s.now().UTC())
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
		return nil, fmt.Errorf("im: decode evidence copies: %w", err)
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
		&river.PeriodicJobOpts{ID: "im.cleanup_evidence_snapshots", RunOnStart: true},
	)}
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "im.cleanup_evidence_snapshots" }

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
