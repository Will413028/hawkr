package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type expiredCursor struct {
	createdAt time.Time
	id        ids.AdminAuditLogID
}

func (m *Module) PurgeExpired(ctx context.Context) (int64, error) {
	before := model.AuditRetentionCutoff(m.d.Now())
	done, err := retention.Drain(ctx, m.d.DB, m.d.Gate, auditHolds, model.AuditPurgeBatch,
		func(ctx context.Context, after expiredCursor) ([]store.ListExpiredAuditLogsRow, error) {
			return m.q(ctx).ListExpiredAuditLogs(ctx, store.ListExpiredAuditLogsParams{Before: before, AfterCreatedAt: after.createdAt, AfterID: after.id.UUID(), RowLimit: model.AuditPurgeBatch})
		},
		func(r store.ListExpiredAuditLogsRow) expiredCursor {
			return expiredCursor{createdAt: r.CreatedAt, id: r.ID}
		},
		func(ctx context.Context, free, _ []store.ListExpiredAuditLogsRow) (int64, error) {
			if len(free) == 0 {
				return 0, nil
			}
			batch := make([]ids.AdminAuditLogID, len(free))
			for i, r := range free {
				batch[i] = r.ID
			}
			return m.q(ctx).DeleteAuditLogs(ctx, ids.UUIDs(batch))
		})
	if err != nil {
		return done.Cleared, fmt.Errorf("delegation：清除過期的代行稽核：%w", err)
	}
	return done.Cleared, nil
}

var auditHolds = retention.Policy[store.ListExpiredAuditLogsRow]{
	Job:      "delegation.purge_audit_logs",
	Accounts: func(r store.ListExpiredAuditLogsRow) []ids.AccountID { return retention.Self(r.TargetSellerAccountID) },
	Stores:   func(r store.ListExpiredAuditLogsRow) []ids.StoreID { return retention.Self(r.TargetStoreID) },
}
