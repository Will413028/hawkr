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
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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

type Orders interface {
	HasUnsettledOrders(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type Ordering = request.Ordering

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Orders   Orders
	Ordering Ordering
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

type Module struct {
	request *request.Service
}

func New(d Deps) *Module {
	if d.DB == nil || d.Identity == nil || d.Buyer == nil || d.Seller == nil || d.Orders == nil || d.Ordering == nil || d.Events == nil || d.Jobs == nil {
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
	return &Module{request: request.New(request.Deps{DB: d.DB, Identity: d.Identity, Buyer: d.Buyer, Seller: d.Seller, HasUnsettledOrders: d.Orders.HasUnsettledOrders, Ordering: d.Ordering, Events: d.Events, Jobs: d.Jobs, Now: d.Now, NewID: d.NewID, Logger: d.Logger})}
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

func (m *Module) EnqueueClosingStores(ctx context.Context) error {
	return m.request.EnqueueClosingStores(ctx)
}

func (m *Module) AdvanceClosingStore(ctx context.Context, storeID int64) error {
	return m.request.AdvanceClosingStore(ctx, storeID)
}

func (m *Module) EnqueuePendingAccounts(ctx context.Context) error {
	return m.request.EnqueuePendingAccounts(ctx)
}

func (m *Module) CompletePendingAccount(ctx context.Context, accountID int64) error {
	return m.request.CompletePendingAccount(ctx, accountID)
}

func (m *Module) AddWorkers(workers *river.Workers) { m.request.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return m.request.PeriodicJobs() }

type StoreDeletionPending = model.StoreDeletionPending

func (m *Module) OnStoreClosingReasonAdded(ctx context.Context, e seller.StoreClosingReasonAdded) error {
	return m.request.ReasonAdded(ctx, e.StoreID)
}

func (m *Module) OnOrderPaid(ctx context.Context, e ordering.OrderPaid) error {
	return m.request.OrderPaid(ctx, e.StoreID)
}

func (m *Module) OnOrderCompleted(ctx context.Context, e ordering.OrderCompleted) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnOrderCancelled(ctx context.Context, e ordering.OrderCancelled) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnReturnRequestRejected(ctx context.Context, e ordering.ReturnRequestRejected) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnReturnReceiptConfirmed(ctx context.Context, e ordering.ReturnReceiptConfirmed) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnReturnRequestLapsed(ctx context.Context, e ordering.ReturnRequestLapsed) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnAfterSaleWithdrawn(ctx context.Context, e ordering.AfterSaleWithdrawn) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnNotReceivedReportApproved(ctx context.Context, e ordering.NotReceivedReportApproved) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnNotReceivedReportRejected(ctx context.Context, e ordering.NotReceivedReportRejected) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) OnSellerRefundIssued(ctx context.Context, e ordering.SellerRefundIssued) error {
	return m.orderEnded(ctx, e.StoreID, e.BuyerID)
}

func (m *Module) orderEnded(ctx context.Context, storeID, buyerID int64) error {
	if err := m.request.StoreProgressed(ctx, storeID); err != nil {
		return err
	}
	return m.request.BuyerProgressed(ctx, buyerID)
}
