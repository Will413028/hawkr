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
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	holdSource = "buyer.evidence_snapshot"
	batchSize  = 100
)

type Media interface {
	CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error)
	HoldIndefinitely(context.Context, []uuid.UUID, string, uuid.UUID) error
	ReleaseHold(context.Context, string, uuid.UUID) error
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
		return Snapshot{}, apperr.NotFound("buyer evidence target not found")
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
		return snapshot, s.placeLocked(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID})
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
		return snapshot, s.placeLocked(ctx, snapshot.ID, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID})
	}
	if content.Avatar != nil {
		if err := s.media.HoldIndefinitely(ctx, []uuid.UUID{secureID}, holdSource, id); err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, &ImageUnavailableError{Err: err}
			}
			return Snapshot{}, err
		}
	}
	if err := s.placeLocked(ctx, id, preservation.Holder{Kind: preservation.HolderReportCase, ID: in.CaseID}); err != nil {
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
	return s.place(ctx, id, preservation.Holder{Kind: preservation.HolderKind(holderKind), ID: holderID})
}

func (s *Service) place(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerBuyer, id, holder, func(ctx context.Context, id uuid.UUID) (bool, error) {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Service) placeLocked(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return s.pres.Place(ctx, preservation.OwnerBuyer, id, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
}

type claimedSnapshot struct {
	ID      uuid.UUID
	Content []byte
}

func (s *Service) PurgeForBuyer(ctx context.Context, buyerID int64) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("buyer: evidence purge requires the caller's transaction")
	}
	after := uuid.Nil()
	for {
		rows, err := s.q(ctx).ClaimEvidenceSnapshotsOfBuyer(ctx, store.ClaimEvidenceSnapshotsOfBuyerParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		after = rows[len(rows)-1].ID
		claimed := make([]claimedSnapshot, len(rows))
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			claimed[i] = claimedSnapshot{ID: row.ID, Content: row.Content}
			ids[i] = row.ID
		}
		unheld, err := s.pres.Unheld(ctx, preservation.OwnerBuyer, ids, s.now().UTC())
		if err != nil {
			return err
		}
		set := make(map[uuid.UUID]struct{}, len(unheld))
		for _, id := range unheld {
			set[id] = struct{}{}
		}
		eligible := make([]claimedSnapshot, 0, len(unheld))
		for _, row := range claimed {
			if _, ok := set[row.ID]; ok {
				eligible = append(eligible, row)
			}
		}
		if err := s.purge(ctx, eligible); err != nil {
			return err
		}
		if len(rows) < batchSize {
			return nil
		}
	}
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	var total int64
	after := uuid.Nil()
	for {
		var scanned, deleted int
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			now := s.now().UTC()
			rows, err := s.q(ctx).ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: batchSize})
			if err != nil {
				return err
			}
			scanned = len(rows)
			if scanned == 0 {
				return nil
			}
			after = rows[len(rows)-1].ID
			claimed := make([]claimedSnapshot, len(rows))
			ids := make([]uuid.UUID, len(rows))
			for i, row := range rows {
				claimed[i] = claimedSnapshot{ID: row.ID, Content: row.Content}
				ids[i] = row.ID
			}
			unheld, err := s.pres.Unheld(ctx, preservation.OwnerBuyer, ids, now)
			if err != nil {
				return err
			}
			set := make(map[uuid.UUID]struct{}, len(unheld))
			for _, id := range unheld {
				set[id] = struct{}{}
			}
			eligible := make([]claimedSnapshot, 0, len(unheld))
			for _, row := range claimed {
				if _, ok := set[row.ID]; ok {
					eligible = append(eligible, row)
				}
			}
			deleted = len(eligible)
			return s.purge(ctx, eligible)
		})
		if err != nil {
			return total, err
		}
		total += int64(deleted)
		if scanned < batchSize {
			return total, nil
		}
	}
}

func (s *Service) purge(ctx context.Context, rows []claimedSnapshot) error {
	for _, row := range rows {
		var content Content
		if err := json.Unmarshal(row.Content, &content); err != nil {
			return err
		}
		if content.Avatar != nil {
			if s.media == nil {
				return errors.New("buyer: evidence media is unavailable")
			}
			if err := s.media.ReleaseHold(ctx, holdSource, row.ID); err != nil {
				return err
			}
			if err := s.media.MarkDeleted(ctx, []uuid.UUID{content.Avatar.SecureAssetID}); err != nil {
				return err
			}
		}
		if err := s.q(ctx).DeleteEvidenceSnapshot(ctx, row.ID); err != nil {
			return err
		}
	}
	return nil
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "buyer.cleanup_evidence_snapshots" }
func (CleanupArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(12 * time.Hour)
}

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	service *Service
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	_, err := w.service.Cleanup(ctx)
	return err
}

func (w *cleanupWorker) Timeout(*river.Job[CleanupArgs]) time.Duration { return 30 * time.Minute }

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, &cleanupWorker{service: service})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{ID: "buyer.cleanup_evidence_snapshots", RunOnStart: true},
	)}
}
