package offboarding

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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

type Orders interface {
	HasUnsettledOrders(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type Canceller interface {
	CancelTerminatedStoreOrders(ctx context.Context, storeID int64, stillWanted func(context.Context) (bool, error)) error
}

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Orders   Orders
	Cancel   Canceller
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

type Module struct {
	request *request.Service
}

func New(d Deps) *Module {
	if d.DB == nil || d.Identity == nil || d.Buyer == nil || d.Seller == nil || d.Orders == nil || d.Cancel == nil {
		panic("offboarding: missing dependency")
	}
	if d.Now == nil {
		panic("offboarding: Now is required")
	}
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{request: request.New(request.Deps{DB: d.DB, Identity: d.Identity, Buyer: d.Buyer, Seller: d.Seller, HasUnsettledOrders: d.Orders.HasUnsettledOrders, CancelTerminatedStoreOrders: d.Cancel.CancelTerminatedStoreOrders, Now: d.Now, NewID: d.NewID, Logger: d.Logger})}
}

type RequestInput = model.RequestInput
type Requester = model.Requester
type State = model.State

const (
	AccountOwner  = model.AccountOwner
	Admin         = model.Admin
	PendingOrders = model.PendingOrders
	Completed     = model.Completed
)

func (m *Module) Request(ctx context.Context, in RequestInput) (State, error) {
	return m.request.Request(ctx, in)
}
func (m *Module) CompletePending(ctx context.Context, accountID int64) (State, error) {
	return m.request.CompletePending(ctx, accountID)
}

func (m *Module) Reconcile(ctx context.Context) error { return m.request.Reconcile(ctx) }

func (m *Module) AddWorkers(workers *river.Workers) { m.request.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return m.request.PeriodicJobs() }
