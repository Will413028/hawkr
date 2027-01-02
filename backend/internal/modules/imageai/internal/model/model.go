package model

import (
	"context"
	"errors"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
}

const (
	DefaultWeeklyLimit int32 = 10

	MaxWeeklyLimit int32 = 1000

	DefaultMaxConcurrent = 21
)

var ErrQuotaExhausted = errors.New("imageai：本週修圖額度已用完")

var ErrNothingToRefund = errors.New("imageai：沒有可退的修圖額度")

type Usage struct {
	Used, Limit int32

	PeriodStart time.Time

	ResetTime time.Time
}

type StyleCategory string

const (
	CategoryProduct StyleCategory = "PRODUCT"

	CategoryPost StyleCategory = "POST"
)

type Style struct {
	ID           ids.ImageStyleID
	Name, Label  string
	Prompt       string
	ThumbnailKey string
	DisplayOrder int32
}

type StyleList struct {
	DefaultPrompt string
	Styles        []Style
}

const (
	MaxImageBytes = 2 << 20

	MaxPromptRunes = 500
)

type TransformInput struct {
	StoreID  ids.StoreID
	Image    []byte
	MimeType string
	Prompt   string
}

type TransformOutput struct {
	Image    []byte
	MimeType string
	Usage    Usage
}

type AdminStyle struct {
	ID                 ids.ImageStyleID
	Name, Label        string
	Prompt             string
	Category           StyleCategory
	ThumbnailKey       string
	DisplayOrder       int32
	IsDefault, Enabled bool

	Version              int64
	CreatedAt, UpdatedAt time.Time
}

type Actor struct {
	AdminID ids.AdminID
	Action  string
}

type CreateStyleInput struct {
	Actor               Actor
	Name, Label, Prompt string
	Category            StyleCategory
	ThumbnailToken      string
	DisplayOrder        int32
	Enabled             bool
}

type UpdateStyleInput struct {
	Actor          Actor
	ID             ids.ImageStyleID
	Version        int64
	Label, Prompt  string
	ThumbnailToken string
	DisplayOrder   int32
	Enabled        bool
}

type AdminQuota struct {
	StoreID     ids.StoreID
	WeeklyLimit int32
	WeeklyUsage int32
	Memo        string
	Custom      bool
	Version     int64
	UpdatedAt   time.Time
}

type UpdateQuotaInput struct {
	Actor       Actor
	StoreID     ids.StoreID
	WeeklyLimit int32
	Memo        string
	Version     int64
}
