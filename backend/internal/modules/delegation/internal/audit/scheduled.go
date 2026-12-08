package audit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func (m *Module) RecordScheduledPublish(ctx context.Context, in model.ScheduledPublishAuditInput) error {
	s, err := m.d.Session.Session(ctx, in.SessionID)
	if err != nil {
		return fmt.Errorf("delegation：讀取排程發布的代行：%w", err)
	}
	q := m.q(ctx)
	postID := in.PostID.String()
	inherited, err := q.LatestDelegationAuditReason(ctx, store.LatestDelegationAuditReasonParams{
		SessionID: s.ID, ResourceID: postID, Action: string(model.AuditPostSchedule),
	})
	notify := true
	switch {
	case err == nil:
		notify = inherited.NotifySeller
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("delegation：讀取排程的操作理由：%w", err)
	}
	notify = notify && model.AuditPostPublish.MayNotifySeller()
	key := model.ScheduledPublishIdempotencyKey(in.ScheduleID)
	row, err := q.InsertScheduledPublishAuditLog(ctx, store.InsertScheduledPublishAuditLogParams{
		ID:                    m.d.NewID(),
		SessionID:             s.ID,
		ActorAdminID:          s.Actor.AdminID,
		ActorDisplayName:      s.Actor.DisplayName,
		TargetStoreID:         s.Target.StoreID,
		TargetSellerAccountID: s.Target.SellerAccountID,
		TargetStoreName:       s.Target.StoreName,
		ResourceID:            postID,
		ResourceName:          model.Optional(truncateRunes(in.Preview, model.ResourceNameMaxRunes)),
		OperationReason:       inherited.OperationReason,
		NotifySeller:          notify,
		CaseReference:         s.CaseReference,
		RequestID:             key,
		CorrelationID:         key,
		IdempotencyKey:        key,
		RiskLevel:             string(model.AuditPostPublish.RiskLevel()),
		Now:                   m.d.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delegation：寫入排程發布的稽核：%w", err)
	}
	if !notify {
		return nil
	}
	return events.Publish(ctx, m.d.Events, delegationCompleted(row, s))
}
