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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, ids.AssetID) (ids.AssetID, error)
	MarkDeleted(context.Context, []ids.AssetID) error
}

var _ Media = (*media.Module)(nil)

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

type Target struct {
	tx         db.DBTX
	accountID  ids.AccountID
	capturedAt time.Time
	reported   model.ReportedMessage
}

type Image struct {
	OriginalAssetID ids.AssetID `json:"original_asset_id"`
	SecureAssetID   ids.AssetID `json:"secure_asset_id"`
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
	SenderID   uuid.UUID `json:"sender_id"`
	Type       string    `json:"type"`
	Body       string    `json:"body,omitempty"`
	SentAt     time.Time `json:"sent_at"`
	Hidden     bool      `json:"hidden"`
	Erased     bool      `json:"erased"`
	Images     []Image   `json:"images,omitempty"`
}

var ErrReportTargetNotFound = errors.New("im: report evidence target not found")

type moduleName struct{}

func (moduleName) EvidenceModule() string { return "im" }

type EvidenceImageUnavailableError = pevidence.ImageUnavailableError[moduleName]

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
	s.holds = pevidence.Holds[preservation.Owner, preservation.Holder]{Registry: pres, Owner: preservation.OwnerIM, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention[preservation.Owner]{Gate: retention.NewGate(pres, parties), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerIM, Media: media, Now: now, SecureIDs: secureImageIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) LockReportTarget(ctx context.Context, id uuid.UUID) (Target, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return Target{}, errors.New("im: report evidence target lock requires the caller's transaction")
	}
	_, err := s.q(ctx).LockReportTarget(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Target{}, ErrReportTargetNotFound
	}
	if err != nil {
		return Target{}, err
	}
	return Target{tx: tx}, nil
}

func (t Target) Capturing(reported model.ReportedMessage, accountID ids.AccountID, capturedAt time.Time) (Target, error) {
	if accountID.IsZero() || capturedAt.IsZero() {
		return Target{}, errors.New("im: invalid report evidence freeze input")
	}
	t.reported, t.accountID, t.capturedAt = reported, accountID, capturedAt
	return t, nil
}

func (s *Service) FreezeReport(ctx context.Context, current Target, caseID ids.CaseID) (Snapshot, error) {
	if tx, ok := db.TxFrom(ctx); !ok || current.tx != tx {
		return Snapshot{}, errors.New("im: report evidence freeze requires the transaction that locked the target")
	}
	if caseID.IsZero() {
		return Snapshot{}, errors.New("im: report capture returned an empty case id")
	}
	in := FreezeInput{CaptureID: caseID.UUID(), Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()}, AccountID: current.accountID, CapturedAt: current.capturedAt}
	return s.freezeReported(ctx, in, current.reported)
}

