package offboarding

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Ordering *ordering.Module
	Events   *events.Bus
	Jobs     *jobs.Client
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

type orders interface {
	HasUnsettledOrders(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type ports struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Orders   orders
	Ordering request.Ordering
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

func portsOf(d Deps) ports {
	p := ports{DB: d.DB, Identity: d.Identity, Buyer: d.Buyer, Seller: d.Seller, Events: d.Events, Now: d.Now, NewID: d.NewID, Logger: d.Logger}
	if d.Ordering != nil {
		p.Orders, p.Ordering = d.Ordering, d.Ordering
	}
	if d.Jobs != nil {
		p.Jobs = d.Jobs
	}
	return p
}
