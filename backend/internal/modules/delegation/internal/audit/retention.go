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

func (m *Module) unheld(ctx context.Context, rows []store.ListExpiredAuditLogsRow) ([]uuid.UUID, error) {
	stores := make([]int64, len(rows))
	accounts := make([]int64, len(rows))
	for i, r := range rows {
		stores[i], accounts[i] = r.TargetStoreID, r.TargetSellerAccountID
	}
	now := m.d.Now().UTC()
	heldStores, err := m.d.Preservation.HeldSubjects(ctx, preservation.SubjectStore, stores, now)
	if err != nil {
		return nil, fmt.Errorf("delegation：讀取店家的依法保留：%w", err)
	}
	heldAccounts, err := m.d.Preservation.HeldSubjects(ctx, preservation.SubjectAccount, accounts, now)
	if err != nil {
		return nil, fmt.Errorf("delegation：讀取帳號的依法保留：%w", err)
	}
	var out []uuid.UUID
	for _, r := range rows {
		if !heldStores[r.TargetStoreID] && !heldAccounts[r.TargetSellerAccountID] {
			out = append(out, r.ID)
		}
	}
	return out, nil
}
