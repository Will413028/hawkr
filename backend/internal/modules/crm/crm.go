package crm

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/project"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/write"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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
	DB   *db.DB
	Jobs jobs.Enqueuer

	Buyers Buyers
	Stores Stores

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger
}

const RequiredCapability = model.RequiredCapability

type (
	Buyers = write.Buyers
	Stores = write.Stores
)

type (
	CustomerType      = model.CustomerType
	SortBy            = model.SortBy
	Tag               = model.Tag
	Customer          = model.Customer
	CustomerCursor    = model.CustomerCursor
	CustomerListInput = model.CustomerListInput
	CustomerPage      = model.CustomerPage
	OrderCompleted    = model.OrderCompleted
	RefundOutcome     = model.RefundOutcome
	Refund            = model.Refund
	Reason            = model.Reason
)

const (
	TypeNormal = model.TypeNormal
	TypeVIP    = model.TypeVIP

	SortFirstOrderAt = model.SortFirstOrderAt
	SortTotalSpent   = model.SortTotalSpent
	SortOrderCount   = model.SortOrderCount

	RefundPartial = model.RefundPartial
	RefundFull    = model.RefundFull

	MaxTagNameRunes    = model.MaxTagNameRunes
	MaxTagsPerCall     = model.MaxTagsPerCall
	MaxTagsPerStore    = model.MaxTagsPerStore
	MaxTagsPerCustomer = model.MaxTagsPerCustomer
	MaxStoreIDs        = model.MaxStoreIDs
	MaxBuyerIDs        = model.MaxBuyerIDs
	DefaultPageSize    = model.DefaultPageSize
	MaxPageSize        = model.MaxPageSize
	MaxEventKeyLen     = model.MaxEventKeyLen
	MaxOrderNoLen      = model.MaxOrderNoLen

	ReasonCustomerNotFound = model.ReasonCustomerNotFound
	ReasonTagNotFound      = model.ReasonTagNotFound
	ReasonTagNameTaken     = model.ReasonTagNameTaken
	ReasonStoreTagLimit    = model.ReasonStoreTagLimit
	ReasonCustomerTagLimit = model.ReasonCustomerTagLimit
)

var (
	ErrInvalidEvent    = model.ErrInvalidEvent
	ErrPartiesMismatch = model.ErrPartiesMismatch
)

type ErasePartyArgs = purge.ErasePartyArgs

func ReasonOf(err error) Reason { return model.ReasonOf(err) }

type Module struct {
	write   *write.Service
	read    *read.Service
	project *project.Service
	purge   *purge.Service
}

func New(d Deps) *Module {
	if d.DB == nil || d.Jobs == nil || d.Now == nil || d.NewID == nil || d.Buyers == nil || d.Stores == nil {
		panic("crm：DB、Jobs、Now、NewID、Buyers 與 Stores 是必要的")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{
		write:   write.New(write.Deps{DB: d.DB, Buyers: d.Buyers, Stores: d.Stores, NewID: d.NewID, Now: d.Now}),
		read:    read.New(read.Deps{DB: d.DB, Stores: d.Stores}),
		project: project.New(project.Deps{DB: d.DB, Buyers: d.Buyers, Stores: d.Stores, Now: d.Now, Logger: d.Logger}),
		purge:   purge.New(purge.Deps{DB: d.DB, Jobs: d.Jobs, Logger: d.Logger}),
	}
}

func (m *Module) ListCustomers(ctx context.Context, in CustomerListInput) (CustomerPage, error) {
	return m.read.ListCustomers(ctx, in)
}

func (m *Module) GetCustomer(ctx context.Context, storeID, buyerID int64) (Customer, error) {
	return m.read.GetCustomer(ctx, storeID, buyerID)
}

func (m *Module) CustomersAmong(ctx context.Context, storeID int64, buyerIDs []int64) (map[int64]bool, error) {
	return m.read.CustomersAmong(ctx, storeID, buyerIDs)
}

func (m *Module) ListTags(ctx context.Context, storeID int64) ([]Tag, error) {
	return m.read.ListTags(ctx, storeID)
}

func (m *Module) VIPStatuses(ctx context.Context, buyerID int64, storeIDs []int64) (map[int64]bool, error) {
	return m.read.VIPStatuses(ctx, buyerID, storeIDs)
}

func (m *Module) SetCustomerType(ctx context.Context, storeID, buyerID int64, t CustomerType) (Customer, error) {
	return m.write.SetCustomerType(ctx, storeID, buyerID, t)
}

func (m *Module) CreateTag(ctx context.Context, storeID int64, name string) (Tag, error) {
	return m.write.CreateTag(ctx, storeID, name)
}

func (m *Module) RenameTag(ctx context.Context, storeID int64, tagID uuid.UUID, name string) (Tag, error) {
	return m.write.RenameTag(ctx, storeID, tagID, name)
}

func (m *Module) DeleteTag(ctx context.Context, storeID int64, tagID uuid.UUID) error {
	return m.write.DeleteTag(ctx, storeID, tagID)
}

func (m *Module) AddCustomerTags(ctx context.Context, storeID, buyerID int64, names []string) (Customer, error) {
	return m.write.AddCustomerTags(ctx, storeID, buyerID, names)
}

func (m *Module) RemoveCustomerTag(ctx context.Context, storeID, buyerID int64, tagID uuid.UUID) (Customer, error) {
	return m.write.RemoveCustomerTag(ctx, storeID, buyerID, tagID)
}

func (m *Module) RecordOrderCompleted(ctx context.Context, e OrderCompleted) (recorded bool, err error) {
	return m.project.RecordOrderCompleted(ctx, e)
}

func (m *Module) RecordRefund(ctx context.Context, r Refund) (recorded bool, err error) {
	return m.project.RecordRefund(ctx, r)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EnqueueErase(ctx, purge.Buyer, e.BuyerID)
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return m.purge.EnqueueErase(ctx, purge.Store, e.StoreID)
}

func (m *Module) ErasePartyData(ctx context.Context, kind string, id int64) error {
	return m.purge.Erase(ctx, purge.Kind(kind), id)
}

func (m *Module) SweepErase(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) { purge.AddWorkers(workers, m.purge) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return slices.Concat(purge.PeriodicJobs()) }
