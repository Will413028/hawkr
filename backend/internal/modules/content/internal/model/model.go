package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type BannerActionType string

const (
	BannerActionPopup BannerActionType = "POPUP"

	BannerActionURL BannerActionType = "URL"

	BannerActionProduct BannerActionType = "PRODUCT"

	BannerActionPost BannerActionType = "POST"
)

type BannerAction struct {
	Type   BannerActionType
	Target string
}

func (a BannerAction) Product() (ids.ProductID, bool) {
	if a.Type != BannerActionProduct {
		return ids.ProductID{}, false
	}
	productID, err := ids.Parse[ids.ProductID](a.Target)
	return productID, err == nil
}

type Banner struct {
	ID              ids.BannerID
	Title           string
	ButtonText      string
	PreviewImageKey string
	PopupImageKey   string

	CanvasJSON   string
	Action       BannerAction
	DisplayOrder int32
	IsActive     bool

	StartsAt *time.Time
	EndsAt   *time.Time

	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type BannerCursor struct {
	DisplayOrder int32
	CreatedAt    time.Time
	ID           ids.BannerID
}

type BannerPage struct {
	Banners []Banner
	Next    *BannerCursor
}

type BannerInput struct {
	Title             string
	ButtonText        string
	PreviewImageToken string
	PopupImageToken   string
	CanvasJSON        string
	Action            BannerAction
	DisplayOrder      int32
	IsActive          bool
	StartsAt          *time.Time
	EndsAt            *time.Time
}

type UpdateBannerInput struct {
	AdminID ids.AdminID
	ID      ids.BannerID
	Version int64
	Banner  BannerInput
}

type AppType string

const (
	AppTypeBuyer  AppType = "BUYER"
	AppTypeSeller AppType = "SELLER"
)

func AppTypes() []AppType { return []AppType{AppTypeBuyer, AppTypeSeller} }

type AppVersionGate struct {
	AppType        AppType
	MinimumVersion string

	StoreURL    string
	NoticeTitle string
	NoticeBody  string

	Version   int64
	UpdatedAt time.Time
}

type VersionCheck struct {
	UpdateRequired bool
	MinimumVersion string
	StoreURL       string
	NoticeTitle    string
	NoticeBody     string
}
