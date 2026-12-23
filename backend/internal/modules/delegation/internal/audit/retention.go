package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func (m *Module) PurgeExpired(ctx context.Context) (int64, error) {
	before := m.d.Now().Add(-model.DelegationAuditRetentionDays * 24 * time.Hour)
	var total int64
	for {
		n, err := m.q(ctx).DeleteExpiredAuditLogs(ctx, store.DeleteExpiredAuditLogsParams{Before: before, RowLimit: model.AuditPurgeBatch})
		if err != nil {
			return total, fmt.Errorf("delegation：清除過期的代行稽核：%w", err)
		}
		total += n
		if n < model.AuditPurgeBatch {
			return total, nil
		}
	}
}
