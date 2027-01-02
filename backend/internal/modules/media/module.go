package media

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/reclaim"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/secure"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/upload"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type (
	Visibility = model.Visibility
	CopyStatus = model.CopyStatus

	UploadState = model.UploadState

	RejectReason = model.RejectReason

	BeginInput = upload.BeginInput

	SecureUploadResult = upload.SecureResult

	SecureBeginResult = upload.SecureBeginResult

	SecureChunkResult = upload.SecureChunkResult

	PutPublicResult = upload.PublicPutResult

	Keyring = secure.Keyring

	BeginResult = upload.BeginResult

	UploadStatus = upload.Status

	AssetState = model.AssetState

	ConfirmedAsset = upload.ConfirmedAsset

	ProcessInput = upload.ProcessInput

	ProcessResult = upload.ProcessResult

	GCResult = reclaim.Result

	ObjectStore = storage.Supplier
)

type ImageFingerprint = upload.ImageFingerprint

const (
	VisibilityPublic = model.VisibilityPublic
	VisibilitySecure = model.VisibilitySecure

	AssetStaged   = model.AssetStaged
	AssetActive   = model.AssetActive
	AssetDeleting = model.AssetDeleting
	AssetDeleted  = model.AssetDeleted

	CopyPending   = model.CopyPending
	CopyCompleted = model.CopyCompleted
	CopyFailed    = model.CopyFailed

	UploadPending   = model.StatePending
	UploadUploading = model.StateUploading
	UploadUploaded  = model.StateUploaded
	UploadReady     = model.StateReady
	UploadRejected  = model.StateRejected
	UploadConfirmed = model.StateConfirmed
	UploadDeleting  = model.StateDeleting
	UploadDeleted   = model.StateDeleted

	RejectUnrecognizedFormat = model.RejectUnrecognizedFormat
	RejectSizeMismatch       = model.RejectSizeMismatch
	RejectChecksumMismatch   = model.RejectChecksumMismatch
	RejectProcessingFailed   = model.RejectProcessingFailed
	RejectExpired            = model.RejectExpired

	MaxPublicUploadSize = model.MaxPublicUploadSize

	UploadTTL = model.UploadTTL

	StuckUploadGrace = model.StuckUploadGrace

	ProcessQueue        = model.ProcessQueue
	ProcessQueueWorkers = model.ProcessQueueWorkers

	ProcessMaxAttempts = upload.MaxAttempts

	MaxSecureUploadSize     = model.MaxSecureUploadSize
	SecureChunkSize         = model.SecureChunkSize
	SecureUploadConcurrency = model.SecureUploadConcurrency
	SecureUploadTimeout     = model.DirectPutTimeout
)

func ParseKeyring(s string) (*Keyring, error) { return secure.ParseKeyring(s) }

type StoreConfig = storage.Config

func StoreConfigFromEnv(e *config.Env) StoreConfig { return storage.ConfigFromEnv(e) }

func OpenStore(cfg StoreConfig) (*ObjectStore, error) {
	s, err := storage.New(cfg)
	if err != nil {
		return nil, err
	}
	return storage.Wrap(s), nil
}

func Queues() map[string]int { return map[string]int{ProcessQueue: ProcessQueueWorkers} }

var (
	ErrInTransaction = model.ErrInTransaction

	ErrNoKeyring = model.ErrNoKeyring

	ErrNoTransaction = model.ErrNoTransaction
	ErrAssetNotFound = model.ErrAssetNotFound
)

func Permanent(reason RejectReason, err error) error { return model.Permanent(reason, err) }

type Deps struct {
	DB   *db.DB
	Jobs *jobs.Client

	Store *ObjectStore

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger

	Keyring *Keyring
}

type Module struct {
	upload  *upload.Service
	reclaim *reclaim.Service
}

