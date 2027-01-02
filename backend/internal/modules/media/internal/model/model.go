package model

import (
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var ErrNotSecure = errors.New("media：不是機敏資產")

var ErrNoKeyring = errors.New("media：沒有設定 KEK，不能處理機敏資產")

type Uploader struct {
	AccountID ids.AccountID
	AdminID   uuid.UUID

	Store ids.StoreID
}

var ErrUploadAlreadyConfirmed = errors.New("media：上傳已在別的 transaction 確認")

type confirmedElsewhere struct{ err error }

func (e *confirmedElsewhere) Error() string        { return e.err.Error() }
func (e *confirmedElsewhere) Unwrap() error        { return e.err }
func (e *confirmedElsewhere) Is(target error) bool { return target == ErrUploadAlreadyConfirmed }

func MarkConfirmedElsewhere(err error) error { return &confirmedElsewhere{err} }

var ErrAssetNotFound = errors.New("media：資產不存在")

type CopyStatus string

const (
	CopyPending   CopyStatus = "PENDING"
	CopyCompleted CopyStatus = "COMPLETED"
	CopyFailed    CopyStatus = "FAILED"
)

const TransactionLockTimeout = 100 * time.Millisecond
