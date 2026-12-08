package imageai

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/admin"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/limit"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/quota"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/style"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/transform"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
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

const Schema = "imageai"

const (
	DefaultWeeklyLimit = model.DefaultWeeklyLimit

	MaxWeeklyLimit = model.MaxWeeklyLimit
)

var ErrQuotaExhausted = model.ErrQuotaExhausted

var ErrNothingToRefund = model.ErrNothingToRefund

type Usage = model.Usage

type (
	TransformInput  = model.TransformInput
	TransformOutput = model.TransformOutput
	Style           = model.Style
	StyleList       = model.StyleList
	StyleCategory   = model.StyleCategory
)

type (
	AdminStyle       = model.AdminStyle
	AdminQuota       = model.AdminQuota
	Actor            = model.Actor
	CreateStyleInput = model.CreateStyleInput
	UpdateStyleInput = model.UpdateStyleInput
	UpdateQuotaInput = model.UpdateQuotaInput
)

const (
	CategoryProduct = model.CategoryProduct

	CategoryPost = model.CategoryPost

	MaxImageBytes = model.MaxImageBytes

	MaxPromptRunes = model.MaxPromptRunes
)

type StoreRetired = seller.StoreRetired

type Config struct {
	MaxConcurrent int
}

func ReadConfig(e *config.Env) Config {
	n := e.Int("IMAGEAI_MAX_CONCURRENT", model.DefaultMaxConcurrent)
	if n < 1 {
		e.Fail("IMAGEAI_MAX_CONCURRENT 至少要 1，得到 %d", n)
	}
	return Config{MaxConcurrent: n}
}

type Deps struct {
	DB  *db.DB
	Now func() time.Time

	Seller StoreGuard

	Images llm.ImageGenerator
	Log    *slog.Logger

	MaxConcurrent int

	Stores StoreReader

	Media model.Media

	NewID func() uuid.UUID
}

type StoreReader interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type StoreGuard interface {
	LockNotRetired(ctx context.Context, storeID int64) error
}

type Module struct {
	quota     *quota.Service
	limiter   *limit.Limiter
	styles    *style.Service
	transform *transform.Service
	admin     *admin.Service
}

func New(d Deps) *Module {
	n := d.MaxConcurrent
	if n == 0 {
		n = model.DefaultMaxConcurrent
	}
	q := quota.New(d.DB, d.Now)
	l := limit.New(n)
	m := &Module{
		quota: q, limiter: l, styles: style.New(d.DB),
		transform: transform.New(transform.Deps{Slots: l, Quota: q, Guard: d.Seller, Tx: d.DB.InTx, Generator: d.Images, Log: d.Log}),
	}
	m.admin = admin.New(admin.Deps{
		Tx:     d.DB.InTx,
		Q:      admin.QueriesOf(d.DB),
		Audit:  adminaudit.New(d.DB, d.Now),
		Media:  d.Media,
		Stores: adminStores{read: d.Stores, guard: d.Seller},
		Used: func(ctx context.Context, storeID int64) (int32, error) {
			return q.Used(ctx, storeID, quota.WeekStart(d.Now()))
		},
		NewID: d.NewID,
		Now:   d.Now,
	})
	return m
}

type adminStores struct {
	read  StoreReader
	guard StoreGuard
}

func (a adminStores) Exists(ctx context.Context, storeID int64) error {
	_, err := a.read.Store(ctx, storeID)
	return err
}

func (a adminStores) LockNotRetired(ctx context.Context, storeID int64) error {
	return a.guard.LockNotRetired(ctx, storeID)
}

func (m *Module) Transform(ctx context.Context, in TransformInput) (TransformOutput, error) {
	return m.transform.Transform(ctx, in)
}

func (m *Module) ListStyles(ctx context.Context, category StyleCategory) (StyleList, error) {
	return m.styles.List(ctx, category)
}

func (m *Module) CurrentUsage(ctx context.Context, storeID int64) (Usage, error) {
	return m.quota.Current(ctx, storeID)
}

func (m *Module) AcquireTransformSlot() (release func(), ok bool) { return m.limiter.TryAcquire() }

func (m *Module) ConsumeQuota(ctx context.Context, storeID int64) (Usage, error) {
	return m.quota.Consume(ctx, storeID)
}

func (m *Module) RefundQuota(ctx context.Context, storeID int64, periodStart time.Time) error {
	return m.quota.Refund(ctx, storeID, periodStart)
}

func (m *Module) OnStoreRetired(ctx context.Context, e StoreRetired) error {
	return m.quota.OnStoreRetired(ctx, e.StoreID)
}

func (m *Module) ListStylesForAdmin(ctx context.Context, category *StyleCategory) ([]AdminStyle, error) {
	return m.admin.ListStyles(ctx, category)
}

func (m *Module) CreateStyle(ctx context.Context, in CreateStyleInput) (AdminStyle, error) {
	return m.admin.CreateStyle(ctx, in)
}

func (m *Module) UpdateStyle(ctx context.Context, in UpdateStyleInput) (AdminStyle, error) {
	return m.admin.UpdateStyle(ctx, in)
}

func (m *Module) SetDefaultStyle(ctx context.Context, actor Actor, id uuid.UUID, version int64) (AdminStyle, error) {
	return m.admin.SetDefault(ctx, actor, id, version)
}

func (m *Module) ReadStyleForAdmin(ctx context.Context, id uuid.UUID) (AdminStyle, error) {
	return m.admin.Style(ctx, id)
}

func (m *Module) DeleteStyle(ctx context.Context, actor Actor, id uuid.UUID, version int64) error {
	return m.admin.DeleteStyle(ctx, actor, id, version)
}

func (m *Module) GetQuota(ctx context.Context, storeID int64) (AdminQuota, error) {
	return m.admin.GetQuota(ctx, storeID)
}

func (m *Module) UpdateQuota(ctx context.Context, in UpdateQuotaInput) (AdminQuota, error) {
	return m.admin.UpdateQuota(ctx, in)
}

func (m *Module) DeleteQuota(ctx context.Context, actor Actor, storeID int64, version int64) error {
	return m.admin.DeleteQuota(ctx, actor, storeID, version)
}
