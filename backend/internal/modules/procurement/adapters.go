package procurement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/candidate"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/resolver"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/sellerside"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Deps struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger
	Events *events.Bus
	Jobs   *jobs.Client

	Sellers *seller.Module
	Orders  *ordering.Module
	Buyers  *buyer.Module
	Media   *media.Module

	Limits       run.Limits
	Preservation *preservation.Module
}

type WorkerDeps struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger
	Events *events.Bus
	Jobs   *jobs.Client

	Sellers      *seller.Module
	Orders       *ordering.Module
	Entitlements *buyer.Module
	Media        *media.Module
	Catalog      *catalog.Module

	LLM          llm.Model
	Preservation *preservation.Module
}

type SubscriberDeps struct {
	DB           *db.DB
	Now          func() time.Time
	Logger       *slog.Logger
	Events       *events.Bus
	Jobs         *jobs.Client
	Media        *media.Module
	Preservation *preservation.Module
}

func (d Deps) validate() {
	required.Deps("procurement.New", map[string]bool{
		"DB": d.DB == nil, "Now": d.Now == nil, "Logger": d.Logger == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil,
		"Sellers": d.Sellers == nil, "Orders": d.Orders == nil, "Buyers": d.Buyers == nil, "Media": d.Media == nil, "Preservation": d.Preservation == nil,
	})
}

func (d WorkerDeps) validate() {
	required.Deps("procurement.NewWorker", map[string]bool{
		"DB": d.DB == nil, "Now": d.Now == nil, "Logger": d.Logger == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil,
		"Sellers": d.Sellers == nil, "Orders": d.Orders == nil, "Entitlements": d.Entitlements == nil, "Media": d.Media == nil,
		"Catalog": d.Catalog == nil, "LLM": d.LLM.LLM() == nil, "Preservation": d.Preservation == nil,
	})
}

func (d SubscriberDeps) validate() {
	required.Deps("procurement.NewSubscriber", map[string]bool{
		"DB": d.DB == nil, "Now": d.Now == nil, "Logger": d.Logger == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil,
		"Media": d.Media == nil, "Preservation": d.Preservation == nil,
	})
}

type sellerStores interface {
	ExposableStores(ctx context.Context, storeIDs []ids.StoreID) ([]seller.ExposableStore, error)
	StoresBlockingBuyer(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error)
}

type sellerStoreGuard interface {
	sellerside.Stores
	quote.Stores
}

type entitlementReader interface {
	Entitlement(ctx context.Context, buyerID ids.BuyerID) (buyer.Entitlement, error)
}

type buyerGuard interface {
	quote.Buyers
	turn.Buyers
	rfq.Buyers
}

type orderModule interface {
	quote.Orders
	retention.Orders
}

type ports struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger
	Events *events.Bus

	Jobs     run.JobQueue
	Enqueuer jobs.Enqueuer

	Sellers      sellerStores
	Stores       sellerStoreGuard
	Orders       orderModule
	Buyers       buyerGuard
	Entitlements entitlementReader
	Media        refimage.Media
	Parties      platformretention.PartyAccounts

	LLM      llm.Model
	Taxonomy resolver.TaxonomyReader
	Search   candidate.Searcher

	Executors    map[string]run.Executor
	Limits       run.Limits
	Preservation *preservation.Module
}

func commonPorts(d SubscriberDeps) ports {
	p := ports{
		Preservation: d.Preservation,
		DB:           d.DB, Now: d.Now, Logger: d.Logger, Events: d.Events,
		Parties: platformretention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
		Jobs:    d.Jobs, Enqueuer: d.Jobs, Media: d.Media,
	}
	return p
}

func portsOf(d Deps) ports {
	p := commonPorts(SubscriberDeps{Preservation: d.Preservation, DB: d.DB, Now: d.Now, Logger: d.Logger, Events: d.Events, Jobs: d.Jobs, Media: d.Media})
	p.Limits = d.Limits
	p.Sellers, p.Stores = d.Sellers, d.Sellers
	p.Orders = d.Orders
	p.Buyers, p.Entitlements = d.Buyers, d.Buyers
	return p
}

func workerPortsOf(d WorkerDeps) ports {
	p := commonPorts(SubscriberDeps{Preservation: d.Preservation, DB: d.DB, Now: d.Now, Logger: d.Logger, Events: d.Events, Jobs: d.Jobs, Media: d.Media})
	p.LLM = d.LLM
	p.Sellers = d.Sellers
	p.Orders = d.Orders
	p.Entitlements = d.Entitlements
	p.Taxonomy = catalogTaxonomy{d.Catalog}
	p.Search = catalogSearch{catalog: d.Catalog, now: d.Now}
	return p
}

func subscriberPortsOf(d SubscriberDeps) ports { return commonPorts(d) }

const searchPageSize = 50

type publicProducts interface {
	ListPublicProducts(ctx context.Context, at time.Time, f catalog.PublicFilter, sort catalog.ProductSort, after *catalog.ListCursor, size int32) (catalog.ProductPage, error)
}

type catalogSearch struct {
	catalog publicProducts
	now     func() time.Time
}

func (p catalogSearch) Page(ctx context.Context, q SearchQuery, after SearchCursor) (SearchPage, error) {
	keyword := strings.TrimSpace(q.Keyword)
	hasCategory := !q.CategoryID.IsZero()
	if hasCategory == (keyword != "") {
		return SearchPage{}, errors.New("procurement：商品搜尋要分類 ID 或關鍵字其中一個")
	}
	cursor, err := decodeSearchCursor(after)
	if err != nil {
		return SearchPage{}, err
	}
	f := catalog.PublicFilter{Query: keyword}
	if hasCategory {
		f.CategoryIDs = []ids.CategoryID{q.CategoryID}
	}
	pg, err := p.catalog.ListPublicProducts(ctx, p.now(), f, catalog.SortSales, cursor, searchPageSize)
	if err != nil {
		return SearchPage{}, err
	}
	out := SearchPage{Hits: make([]SearchHit, 0, len(pg.Items)), Next: encodeSearchCursor(pg.Next)}
	for _, it := range pg.Items {
		out.Hits = append(out.Hits, SearchHit{ProductID: it.ID, StoreID: it.StoreID})
	}
	return out, nil
}

func encodeSearchCursor(c *catalog.ListCursor) SearchCursor {
	if c == nil {
		return ""
	}
	return SearchCursor(strconv.FormatInt(c.Key, 10) + ":" + c.ID.String())
}

func decodeSearchCursor(c SearchCursor) (*catalog.ListCursor, error) {
	if c == "" {
		return nil, nil
	}
	key, id, ok := strings.Cut(string(c), ":")
	if !ok {
		return nil, fmt.Errorf("procurement：搜尋游標 %q 格式不對", c)
	}
	k, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("procurement：搜尋游標 %q 的排序鍵不是整數：%w", c, err)
	}
	u, err := uuid.Parse(id)
	if err != nil || u == uuid.Nil() {
		return nil, fmt.Errorf("procurement：搜尋游標 %q 的商品 ID 不合法", c)
	}
	return &catalog.ListCursor{Key: k, ID: u}, nil
}

type categoryLister interface {
	Categories(ctx context.Context) ([]catalog.Category, error)
}

type catalogTaxonomy struct{ catalog categoryLister }

func (t catalogTaxonomy) CategoryTree(ctx context.Context) ([]TaxonomyNode, error) {
	cats, err := t.catalog.Categories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TaxonomyNode, len(cats))
	for i, c := range cats {
		out[i] = TaxonomyNode{ID: c.ID, ParentID: c.ParentID, Name: c.NameZhTW}
	}
	return out, nil
}
