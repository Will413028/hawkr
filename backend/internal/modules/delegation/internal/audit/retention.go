package audit

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type expiredCursor struct {
	createdAt time.Time
	id        uuid.UUID
}

func (m *Module) PurgeExpired(ctx context.Context) (int64, error) {
	before := model.AuditRetentionCutoff(m.d.Now())
	var total int64
	var after expiredCursor
	for {
		var seen int
		var deleted int64
		var last expiredCursor
		err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
			seen, deleted, last = 0, 0, after
			rows, err := m.q(ctx).ListExpiredAuditLogs(ctx, store.ListExpiredAuditLogsParams{Before: before, AfterCreatedAt: after.createdAt, AfterID: after.id, RowLimit: model.AuditPurgeBatch})
			if err != nil || len(rows) == 0 {
				return err
			}
			seen, last = len(rows), expiredCursor{createdAt: rows[len(rows)-1].CreatedAt, id: rows[len(rows)-1].ID}
			ids, err := m.unheld(ctx, rows)
			if err != nil || len(ids) == 0 {
				return err
			}
			deleted, err = m.q(ctx).DeleteAuditLogs(ctx, ids)
			return err
		})
		if err != nil {
			return total, fmt.Errorf("delegation：清除過期的代行稽核：%w", err)
		}
		total += deleted
		if seen < model.AuditPurgeBatch {
			return total, nil
		}
		after = last
	}
}

var auditHolds = preservation.Policy[store.ListExpiredAuditLogsRow]{
	Job:      "delegation.purge_audit_logs",
	Accounts: func(r store.ListExpiredAuditLogsRow) []int64 { return preservation.Self(r.TargetSellerAccountID) },
	Stores:   func(r store.ListExpiredAuditLogsRow) []int64 { return preservation.Self(r.TargetStoreID) },
}

func (m *Module) unheld(ctx context.Context, rows []store.ListExpiredAuditLogsRow) ([]uuid.UUID, error) {
	free, _, err := auditHolds.Split(ctx, m.d.Gate, rows)
	if err != nil {
		return nil, fmt.Errorf("delegation：讀取依法保留：%w", err)
	}
	out := make([]uuid.UUID, len(free))
	for i, r := range free {
		out[i] = r.ID
	}
	return out, nil
}
