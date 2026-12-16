package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const UploadTTL = time.Hour

const (
	ProcessMaxAttempts = 5
	ProcessTimeout     = 5 * time.Minute
	ProcessMaxBackoff  = 15 * time.Minute
)

const StuckUploadGrace = 3 * time.Hour

const (
	MaxPublicUploadSize int64 = 10 << 20
	MaxSecureUploadSize int64 = 100 << 20
)

const (
	MaxImagePixels    int64 = 40_000_000
	MaxAnimatedPixels int64 = 50_000_000

	MaxImageDimension = 65500
)

const (
	ProcessQueue        = "media_process"
	ProcessQueueWorkers = 2
)

const PublicPutConcurrency = 2

const SecureChunkSize = 4 << 20

const SecureUploadConcurrency = 16

const (
	DirectPutTimeout   = 5 * time.Minute
	DirectAbortTimeout = 30 * time.Second
)

const PresignTTL = 15 * time.Minute

type Visibility string

const (
	VisibilityPublic Visibility = "PUBLIC"

	VisibilitySecure Visibility = "SECURE"
)

func (v Visibility) Valid() bool { return v == VisibilityPublic || v == VisibilitySecure }

type UploadState string

const (
	StatePending UploadState = "PENDING"

	StateUploading UploadState = "UPLOADING"

	StateUploaded UploadState = "UPLOADED"

	StateReady UploadState = "READY"

	StateRejected UploadState = "REJECTED"

	StateConfirmed UploadState = "CONFIRMED"

	StateDeleting UploadState = "DELETING"

	StateDeleted UploadState = "DELETED"
)

type AssetState string

const (
	AssetStaged AssetState = "STAGED"

	AssetActive AssetState = "ACTIVE"

	AssetDeleting AssetState = "DELETING"

	AssetDeleted AssetState = "DELETED"
)

type ClaimKind string

const (
	ClaimConfirmed ClaimKind = "CONFIRMED"
	ClaimReclaimed ClaimKind = "RECLAIMED"
)

type RejectReason string

const (
	RejectUnrecognizedFormat RejectReason = "UNRECOGNIZED_FORMAT"

	RejectSizeMismatch     RejectReason = "SIZE_MISMATCH"
	RejectChecksumMismatch RejectReason = "CHECKSUM_MISMATCH"

	RejectProcessingFailed RejectReason = "PROCESSING_FAILED"

	RejectExpired RejectReason = "EXPIRED"
)

func (r RejectReason) Valid() bool {
	switch r {
	case RejectUnrecognizedFormat, RejectSizeMismatch, RejectChecksumMismatch, RejectProcessingFailed, RejectExpired:
		return true
	}
	return false
}

type PermanentError struct {
	Reason RejectReason
	Err    error
}

func (e *PermanentError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("media：處理被拒絕（%s）", e.Reason)
	}
	return fmt.Sprintf("media：處理被拒絕（%s）：%v", e.Reason, e.Err)
}

func (e *PermanentError) Unwrap() error { return e.Err }

func Permanent(reason RejectReason, err error) error {
	return &PermanentError{Reason: reason, Err: err}
}

var ErrInTransaction = errors.New("media：不得在 DB transaction 內呼叫物件儲存")

var ErrNoTransaction = errors.New("media：必須在擁有者的 transaction 內呼叫")

func RequireNoTx(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); ok {
		return ErrInTransaction
	}
	return nil
}

func RequireTx(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return ErrNoTransaction
	}
	return nil
}

func DeriveAssetState(physical AssetState, confirmed, deleteRequested bool) AssetState {
	switch physical {
	case AssetDeleted:
		return AssetDeleted
	case AssetDeleting:
		return AssetDeleting
	case AssetStaged, AssetActive:
	}
	switch {
	case deleteRequested:
		return AssetDeleting
	case confirmed:
		return AssetActive
	}
	return AssetStaged
}
