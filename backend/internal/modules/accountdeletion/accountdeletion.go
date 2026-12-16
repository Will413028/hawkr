package accountdeletion

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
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
	HasOpenOrders(context.Context, int64) (bool, error)
	HasOpenStoreOrders(context.Context, int64) (bool, error)
}

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Orders   Orders
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

type Module struct {
	request *request.Service
}

func New(d Deps) *Module {
	if d.DB == nil || d.Identity == nil || d.Buyer == nil || d.Seller == nil || d.Orders == nil {
		panic("accountdeletion: missing dependency")
	}
	if d.Now == nil {
		panic("accountdeletion: Now is required")
	}
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{request: request.New(request.Deps{DB: d.DB, Identity: d.Identity, Buyer: d.Buyer, Seller: d.Seller, HasOpenOrders: d.Orders.HasOpenOrders, HasOpenStoreOrders: d.Orders.HasOpenStoreOrders, Now: d.Now, NewID: d.NewID, Logger: d.Logger})}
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

func (m *Module) AddWorkers(workers *river.Workers) { m.request.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return m.request.PeriodicJobs() }
