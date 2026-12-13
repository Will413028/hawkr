package audit

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func (m *Module) DelegationAuditLogs(ctx context.Context, f model.AuditLogFilter, p model.DelegationPaging) (model.AuditLogPage, error) {
	q := m.q(ctx)
	if f.SessionID != nil {
		_, err := m.d.Session.Session(ctx, *f.SessionID)
		if err != nil {
			return model.AuditLogPage{}, err
		}
	}
	switch {
	case f.AdminID != nil && *f.AdminID <= 0:
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, "actorAdminId 不正確")
	case f.StoreID != nil && *f.StoreID <= 0:
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, "targetStoreId 不正確")
	case f.Action != "" && !f.Action.Known():
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, "action 篩選值不正確")
	case f.ResourceType != "" && !f.ResourceType.Valid():
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, "resourceType 篩選值不正確")
	case f.Result != "" && f.Result != model.AuditPending && f.Result != model.AuditSucceeded && f.Result != model.AuditFailed && f.Result != model.AuditReplayed:
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, "result 篩選值不正確")
	}
	if err := model.ValidateRange(f.From, f.To); err != nil {
		return model.AuditLogPage{}, err
	}
	p, err := p.Normalize()
	if err != nil {
		return model.AuditLogPage{}, err
	}
	rows, err := q.ListDelegationAuditLogs(ctx, store.ListDelegationAuditLogsParams{
		SessionID: f.SessionID, ActorAdminID: f.AdminID, TargetStoreID: f.StoreID, Action: string(f.Action),
		ResourceType: string(f.ResourceType), Result: string(f.Result), DateFrom: f.From, DateTo: f.To,
		AfterCreatedAt: afterTime(p.After), AfterID: afterUUID(p.After),
		RowOffset: p.Offset(), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.AuditLogPage{}, fmt.Errorf("delegation：列出代行稽核：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.ListDelegationAuditLogsRow) model.PageKey {
		return model.PageKey{CreatedAt: r.DelegationAdminOperationAuditLog.CreatedAt, ID: r.DelegationAdminOperationAuditLog.ID.String()}
	})
	total, err := q.CountDelegationAuditLogs(ctx, store.CountDelegationAuditLogsParams{
		SessionID: f.SessionID, ActorAdminID: f.AdminID, TargetStoreID: f.StoreID, Action: string(f.Action),
		ResourceType: string(f.ResourceType), Result: string(f.Result), DateFrom: f.From, DateTo: f.To,
	})
	if err != nil {
		return model.AuditLogPage{}, fmt.Errorf("delegation：計算代行稽核數：%w", err)
	}
	page := model.AuditLogPage{Total: total, Paging: p, Next: next, Logs: []model.AuditLog{}}
	for _, r := range rows {
		l := toAuditLog(r.DelegationAdminOperationAuditLog)
		l.ReasonCode = r.ReasonCode
		l.ReasonLabel = r.ReasonLabel
		l.CaseReference = r.CaseReference
		page.Logs = append(page.Logs, l)
	}
	return page, nil
}

func afterTime(k *model.PageKey) *time.Time {
	if k == nil {
		return nil
	}
	return &k.CreatedAt
}

func afterUUID(k *model.PageKey) pgtype.UUID {
	if k == nil {
		return pgtype.UUID{}
	}
	id, err := uuid.Parse(k.ID)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}
