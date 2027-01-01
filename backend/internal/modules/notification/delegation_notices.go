package notification

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"log/slog"
)

type DelegationNoticesDeps struct {
	Logger *slog.Logger

	DB           *db.DB
	Jobs         *jobs.Client
	Now          func() time.Time
	NewID        func() uuid.UUID
	Preservation *preservation.Module
}

type DelegationNotices struct{ intake *intake.Service }

func NewDelegationNotices(d DelegationNoticesDeps) *DelegationNotices {
	required.Deps("notification.NewDelegationNotices", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Now": d.Now == nil, "NewID": d.NewID == nil, "Preservation": d.Preservation == nil, "Logger": d.Logger == nil})
	return &DelegationNotices{intake: intake.New(intake.Deps{Preservation: d.Preservation, StoreAccounts: seller.AccountLookup(d.DB), DB: d.DB, Registry: registry.Registry{}, Jobs: d.Jobs, Now: d.Now, NewID: d.NewID, Logger: d.Logger})}
}

func (n *DelegationNotices) OnDelegationSessionEnded(ctx context.Context, e delegation.SessionEnded) error {
	return n.intake.OnDelegationSessionEnded(ctx, e)
}
