package crm

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/write"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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
	DB   *db.DB
	Jobs *jobs.Client

	Buyers *buyer.Module
	Stores *seller.Module

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	DB   *db.DB
	Jobs jobs.Enqueuer

	Buyers  write.Buyers
	Stores  write.Stores
	Parties retention.PartyAccounts

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

const RequiredCapability = model.RequiredCapability

type (
	CustomerType      = model.CustomerType
	SortBy            = model.SortBy
	Tag               = model.Tag
	Customer          = model.Customer
	CustomerCursor    = model.CustomerCursor
	CustomerListInput = model.CustomerListInput
	CustomerPage      = model.CustomerPage
	Reason            = model.Reason
)

const (
	TypeNormal = model.TypeNormal
	TypeVIP    = model.TypeVIP

	SortFirstOrderAt = model.SortFirstOrderAt
	SortTotalSpent   = model.SortTotalSpent
	SortOrderCount   = model.SortOrderCount

	MaxTagNameRunes    = model.MaxTagNameRunes
	MaxTagsPerCall     = model.MaxTagsPerCall
	MaxTagsPerStore    = model.MaxTagsPerStore
	MaxTagsPerCustomer = model.MaxTagsPerCustomer
	MaxStoreIDs        = model.MaxStoreIDs
	MaxBuyerIDs        = model.MaxBuyerIDs
	DefaultPageSize    = model.DefaultPageSize
	MaxPageSize        = model.MaxPageSize

	ReasonCustomerNotFound = model.ReasonCustomerNotFound
	ReasonTagNotFound      = model.ReasonTagNotFound
	ReasonTagNameTaken     = model.ReasonTagNameTaken
	ReasonStoreTagLimit    = model.ReasonStoreTagLimit
	ReasonCustomerTagLimit = model.ReasonCustomerTagLimit
)

type ErasePartyArgs = purge.ErasePartyArgs

func ReasonOf(err error) Reason { return model.ReasonOf(err) }

type Module struct {
	write *write.Service
	read  *read.Service
	purge *purge.Service
}

func New(d Deps) *Module {
	required.Deps("crm.New", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Buyers": d.Buyers == nil, "Stores": d.Stores == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Jobs: d.Jobs, Buyers: d.Buyers, Stores: d.Stores, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: retention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
	}
}

func newModule(d ports) *Module {
	if d.DB == nil || d.Jobs == nil || d.Now == nil || d.NewID == nil || d.Buyers == nil || d.Stores == nil {
		panic("crm：DB、Jobs、Now、NewID、Buyers 與 Stores 是必要的")
	}
	required.Deps("crm.newModule", map[string]bool{"Logger": d.Logger == nil})
	return &Module{
		write: write.New(write.Deps{DB: d.DB, Buyers: d.Buyers, Stores: d.Stores, NewID: d.NewID, Now: d.Now}),
		read:  read.New(read.Deps{DB: d.DB, Stores: d.Stores}),
		purge: purge.New(purge.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Parties: d.Parties, Now: d.Now, Logger: d.Logger}),
	}
}

func (m *Module) ListCustomers(ctx context.Context, in CustomerListInput) (CustomerPage, error) {
	return m.read.ListCustomers(ctx, in)
}

func (m *Module) GetCustomer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (Customer, error) {
	return m.read.GetCustomer(ctx, storeID, buyerID)
}

func (m *Module) CustomersAmong(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	return m.read.CustomersAmong(ctx, storeID, buyerIDs)
}

func (m *Module) ListTags(ctx context.Context, storeID ids.StoreID) ([]Tag, error) {
	return m.read.ListTags(ctx, storeID)
}

func (m *Module) VIPStatuses(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	return m.read.VIPStatuses(ctx, buyerID, storeIDs)
}

func (m *Module) SetCustomerType(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, t CustomerType) (Customer, error) {
	return m.write.SetCustomerType(ctx, storeID, buyerID, t)
}

func (m *Module) CreateTag(ctx context.Context, storeID ids.StoreID, name string) (Tag, error) {
	return m.write.CreateTag(ctx, storeID, name)
}

func (m *Module) RenameTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID, name string) (Tag, error) {
	return m.write.RenameTag(ctx, storeID, tagID, name)
}

func (m *Module) DeleteTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID) error {
	return m.write.DeleteTag(ctx, storeID, tagID)
}

func (m *Module) AddCustomerTags(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, names []string) (Customer, error) {
	return m.write.AddCustomerTags(ctx, storeID, buyerID, names)
}

func (m *Module) RemoveCustomerTag(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, tagID ids.CustomerTagID) (Customer, error) {
	return m.write.RemoveCustomerTag(ctx, storeID, buyerID, tagID)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.purge.EnqueueErase(ctx, purge.BuyerParty(e.BuyerID))
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return m.purge.EnqueueErase(ctx, purge.StoreParty(e.StoreID))
}

func (m *Module) ErasePartyData(ctx context.Context, kind string, id uuid.UUID) error {
	party, err := purge.ParseParty(purge.Kind(kind), id)
	if err != nil {
		return err
	}
	return m.purge.Erase(ctx, party)
}

func (m *Module) SweepErase(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) { purge.AddWorkers(workers, m.purge) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return slices.Concat(purge.PeriodicJobs()) }
