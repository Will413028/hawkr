package delegation

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/session"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type scheduleCanceler interface {
	CancelScheduledBy(ctx context.Context, kind social.ScheduleKind, refs []string, reason social.CancelReason) ([]uuid.UUID, error)
	PendingSchedulerRefs(ctx context.Context, kind social.ScheduleKind) ([]string, error)
}

func cancelSessionSchedules(c scheduleCanceler) func(context.Context, []ids.DelegationSessionID) error {
	return func(ctx context.Context, sessionIDs []ids.DelegationSessionID) error {
		refs := make([]string, len(sessionIDs))
		for i, id := range sessionIDs {
			refs[i] = id.String()
		}
		_, err := c.CancelScheduledBy(ctx, social.ScheduleByDelegation, refs, social.CancelAuthorityLost)
		return err
	}
}

func pendingScheduleSessionIDs(c scheduleCanceler) func(context.Context) ([]ids.DelegationSessionID, error) {
	return func(ctx context.Context) ([]ids.DelegationSessionID, error) {
		refs, err := c.PendingSchedulerRefs(ctx, social.ScheduleByDelegation)
		if err != nil {
			return nil, err
		}
		ids := make([]ids.DelegationSessionID, 0, len(refs))
		for _, r := range refs {
			if id, ok := parseSessionRef(r); ok {
				ids = append(ids, id)
			}
		}
		return ids, nil
	}
}

type RoleRevocationDeps struct {
	DB       *db.DB
	Events   *events.Bus
	Identity *identity.Module
	Social   *social.ScheduleCanceler
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type RoleRevocation struct{ session *session.Module }

func NewRoleRevocation(d RoleRevocationDeps) *RoleRevocation {
	required.Deps("delegation.NewRoleRevocation", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Identity": d.Identity == nil, "Social": d.Social == nil, "NewID": d.NewID == nil, "Now": d.Now == nil})
	required.Deps("delegation.NewRoleRevocation", map[string]bool{"Logger": d.Logger == nil})
	return &RoleRevocation{session: session.New(session.Deps{
		DB: d.DB, Events: d.Events, NewID: d.NewID, Identity: d.Identity, Now: d.Now, Logger: d.Logger,
		CancelSchedules:           cancelSessionSchedules(d.Social),
		PendingScheduleSessionIDs: pendingScheduleSessionIDs(d.Social),
	})}
}

func (r *RoleRevocation) OnAdminRoleRevoked(ctx context.Context, e identity.AdminRoleRevoked) error {
	return r.session.OnAdminRoleRevoked(ctx, e)
}