func (s *Service) Freeze(ctx context.Context, in FreezeInput) ([]Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("im: evidence freeze requires the caller's transaction")
	}
	if in.CaptureID == uuid.Nil() || in.Holder.ID == uuid.Nil() || (in.Holder.Kind != preservation.HolderMeasure && in.Holder.Kind != preservation.HolderReportCase) {
		return nil, errors.New("im: invalid evidence capture")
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

func (s *Service) freezeReported(ctx context.Context, in FreezeInput, reported model.ReportedMessage) (Snapshot, error) {
	q := s.q(ctx)
	content := Content{Body: reported.Message.Text, AuthoredAt: reported.Message.CreatedAt.UTC(), ConversationID: reported.ConversationID, Seq: reported.Message.Seq, Images: []Image{}, Context: make([]Context, len(reported.Context))}
	type contextHash struct {
		Seq        int64
		SenderKind string
		SenderID   uuid.UUID
		Type       string
		Body       string
		SentAt     time.Time
		Hidden     bool
		Erased     bool
		ImageIDs   []ids.AssetID
	}
	contextHashes := make([]contextHash, len(reported.Context))
	var targetImageID *ids.AssetID
	if reported.Message.AssetID != "" {
		id, err := ids.Parse[ids.AssetID](reported.Message.AssetID)
		if err != nil {
			return Snapshot{}, fmt.Errorf("im: evidence media reference %q: %w", reported.Message.AssetID, err)
		}
		targetImageID = &id
	}
	for i, message := range reported.Context {
		entry := contextHash{Seq: message.Seq, SenderKind: string(message.SenderKind), SenderID: message.SenderID, Type: string(message.Type), SentAt: message.CreatedAt.UTC(), Hidden: message.Hidden, Erased: message.Erased, ImageIDs: []ids.AssetID{}}
		if !message.Hidden && !message.Erased {
			entry.Body = message.Text
			if message.AssetID != "" {
				id, err := ids.Parse[ids.AssetID](message.AssetID)
				if err != nil {
					return Snapshot{}, fmt.Errorf("im: evidence media reference %q: %w", message.AssetID, err)
				}
				entry.ImageIDs = append(entry.ImageIDs, id)
			}
		}
		contextHashes[i] = entry
	}
	authorID, authorKind := reported.StoreID.UUID(), string(model.PartyStore)
	if reported.Message.SenderKind == model.PartyBuyer {
		authorID, authorKind = reported.BuyerID.UUID(), string(model.PartyBuyer)
	}
	hashBytes, err := json.Marshal(struct {
		Content    Content       `json:"content"`
		ImageIDs   []ids.AssetID `json:"image_ids"`
		Context    []contextHash `json:"context"`
		StoreID    ids.StoreID   `json:"store_id"`
		AuthorKind string        `json:"author_kind"`
		AuthorID   uuid.UUID     `json:"author_id"`
	}{Content: content, ImageIDs: func() []ids.AssetID {
		if targetImageID == nil {
			return []ids.AssetID{}
		}
		return []ids.AssetID{*targetImageID}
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
		return snapshot, s.holds.Place(ctx, snapshot.ID, in.Holder)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, err
	}
	copyIDs := make([]ids.AssetID, 0, len(reported.Context)+1)
	secureByOriginal := map[ids.AssetID]ids.AssetID{}
	copyImage := func(contentID uuid.UUID, raw string) (Image, error) {
		originalID, err := ids.Parse[ids.AssetID](raw)
		if err != nil {
			return Image{}, fmt.Errorf("im: evidence media reference %q: %w", raw, err)
		}
		if secureID, ok := secureByOriginal[originalID]; ok {
			return Image{OriginalAssetID: originalID, SecureAssetID: secureID}, nil
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{AccountID: in.AccountID}, originalID)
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
		return snapshot, s.holds.Place(ctx, snapshot.ID, in.Holder)
	}
	if err := s.holds.Place(ctx, rowID, in.Holder); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: rowID, Kind: contentkind.ChatMessage, ContentID: reported.Message.ID, StoreID: reported.StoreID, AuthorKind: authorKind, AuthorID: authorID, CapturedAt: in.CapturedAt.UTC(), Content: content}, nil
}

func (s *Service) freezeOne(ctx context.Context, in FreezeInput, ref Ref) (Snapshot, bool, error) {
	if ref.Kind != contentkind.ChatMessage {
		return Snapshot{}, false, fmt.Errorf("im: %s is not a chat message", ref.Kind)
	}
	q := s.q(ctx)
	m, err := q.MessageForEvidence(ctx, ref.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		if in.Holder.Kind == preservation.HolderReportCase {
			return Snapshot{}, false, ErrReportTargetNotFound
		}
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	if m.ErasedAt != nil || m.AuthorGone {
		if in.Holder.Kind == preservation.HolderReportCase {
			return Snapshot{}, false, ErrReportTargetNotFound
		}
		return Snapshot{}, false, nil
	}
	body := ""
	if m.Content != nil {
		body = *m.Content
	}
	content := Content{Body: body, AuthoredAt: m.CreatedAt.UTC(), ConversationID: m.ConversationID, Seq: m.Seq, Images: []Image{}}
	var originalIDs []ids.AssetID
	if m.ImageAssetID != nil {
		originalIDs = append(originalIDs, *m.ImageAssetID)
	}
	authorID := m.StoreID.UUID()
	if m.SenderKind == "BUYER" {
		authorID = m.BuyerID.UUID()
	}
	hashBytes, err := json.Marshal(struct {
		Content    Content       `json:"content"`
		ImageIDs   []ids.AssetID `json:"image_ids"`
		StoreID    ids.StoreID   `json:"store_id"`
		AuthorKind string        `json:"author_kind"`
		AuthorID   uuid.UUID     `json:"author_id"`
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
	copyIDs := make([]ids.AssetID, 0, 1)
	if m.ImageAssetID != nil {
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{AccountID: in.AccountID}, *m.ImageAssetID)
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
				return nil, fmt.Errorf("im：解析證據 authored_at：%w", err)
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
			return nil, fmt.Errorf("im: decode evidence snapshot: %w", err)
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
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID), Buyers: pevidence.Parties(ids.From[ids.BuyerID](r.AuthorBuyerID), ids.From[ids.BuyerID](r.ConversationBuyerID))}
		}
		return out, err
	})
}

func (s *Service) PurgeUnheldOfAuthor(ctx context.Context, kind model.PartyKind, authorID uuid.UUID) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, _ time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimEvidenceSnapshotsOfAuthor(ctx, store.ClaimEvidenceSnapshotsOfAuthorParams{AuthorKind: string(kind), AuthorID: authorID, AfterID: after, MaxRows: limit})
		out := make([]pevidence.Row, len(rows))
		for i, r := range rows {
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID), Buyers: pevidence.Parties(ids.From[ids.BuyerID](r.AuthorBuyerID), ids.From[ids.BuyerID](r.ConversationBuyerID))}
		}
		return out, err
	})
}

func (s Snapshot) SecureImageIDs() []ids.AssetID { return s.Content.secureImageIDs() }

func (c Content) secureImageIDs() []ids.AssetID {
	messages := append([]Context{{Seq: c.Seq, Images: c.Images}}, c.Context...)
	slices.SortStableFunc(messages, func(a, b Context) int { return cmp.Compare(a.Seq, b.Seq) })
	var idList []ids.AssetID
	for _, message := range messages {
		for _, image := range message.Images {
			idList = append(idList, image.SecureAssetID)
		}
	}
	return pevidence.ImageIDs(idList...)
}

func secureImageIDs(raw []byte) ([]ids.AssetID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("im: decode evidence copies: %w", err)
	}
	return content.secureImageIDs(), nil
}

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }

type CleanupArgs struct{}

var cleanupHolds = retention.Policy[pevidence.Row]{Job: "im.cleanup_evidence_snapshots", Buyers: pevidence.BuyersOf, Stores: pevidence.StoresOf}

func (CleanupArgs) Kind() string { return "im.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }
