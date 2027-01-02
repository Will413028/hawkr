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

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	pevidence "github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ImageUnavailableError struct {
	Err error
}

func (e *ImageUnavailableError) Error() string { return e.Err.Error() }

func (e *ImageUnavailableError) Unwrap() error { return e.Err }

type FreezeInput struct {
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	CapturedAt time.Time
}

type Target struct {
	tx         db.DBTX
	row        store.SellerStore
	accountID  ids.AccountID
	capturedAt time.Time
}

type Image struct {
	OriginalAssetID ids.AssetID `json:"original_asset_id"`
	SecureAssetID   ids.AssetID `json:"secure_asset_id"`
}

type Content struct {
	StoreName          string `json:"store_name"`
	Description        string `json:"description,omitempty"`
	Prize              string `json:"prize,omitempty"`
	WebsiteURL         string `json:"website_url,omitempty"`
	RegionCode         string `json:"region_code,omitempty"`
	AdministrativeArea string `json:"administrative_area,omitempty"`
	Locality           string `json:"locality,omitempty"`
	Logo               *Image `json:"logo,omitempty"`
	Cover              *Image `json:"cover,omitempty"`
}

type Snapshot struct {
	ID         uuid.UUID
	StoreID    ids.StoreID
	CapturedAt time.Time
	Content    Content
}

type Service struct {
	db        *db.DB
	media     model.Media
	exposure  *exposure.Service
	holds     pevidence.Holds[preservation.Owner, preservation.Holder]
	retention pevidence.Retention[preservation.Owner]
	now       func() time.Time
	newID     func() uuid.UUID
}

func New(database *db.DB, pres *preservation.Module, media model.Media, exposures *exposure.Service, stores func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error), now func() time.Time, newID func() uuid.UUID) *Service {
	s := &Service{db: database, media: media, exposure: exposures, now: now, newID: newID}
	s.holds = pevidence.Holds[preservation.Owner, preservation.Holder]{Registry: pres, Owner: preservation.OwnerSeller, Lock: func(ctx context.Context, id uuid.UUID) error {
		_, err := s.q(ctx).LockEvidenceSnapshotByID(ctx, id)
		return err
	}}
	s.retention = pevidence.Retention[preservation.Owner]{Gate: retention.NewStoreGate(pres, stores), Policy: cleanupHolds, DB: database, Registry: pres, Owner: preservation.OwnerSeller, Media: media, Now: now, SecureIDs: secureImageIDs, Delete: func(ctx context.Context, id uuid.UUID) error {
		return s.q(ctx).DeleteEvidenceSnapshot(ctx, id)
	}}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s *Service) LockTarget(ctx context.Context, in FreezeInput) (Target, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return Target{}, errors.New("seller: evidence freeze requires the caller's transaction")
	}
	if in.StoreID.IsZero() || in.AccountID.IsZero() || in.CapturedAt.IsZero() {
		return Target{}, errors.New("seller: invalid evidence freeze input")
	}
	notFound := apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
	q := s.q(ctx)
	row, err := q.LockStore(ctx, in.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Target{}, notFound
	}
	if err != nil {
		return Target{}, err
	}
	if row.PiiPurgedAt != nil {
		return Target{}, notFound
	}
	verdicts, err := s.exposure.Classify(ctx, q, s.now().UTC(), []store.SellerStore{row})
	if err != nil {
		return Target{}, err
	}
	if !model.HasPublicCard(row.FirstExposedAt, verdicts[0].Exposable) {
		return Target{}, notFound
	}
	return Target{tx: tx, row: row, accountID: in.AccountID, capturedAt: in.CapturedAt}, nil
}

