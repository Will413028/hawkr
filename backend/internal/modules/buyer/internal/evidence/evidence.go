package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	MarkDeleted(context.Context, []uuid.UUID) error
}

var _ Media = (*media.Module)(nil)

type ImageUnavailableError struct {
	Err error
}

func (e *ImageUnavailableError) Error() string { return e.Err.Error() }

func (e *ImageUnavailableError) Unwrap() error { return e.Err }

type FreezeInput struct {
	CaptureID      uuid.UUID
	CaseID         uuid.UUID
	BuyerID        int64
	AccountID      int64
	CapturedAt     time.Time
	PrepareCapture func(context.Context) (uuid.UUID, error)
}

type Avatar struct {
	OriginalAssetID uuid.UUID `json:"original_asset_id"`
	SecureAssetID   uuid.UUID `json:"secure_asset_id"`
}

type Content struct {
	DisplayName string  `json:"display_name"`
	Avatar      *Avatar `json:"avatar,omitempty"`
}

type Snapshot struct {
	ID         uuid.UUID
	BuyerID    int64
	CapturedAt time.Time
	Content    Content
}

type Service struct {
	db        *db.DB
	media     Media
	pres      *preservation.Registry
	holds     pevidence.Holds
	retention pevidence.Retention
	now       func() time.Time
	newID     func() uuid.UUID
}

func New(database *db.DB, media Media, buyers func(context.Context, []int64) (map[int64]int64, error), now func() time.Time, newID func() uuid.UUID) *Service {
	pres := preservation.New(database, now)
	s := &Service{db: database, media: media, pres: pres, now: now, newID: newID}
	s.holds = pevidence.Holds{Registry: pres, Owner: preservation.OwnerBuyer, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention{Gate: preservation.NewBuyerGate(pres, buyers), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerBuyer, Media: media, Now: now, SecureIDs: secureAvatarIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) FreezeReport(ctx context.Context, in FreezeInput) (Snapshot, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return Snapshot{}, errors.New("buyer: evidence freeze requires the caller's transaction")
	}
	if in.BuyerID <= 0 || in.AccountID <= 0 || (in.CaptureID == uuid.Nil() && in.PrepareCapture == nil) || (in.CaptureID != uuid.Nil() && in.CaptureID != in.CaseID) || in.CapturedAt.IsZero() {
		return Snapshot{}, errors.New("buyer: invalid evidence freeze input")
	}
	q := s.q(ctx)
	current, err := q.BuyerForEvidence(ctx, in.BuyerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, apperr.ForUser(apperr.KindNotFound, text.BuyerEvidenceTargetNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return Snapshot{}, err
	}
	if in.PrepareCapture != nil {
		id, err := in.PrepareCapture(ctx)
		if err != nil {
			return Snapshot{}, err
		}
		if id == uuid.Nil() {
			return Snapshot{}, errors.New("buyer: report capture returned an empty case id")
		}
		in.CaptureID = id
		in.CaseID = id
		in.PrepareCapture = nil
	}
	content := Content{}
	if current.DisplayName != nil {
		content.DisplayName = *current.DisplayName
	}
	contentHashInput, err := json.Marshal(struct {
		DisplayName   string     `json:"display_name"`
		AvatarAssetID *uuid.UUID `json:"avatar_asset_id"`
	}{DisplayName: content.DisplayName, AvatarAssetID: current.AvatarAssetID})
	if err != nil {
		return Snapshot{}, err
	}
	contentHash := sha256.Sum256(contentHashInput)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, BuyerID: in.BuyerID, ContentSha256: contentHash[:]})
	if err == nil {
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.holds.Place(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID})
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, err
	}
	var secureID uuid.UUID
	if current.AvatarAssetID != nil {
		if s.media == nil {
			return Snapshot{}, errors.New("buyer: evidence media is unavailable")
		}
		secureID, err = s.media.CopyToSecure(ctx, media.Uploader{ID: in.AccountID}, *current.AvatarAssetID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, &ImageUnavailableError{Err: err}
			}
			return Snapshot{}, err
		}
		content.Avatar = &Avatar{OriginalAssetID: *current.AvatarAssetID, SecureAssetID: secureID}
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, err
	}
	id := s.newID()
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: id, CaptureID: in.CaptureID, BuyerID: in.BuyerID, CapturedAt: in.CapturedAt.UTC(),
		Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, err
	}
	if inserted == 0 {
		if content.Avatar != nil {
			if err := s.media.MarkDeleted(ctx, []uuid.UUID{secureID}); err != nil {
				return Snapshot{}, err
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: in.CaptureID, BuyerID: in.BuyerID, ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, err
		}
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.holds.Place(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID})
	}
	if err := s.holds.Place(ctx, id, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID}); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: id, BuyerID: in.BuyerID, CapturedAt: in.CapturedAt.UTC(), Content: content}, nil
}

func (s *Service) reuseSnapshot(ctx context.Context, row store.LockEvidenceSnapshotByHashRow) (Snapshot, error) {
	var content Content
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: row.ID, BuyerID: row.BuyerID, CapturedAt: row.CapturedAt, Content: content}, nil
}

func (s *Service) SnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]Snapshot, error) {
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
			return nil, fmt.Errorf("buyer: decode evidence snapshot: %w", err)
		}
		out = append(out, Snapshot{ID: row.ID, BuyerID: row.BuyerID, CapturedAt: row.CapturedAt, Content: content})
	}
	return out, nil
}

func (s *Service) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return s.holds.Place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) PurgeForBuyer(ctx context.Context, buyerID int64) error {
	_, err := s.retention.SweepInTx(ctx, func(ctx context.Context, _ time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimEvidenceSnapshotsOfBuyer(ctx, store.ClaimEvidenceSnapshotsOfBuyerParams{BuyerID: buyerID, AfterID: after, MaxRows: limit})
		return rowsOf(rows, func(r store.ClaimEvidenceSnapshotsOfBuyerRow) pevidence.Row {
			return pevidence.Row{ID: r.ID, Content: r.Content, Buyers: pevidence.Parties(r.BuyerID)}
		}), err
	})
	return err
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: limit})
		return rowsOf(rows, func(r store.ClaimOldEvidenceSnapshotsRow) pevidence.Row {
			return pevidence.Row{ID: r.ID, Content: r.Content, Buyers: pevidence.Parties(r.BuyerID)}
		}), err
	})
}

func rowsOf[T any](rows []T, conv func(T) pevidence.Row) []pevidence.Row {
	out := make([]pevidence.Row, len(rows))
	for i, r := range rows {
		out[i] = conv(r)
	}
	return out
}

func secureAvatarIDs(raw []byte) ([]uuid.UUID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, err
	}
	if content.Avatar == nil {
		return nil, nil
	}
	return []uuid.UUID{content.Avatar.SecureAssetID}, nil
}

type CleanupArgs struct{}

var cleanupHolds = preservation.Policy[pevidence.Row]{Job: "buyer.cleanup_evidence_snapshots", Buyers: pevidence.BuyersOf}

func (CleanupArgs) Kind() string { return "buyer.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }
