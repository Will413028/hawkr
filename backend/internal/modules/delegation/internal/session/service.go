package session

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Identity *identity.Module
	NewID    func() uuid.UUID

	RoleAllows func(ctx context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error)

	StoreState func(ctx context.Context, storeID ids.StoreID) (model.StoreState, error)

	CancelSchedules func(ctx context.Context, sessionIDs []ids.DelegationSessionID) error

	PendingScheduleSessionIDs func(ctx context.Context) ([]ids.DelegationSessionID, error)
	Now                       func() time.Time
	Logger                    *slog.Logger
}

type Module struct{ d Deps }

func New(d Deps) *Module { return &Module{d: d} }

func (m *Module) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }
