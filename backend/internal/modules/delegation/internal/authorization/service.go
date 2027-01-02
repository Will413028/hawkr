package authorization

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Session  Sessions

	StoreState func(ctx context.Context, storeID ids.StoreID) (model.StoreState, error)

	CancelSchedulesOfStore func(ctx context.Context, storeID ids.StoreID) error
	NewID                  func() uuid.UUID
	Now                    func() time.Time
}

type Sessions interface {
	ActiveSessionsOfStore(ctx context.Context, storeID ids.StoreID, now time.Time) (int64, error)
	RevokeActiveOfStore(ctx context.Context, in model.RevokeStoreSessionsInput) ([]ids.DelegationSessionID, error)
}

type Module struct{ d Deps }

func New(d Deps) *Module { return &Module{d: d} }

func (m *Module) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }
