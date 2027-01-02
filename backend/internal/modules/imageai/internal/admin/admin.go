package admin

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Queries interface {
	ListStylesForAdmin(ctx context.Context, category string) ([]store.ImageaiStyle, error)
	GetStyle(ctx context.Context, id ids.ImageStyleID) (store.ImageaiStyle, error)
	LockStyle(ctx context.Context, id ids.ImageStyleID) (store.ImageaiStyle, error)
	InsertStyle(ctx context.Context, arg store.InsertStyleParams) (store.ImageaiStyle, error)
	UpdateStyle(ctx context.Context, arg store.UpdateStyleParams) (store.ImageaiStyle, error)
	LockCategoryStyles(ctx context.Context, category string) ([]store.ImageaiStyle, error)
	ClearDefaultStyle(ctx context.Context, arg store.ClearDefaultStyleParams) ([]ids.ImageStyleID, error)
	MarkStyleDefault(ctx context.Context, arg store.MarkStyleDefaultParams) (store.ImageaiStyle, error)
	DeleteStyle(ctx context.Context, id ids.ImageStyleID) (int64, error)
	GetQuota(ctx context.Context, storeID ids.StoreID) (store.ImageaiQuota, error)
	LockQuota(ctx context.Context, storeID ids.StoreID) (store.ImageaiQuota, error)
	InsertQuota(ctx context.Context, arg store.InsertQuotaParams) (store.ImageaiQuota, error)
	UpdateQuota(ctx context.Context, arg store.UpdateQuotaParams) (store.ImageaiQuota, error)
	DeleteQuota(ctx context.Context, storeID ids.StoreID) (int64, error)
}

func QueriesOf(d *db.DB) func(ctx context.Context) Queries {
	return func(ctx context.Context) Queries { return store.New(d.Conn(ctx)) }
}

type Audit interface {
	Record(ctx context.Context, e adminaudit.Entry) error
}

type Stores interface {
	Exists(ctx context.Context, storeID ids.StoreID) error
	LockNotRetired(ctx context.Context, storeID ids.StoreID) error
}

type Deps struct {
	Tx func(ctx context.Context, fn func(ctx context.Context) error) error

	Q      func(ctx context.Context) Queries
	Audit  Audit
	Media  model.Media
	Stores Stores

	Used  func(ctx context.Context, storeID ids.StoreID) (int32, error)
	NewID func() uuid.UUID
	Now   func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

const (
	styleTarget = "ai_style"
	quotaTarget = "ai_quota"

	nameConstraint = "styles_category_name_key"
)

func validCategory(c model.StyleCategory) bool {
	return slices.Contains([]model.StyleCategory{model.CategoryProduct, model.CategoryPost}, c)
}

func isUnique(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}

func notFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func loc(ctx context.Context) uitext.Locale { return uitext.LocaleFrom(ctx) }

func styleStale(ctx context.Context) *apperr.Error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "the style was modified since it was read")
}

func styleNotFound(ctx context.Context) *apperr.Error {
	return apperr.ForUser(apperr.KindNotFound, text.AdminStyleNotFound(loc(ctx)))
}

func toStyle(r store.ImageaiStyle) model.AdminStyle {
	return model.AdminStyle{
		ID: r.ID, Name: r.Name, Label: r.Label, Prompt: r.Prompt, Category: model.StyleCategory(r.Category),
		ThumbnailKey: r.ThumbnailKey, DisplayOrder: r.DisplayOrder, IsDefault: r.IsDefault, Enabled: r.Enabled,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) record(ctx context.Context, a model.Actor, targetType, targetID string, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: adminaudit.Actor{AdminID: a.AdminID, Action: a.Action}, TargetType: targetType, TargetID: targetID, Detail: detail,
	})
}