func New(d Deps) *Module {
	required.Deps("media.New", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Store": d.Store == nil, "NewID": d.NewID == nil, "Now": d.Now == nil})
	return newModule(d, nil)
}

func newModule(d Deps, process upload.ProcessFunc) *Module {
	required.Deps("media.newModule", map[string]bool{"Logger": d.Logger == nil})
	var queue jobs.Enqueuer
	if d.Jobs != nil {
		queue = d.Jobs
	}
	store := storage.Of(d.Store)
	if process == nil && store != nil {
		process = upload.NewProcessor(store)
	}
	return &Module{
		upload: upload.New(upload.Deps{
			DB: d.DB, Jobs: queue, Store: store, Process: process, NewID: d.NewID, Now: d.Now, Logger: d.Logger, Keyring: d.Keyring,
		}),
		reclaim: reclaim.New(reclaim.Deps{DB: d.DB, Store: store, Now: d.Now, Logger: d.Logger}),
	}
}

func (m *Module) BeginUpload(ctx context.Context, uploader Uploader, in BeginInput) (BeginResult, error) {
	return m.upload.Begin(ctx, uploader, in)
}

func (m *Module) BeginSecureUpload(ctx context.Context, uploader Uploader, size int64) (SecureBeginResult, error) {
	return m.upload.BeginSecureUpload(ctx, uploader, size)
}

func (m *Module) PutSecureChunk(ctx context.Context, uploader Uploader, token string, index int, body io.Reader, length int64) (SecureChunkResult, error) {
	return m.upload.PutSecureChunk(ctx, uploader, token, index, body, length)
}

func (m *Module) PutSecure(ctx context.Context, uploader Uploader, body io.Reader, size int64) (SecureUploadResult, error) {
	return m.upload.PutSecure(ctx, uploader, body, size)
}

func (m *Module) PutPublic(ctx context.Context, uploader Uploader, body io.Reader) (PutPublicResult, error) {
	return m.upload.PutPublic(ctx, uploader, body)
}

func (m *Module) ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error) {
	return m.upload.ReadSecure(ctx, assetID)
}

func (m *Module) ReadStagedSecure(ctx context.Context, uploader Uploader, token string) (io.ReadCloser, error) {
	return m.upload.ReadStagedSecure(ctx, uploader, token)
}

func (m *Module) RewrapDEKs(ctx context.Context) (int, error) { return m.upload.RewrapDEKs(ctx) }

func (m *Module) CompleteUpload(ctx context.Context, uploader Uploader, token string) error {
	return m.upload.Complete(ctx, uploader, token)
}

func (m *Module) GetUpload(ctx context.Context, uploader Uploader, token string) (UploadStatus, error) {
	return m.upload.Get(ctx, uploader, token)
}

func (m *Module) Confirm(ctx context.Context, uploader Uploader, token string, want Visibility) (ConfirmedAsset, error) {
	return m.upload.Confirm(ctx, uploader, token, want)
}

func (m *Module) MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error {
	return m.reclaim.MarkDeleted(ctx, assetIDs)
}

func (m *Module) CopyPublic(ctx context.Context, uploader Uploader, sourceID ids.AssetID) (PutPublicResult, error) {
	return m.upload.CopyPublic(ctx, uploader, sourceID)
}

func (m *Module) ImageFingerprints(ctx context.Context, q db.DBTX, assetIDs []ids.AssetID) (map[ids.AssetID]ImageFingerprint, error) {
	return m.upload.ImageFingerprints(ctx, q, assetIDs)
}

func (m *Module) CopyToSecure(ctx context.Context, uploader Uploader, sourceID ids.AssetID) (ids.AssetID, error) {
	return m.upload.CopyToSecure(ctx, uploader, sourceID)
}

func (m *Module) CopyStatus(ctx context.Context, copyID ids.AssetID) (CopyStatus, error) {
	return m.upload.CopyStatus(ctx, copyID)
}

func (m *Module) ProcessCopies(ctx context.Context) (int, error) { return m.upload.ProcessCopies(ctx) }

func (m *Module) ProcessUpload(ctx context.Context, uploadID ids.UploadID, attempt, maxAttempts int) error {
	return m.upload.Process(ctx, uploadID, attempt, maxAttempts)
}

func (m *Module) CollectGarbage(ctx context.Context) (GCResult, error) {
	return m.reclaim.CollectGarbage(ctx)
}

func (m *Module) ApplyDeletions(ctx context.Context) (int, error) {
	return m.reclaim.ApplyDeletions(ctx)
}

func (m *Module) AssetState(ctx context.Context, assetID ids.AssetID) (AssetState, error) {
	return m.upload.AssetState(ctx, assetID)
}

func AssetStateOf(ctx context.Context, d *db.DB, assetID ids.AssetID) (AssetState, error) {
	return upload.AssetStateOf(ctx, d, assetID)
}

func CountAssetsInState(ctx context.Context, d *db.DB, want AssetState) (int, error) {
	return upload.CountAssetsInState(ctx, d, want)
}

func (m *Module) DeleteAssets(ctx context.Context) (int, error) { return m.reclaim.DeleteAssets(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) {
	upload.AddWorkers(workers, m.upload)
	reclaim.AddWorkers(workers, m.reclaim)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return append(reclaim.PeriodicJobs(), upload.PeriodicJobs()...)
}
