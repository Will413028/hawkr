package content

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/appversion"
	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/banner"
	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

type Deps struct {
	DB *db.DB

	Social *social.Module

	Products *catalog.Module

	Media *media.Module

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger
}

type ports struct {
	DB *db.DB

	Social banner.Social

	Products banner.Products

	Media model.Media

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger
}

type BannerActionType = model.BannerActionType
type BannerAction = model.BannerAction
type Banner = model.Banner
type BannerCursor = model.BannerCursor
type BannerPage = model.BannerPage
type BannerInput = model.BannerInput
type UpdateBannerInput = model.UpdateBannerInput
type AppType = model.AppType
type AppVersionGate = model.AppVersionGate
type VersionCheck = model.VersionCheck

const (
	BannerActionPopup   = model.BannerActionPopup
	BannerActionURL     = model.BannerActionURL
	BannerActionProduct = model.BannerActionProduct
	BannerActionPost    = model.BannerActionPost
	AppTypeBuyer        = model.AppTypeBuyer
	AppTypeSeller       = model.AppTypeSeller
)

func AppTypes() []AppType { return model.AppTypes() }

type Module struct {
	banner     *banner.Service
	appversion *appversion.Service
}

func New(d Deps) *Module {
	required.Deps("content.New", map[string]bool{"DB": d.DB == nil, "Social": d.Social == nil, "Products": d.Products == nil, "Media": d.Media == nil, "NewID": d.NewID == nil, "Now": d.Now == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{DB: d.DB, Social: d.Social, Products: d.Products, Media: d.Media, NewID: d.NewID, Now: d.Now, Logger: d.Logger}
}

func newModule(d ports) *Module {
	if d.Social == nil {
		panic("content：缺 Social")
	}
	if d.Products == nil {
		panic("content：缺 Products")
	}
	return &Module{
		banner: banner.New(banner.Deps{
			DB: d.DB, Social: d.Social, Products: d.Products, Media: d.Media, NewID: d.NewID, Now: d.Now,
		}),
		appversion: appversion.New(appversion.Deps{DB: d.DB, Logger: d.Logger}),
	}
}

func (m *Module) ListBanners(ctx context.Context, after *BannerCursor, size int32) (BannerPage, error) {
	return m.banner.ListBanners(ctx, after, size)
}

func (m *Module) ListLiveBanners(ctx context.Context, after *BannerCursor, size int32) (BannerPage, error) {
	return m.banner.ListLiveBanners(ctx, after, size)
}

func (m *Module) Banner(ctx context.Context, id ids.BannerID) (Banner, error) {
	return m.banner.Banner(ctx, id)
}

func (m *Module) CreateBanner(ctx context.Context, adminID ids.AdminID, in BannerInput) (Banner, error) {
	return m.banner.CreateBanner(ctx, adminID, in)
}

func (m *Module) UpdateBanner(ctx context.Context, in UpdateBannerInput) (Banner, error) {
	return m.banner.UpdateBanner(ctx, in)
}

func (m *Module) DeleteBanner(ctx context.Context, id ids.BannerID, version int64) error {
	return m.banner.DeleteBanner(ctx, id, version)
}

func (m *Module) CheckAppVersion(ctx context.Context, appType AppType, clientVersion string) (VersionCheck, error) {
	return m.appversion.CheckAppVersion(ctx, appType, clientVersion)
}

func (m *Module) AppVersionGate(ctx context.Context, appType AppType) (AppVersionGate, error) {
	return m.appversion.AppVersionGate(ctx, appType)
}

func (m *Module) ListAppVersionGates(ctx context.Context) ([]AppVersionGate, error) {
	return m.appversion.ListAppVersionGates(ctx)
}

func (m *Module) CreateAppVersionGate(ctx context.Context, g AppVersionGate) (AppVersionGate, error) {
	return m.appversion.CreateAppVersionGate(ctx, g)
}

func (m *Module) UpdateAppVersionGate(ctx context.Context, g AppVersionGate, version int64) (AppVersionGate, error) {
	return m.appversion.UpdateAppVersionGate(ctx, g, version)
}