func (s *Service) FreezeReport(ctx context.Context, current Target, caseID ids.CaseID) (Snapshot, error) {
	if tx, ok := db.TxFrom(ctx); !ok || current.tx != tx {
		return Snapshot{}, errors.New("seller: evidence freeze requires the transaction that locked the target")
	}
	if caseID.IsZero() {
		return Snapshot{}, errors.New("seller: report capture returned an empty case id")
	}
	row := current.row
	content := publicContent(row)
	hashInput, err := json.Marshal(struct {
		Content      Content      `json:"content"`
		LogoAssetID  *ids.AssetID `json:"logo_asset_id"`
		CoverAssetID *ids.AssetID `json:"cover_asset_id"`
	}{Content: content, LogoAssetID: row.LogoAssetID, CoverAssetID: row.CoverAssetID})
	if err != nil {
		return Snapshot{}, err
	}
	hash := sha256.Sum256(hashInput)
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID.UUID()}
	key := store.LockEvidenceSnapshotByHashParams{CaptureID: caseID.UUID(), StoreID: row.StoreID.UUID(), ContentSha256: hash[:]}
	q := s.q(ctx)
	existing, err := q.LockEvidenceSnapshotByHash(ctx, key)
	if err == nil {
		return s.reuse(ctx, existing, holder)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, err
	}
	var copies []ids.AssetID
	for _, image := range []struct {
		source *ids.AssetID
		into   **Image
	}{{row.LogoAssetID, &content.Logo}, {row.CoverAssetID, &content.Cover}} {
		if image.source == nil {
			continue
		}
		secureID, err := s.media.CopyToSecure(ctx, media.Uploader{AccountID: current.accountID}, *image.source)
		if err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return Snapshot{}, &ImageUnavailableError{Err: err}
			}
			return Snapshot{}, fmt.Errorf("seller: copy evidence image %s: %w", *image.source, err)
		}
		copies = append(copies, secureID)
		*image.into = &Image{OriginalAssetID: *image.source, SecureAssetID: secureID}
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return Snapshot{}, err
	}
	id := s.newID()
	inserted, err := q.InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
		ID: id, CaptureID: caseID.UUID(), StoreID: row.StoreID.UUID(), CapturedAt: current.capturedAt.UTC(),
		Content: encoded, ContentSha256: hash[:], CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return Snapshot{}, err
	}
	if inserted == 0 {
		if len(copies) > 0 {
			if err := s.media.MarkDeleted(ctx, copies); err != nil {
				return Snapshot{}, err
			}
		}
		existing, err := q.LockEvidenceSnapshotByHash(ctx, key)
		if err != nil {
			return Snapshot{}, err
		}
		return s.reuse(ctx, existing, holder)
	}
	if err := s.holds.Place(ctx, id, holder); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: id, StoreID: row.StoreID, CapturedAt: current.capturedAt.UTC(), Content: content}, nil
}

func publicContent(row store.SellerStore) Content {
	value := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	return Content{
		StoreName: value(row.StoreName), Description: value(row.Description), Prize: value(row.Prize), WebsiteURL: value(row.WebsiteUrl),
		RegionCode: value(row.RegionCode), AdministrativeArea: value(row.AdministrativeArea), Locality: value(row.Locality),
	}
}

func (s *Service) reuse(ctx context.Context, row store.LockEvidenceSnapshotByHashRow, holder preservation.Holder) (Snapshot, error) {
	snapshot, err := decode(row.ID, row.StoreID, row.CapturedAt, row.Content)
	if err != nil {
		return Snapshot{}, err
	}
	return snapshot, s.holds.Place(ctx, row.ID, holder)
}

func decode(id uuid.UUID, storeID ids.StoreID, capturedAt time.Time, raw []byte) (Snapshot, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return Snapshot{}, fmt.Errorf("seller: decode evidence snapshot: %w", err)
	}
	return Snapshot{ID: id, StoreID: storeID, CapturedAt: capturedAt, Content: content}, nil
}

func (s *Service) SnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]Snapshot, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, len(rows))
	for i, row := range rows {
		if out[i], err = decode(row.ID, row.StoreID, row.CapturedAt, row.Content); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.retention.Sweep(ctx, func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]pevidence.Row, error) {
		rows, err := s.q(ctx).ClaimOldEvidenceSnapshots(ctx, store.ClaimOldEvidenceSnapshotsParams{OlderThan: now, AfterID: after, MaxRows: limit})
		out := make([]pevidence.Row, len(rows))
		for i, r := range rows {
			out[i] = pevidence.Row{ID: r.ID, Content: r.Content, Stores: pevidence.Parties(r.StoreID)}
		}
		return out, err
	})
}

func (s Snapshot) SecureImageIDs() []ids.AssetID { return s.Content.secureImageIDs() }

func (c Content) secureImageIDs() []ids.AssetID {
	var ids []ids.AssetID
	for _, image := range []*Image{c.Logo, c.Cover} {
		if image != nil {
			ids = append(ids, image.SecureAssetID)
		}
	}
	return pevidence.ImageIDs(ids...)
}

func secureImageIDs(raw []byte) ([]ids.AssetID, error) {
	var content Content
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("seller: decode evidence copies: %w", err)
	}
	return content.secureImageIDs(), nil
}

type CleanupArgs struct{}

var cleanupHolds = retention.Policy[pevidence.Row]{Job: "seller.cleanup_evidence_snapshots", Stores: pevidence.StoresOf}

func (CleanupArgs) Kind() string { return "seller.cleanup_evidence_snapshots" }

func (CleanupArgs) InsertOpts() river.InsertOpts { return pevidence.CleanupInsertOpts() }

func AddWorkers(workers *river.Workers, service *Service) {
	river.AddWorker(workers, pevidence.CleanupWorker[CleanupArgs](service.Cleanup))
}

func PeriodicJobs() []*river.PeriodicJob { return pevidence.CleanupPeriodicJobs(CleanupArgs{}) }
