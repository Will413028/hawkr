package discovery

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/home"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/ranking"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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
	DB       *db.DB
	Orders   *ordering.Reader
	Products *catalog.Module
	Reviews  *review.Module
	Stores   *seller.Module
	Audit    *adminaudit.Log
	Now      func() time.Time
	Logger   *slog.Logger
}

type ports struct {
	DB          *db.DB
	Orders      ranking.Orders
	Products    ranking.Products
	Reviews     ranking.Reviews
	Stores      ranking.Stores
	Collections home.Collections
	Audit       *adminaudit.Log
	Now         func() time.Time
	Logger      *slog.Logger
}

type Module struct {
	ranking *ranking.Service
	home    *home.Service
}

func New(d Deps) *Module { return newModule(portsOf(d)) }

func portsOf(d Deps) ports {
	p := ports{DB: d.DB, Audit: d.Audit, Now: d.Now, Logger: d.Logger}
	if d.Orders != nil {
		p.Orders = discoveryOrders{d.Orders}
	}
	if d.Products != nil {
		p.Products = d.Products
		p.Collections = discoveryCollections{d.Products}
	}
	if d.Reviews != nil {
		p.Reviews = discoveryReviews{d.Reviews}
	}
	if d.Stores != nil {
		p.Stores = d.Stores
	}
	return p
}

func newModule(d ports) *Module {
	if d.DB == nil || d.Orders == nil || d.Products == nil || d.Reviews == nil || d.Stores == nil || d.Collections == nil || d.Audit == nil {
		panic("discovery: missing dependency")
	}
	if d.Now == nil {
		panic("discovery: Now is required")
	}
	return &Module{
		ranking: ranking.New(ranking.Deps{
			DB: d.DB, Orders: d.Orders, Products: d.Products, Reviews: d.Reviews, Stores: d.Stores, Now: d.Now, Logger: d.Logger,
		}),
		home: home.New(home.Deps{DB: d.DB, Collections: d.Collections, Audit: d.Audit}),
	}
}

type RankedSeller = ranking.Ranked

type Recommendation = ranking.Recommendation

const MaxLimit = ranking.MaxLimit

func (m *Module) RecommendedSellers(ctx context.Context, limit int) (Recommendation, error) {
	return m.ranking.Recommended(ctx, limit)
}

type (
	HomeBlockKind    = model.HomeBlockKind
	HomeBlockInput   = model.HomeBlockInput
	HomeBlock        = model.HomeBlock
	HomeLayout       = model.HomeLayout
	LayoutInputError = home.LayoutInputError
	LayoutProblem    = home.LayoutProblem
)

const (
	HomeBlockCollection         = model.HomeBlockCollection
	HomeBlockRecommendedSellers = model.HomeBlockRecommendedSellers
	HomeBlockPosts              = model.HomeBlockPosts
	MaxHomeBlocks               = model.MaxHomeBlocks
	MaxHomeBlockTextRunes       = model.MaxHomeBlockTextRunes

	LayoutTooManyBlocks        = home.LayoutTooManyBlocks
	LayoutKindInvalid          = home.LayoutKindInvalid
	LayoutCollectionRequired   = home.LayoutCollectionRequired
	LayoutCollectionNotFound   = home.LayoutCollectionNotFound
	LayoutCollectionNotAllowed = home.LayoutCollectionNotAllowed
	LayoutTitleRequired        = home.LayoutTitleRequired
	LayoutTextTooLong          = home.LayoutTextTooLong
)

var ErrHomeLayoutVersionConflict = model.ErrHomeLayoutVersionConflict

func (m *Module) HomeLayout(ctx context.Context) (HomeLayout, error) {
	return m.home.GetLayout(ctx)
}

func (m *Module) ReplaceHomeLayout(ctx context.Context, actor adminaudit.Actor, expectedVersion int64, blocks []HomeBlockInput) (HomeLayout, error) {
	return m.home.ReplaceLayout(ctx, actor, expectedVersion, blocks)
}

type RecomputeResult = ranking.Result

func (m *Module) RecomputeSellerScores(ctx context.Context) (RecomputeResult, error) {
	return m.ranking.Recompute(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) { m.ranking.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return m.ranking.PeriodicJobs() }

const FormulaVersion = model.FormulaVersion
