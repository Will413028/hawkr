package offboarding

import (
	"context"
	"embed"
	"io/fs"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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

type Module struct {
	request *request.Service
}

func New(d Deps) *Module {
	required.Deps("offboarding.New", map[string]bool{"DB": d.DB == nil, "Identity": d.Identity == nil, "Buyer": d.Buyer == nil, "Seller": d.Seller == nil, "Ordering": d.Ordering == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Now": d.Now == nil})
	return newModule(portsOf(d))
}

func newModule(d ports) *Module {
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	required.Deps("offboarding.newModule", map[string]bool{"Logger": d.Logger == nil})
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
func (m *Module) CompletePending(ctx context.Context, accountID ids.AccountID) (State, error) {
	return m.request.CompletePending(ctx, accountID)
}

func (m *Module) EnqueueClosingStores(ctx context.Context) error {
	return m.request.EnqueueClosingStores(ctx)
}

func (m *Module) AdvanceClosingStore(ctx context.Context, storeID ids.StoreID) error {
	return m.request.AdvanceClosingStore(ctx, storeID)
}

func (m *Module) EnqueuePendingAccounts(ctx context.Context) error {
	return m.request.EnqueuePendingAccounts(ctx)
}

func (m *Module) CompletePendingAccount(ctx context.Context, accountID ids.AccountID) error {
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

func (m *Module) orderEnded(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) error {
	if err := m.request.StoreProgressed(ctx, storeID); err != nil {
		return err
	}
	return m.request.BuyerProgressed(ctx, buyerID)
}
