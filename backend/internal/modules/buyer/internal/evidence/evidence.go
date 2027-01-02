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
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, ids.AssetID) (ids.AssetID, error)
	MarkDeleted(context.Context, []ids.AssetID) error
}

var _ Media = (*media.Module)(nil)

type ImageUnavailableError struct {
	Err error
}

func (e *ImageUnavailableError) Error() string { return e.Err.Error() }

func (e *ImageUnavailableError) Unwrap() error { return e.Err }

type FreezeInput struct {
	BuyerID    ids.BuyerID
	AccountID  ids.AccountID
	CapturedAt time.Time
}

type Target struct {
	tx            db.DBTX
	buyerID       ids.BuyerID
	accountID     ids.AccountID
	capturedAt    time.Time
	displayName   *string
	avatarAssetID *ids.AssetID
}

type Avatar struct {
	OriginalAssetID ids.AssetID `json:"original_asset_id"`
	SecureAssetID   ids.AssetID `json:"secure_asset_id"`
}

type Content struct {
	DisplayName string  `json:"display_name"`
	Avatar      *Avatar `json:"avatar,omitempty"`
}

type Snapshot struct {
	ID         uuid.UUID
	BuyerID    ids.BuyerID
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

func New(database *db.DB, pres *preservation.Module, media Media, buyers func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error), now func() time.Time, newID func() uuid.UUID) *Service {
	s := &Service{db: database, media: media, pres: pres, now: now, newID: newID}
	s.holds = pevidence.Holds[preservation.Owner, preservation.Holder]{Registry: pres, Owner: preservation.OwnerBuyer, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention[preservation.Owner]{Gate: retention.NewBuyerGate(pres, buyers), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerBuyer, Media: media, Now: now, SecureIDs: secureAvatarIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) LockTarget(ctx context.Context, in FreezeInput) (Target, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return Target{}, errors.New("buyer: evidence freeze requires the caller's transaction")
	}
	if in.BuyerID.IsZero() || in.AccountID.IsZero() || in.CapturedAt.IsZero() {
		return Target{}, errors.New("buyer: invalid evidence freeze input")
	}
	current, err := s.q(ctx).BuyerForEvidence(ctx, in.BuyerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Target{}, apperr.ForUser(apperr.KindNotFound, text.BuyerEvidenceTargetNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return Target{}, err
	}
	return Target{tx: tx, buyerID: in.BuyerID, accountID: in.AccountID, capturedAt: in.CapturedAt, displayName: current.DisplayName, avatarAssetID: current.AvatarAssetID}, nil
}

func (s *Service) FreezeReport(ctx context.Context, current Target, caseID ids.CaseID) (Snapshot, error) {
	if tx, ok := db.TxFrom(ctx); !ok || current.tx != tx {
		return Snapshot{}, errors.New("buyer: evidence freeze requires the transaction that locked the target")
	}
	if caseID.IsZero() {
		return Snapshot{}, errors.New("buyer: report capture returned an empty case id")
	}
	q := s.q(ctx)
	content := Content{}
	if current.displayName != nil {
		content.DisplayName = *current.displayName
	}
	contentHashInput, err := json.Marshal(struct {
		DisplayName   string       `json:"display_name"`
		AvatarAssetID *ids.AssetID `json:"avatar_asset_id"`
	}{DisplayName: content.DisplayName, AvatarAssetID: current.avatarAssetID})
	if err != nil {
		return Snapshot{}, err
	}
	contentHash := sha256.Sum256(contentHashInput)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: caseID.UUID(), BuyerID: current.buyerID.UUID(), ContentSha256: contentHash[:]})
	if err == nil {
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.holds.Place(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()})
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, err
	}
	var secureID ids.AssetID
	if current.avatarAssetID != nil {
		if s.media == nil {
			return Snapshot{}, errors.New("buyer: evidence media is unavailable")
		}
		secureID, err = s.media.CopyToSecure(ctx, media.Uploader{AccountID: current.accountID}, *current.avatarAssetID)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, &ImageUnavailableError{Err: err}
			}
			return Snapshot{}, err
		}
		content.Avatar = &Avatar{OriginalAssetID: *current.avatarAssetID, SecureAssetID: secureID}
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, err
	}
	id := s.newID()
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: id, CaptureID: caseID.UUID(), BuyerID: current.buyerID.UUID(), CapturedAt: current.capturedAt.UTC(),
		Content: encoded, ContentSha256: contentHash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, err
	}
	if inserted == 0 {
		if content.Avatar != nil {
			if err := s.media.MarkDeleted(ctx, []ids.AssetID{secureID}); err != nil {
				return Snapshot{}, err
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, store.LockEvidenceSnapshotByHashParams{CaptureID: caseID.UUID(), BuyerID: current.buyerID.UUID(), ContentSha256: contentHash[:]})
		if err != nil {
			return Snapshot{}, err
		}
		snapshot, err := s.reuseSnapshot(ctx, existing)
		if err != nil {
			return Snapshot{}, err
		}
		return snapshot, s.holds.Place(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()})
	}
	if err := s.holds.Place(ctx, id, preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()}); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: id, BuyerID: current.buyerID, CapturedAt: current.capturedAt.UTC(), Content: content}, nil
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

func (s *Service) PurgeForBuyer(ctx context.Context, buyerID ids.BuyerID) error {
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

func (s Snapshot) SecureImageIDs() []ids.AssetID { return s.Content.secureImageIDs() }

func (c Content) secureImageIDs() []ids.AssetID {
	if c.Avatar == nil {
		return pevidence.ImageIDs()
	}
	return pevidence.ImageIDs(c.Avatar.SecureAssetID)
}

func secureAvatarIDs(raw []byte) ([]ids.AssetID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, err
	}
	return content.secureImageIDs(), nil
}

type CleanupArgs struct{}

var cleanupHolds = retention.Policy[pevidence.Row]{Job: "buyer.cleanup_evidence_snapshots", Buyers: pevidence.BuyersOf}

func (CleanupArgs) Kind() string { return "buyer.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }
