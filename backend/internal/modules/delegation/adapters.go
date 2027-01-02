package delegation

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type sellerStores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type socialSchedules interface {
	CancelScheduledBy(ctx context.Context, kind social.ScheduleKind, refs []string, reason social.CancelReason) ([]uuid.UUID, error)
	CancelDelegatedSchedulesOfStore(ctx context.Context, storeID ids.StoreID, reason social.CancelReason) ([]uuid.UUID, error)
	PendingSchedulerRefs(ctx context.Context, kind social.ScheduleKind) ([]string, error)
	LockDueSchedule(ctx context.Context, scheduleID uuid.UUID) (social.LockedSchedule, bool, error)
	PublishLockedSchedule(ctx context.Context, l social.LockedSchedule) error
	CancelLockedScheduleForLostAuthority(ctx context.Context, l social.LockedSchedule) error
	ExhaustSchedule(ctx context.Context, scheduleID uuid.UUID, cause error) error
}

type ports struct {
	DB            *db.DB
	Events        *events.Bus
	Identity      *identity.Module
	Seller        sellerStores
	StoreAccounts func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)
	Social        socialSchedules
	Jobs          jobs.Enqueuer
	NewID         func() uuid.UUID
	Now           func() time.Time
	Logger        *slog.Logger
	Preservation  *preservation.Module
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Identity: d.Identity, StoreAccounts: seller.AccountLookup(d.DB),
		Seller: d.Seller, Social: d.Social, Jobs: d.Jobs, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
	}
}
