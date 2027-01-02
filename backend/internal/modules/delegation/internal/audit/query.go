package audit

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	case f.AdminID != nil && f.AdminID.IsZero():
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, text.DelegationAdminActorIdInvalid())
	case f.StoreID != nil && f.StoreID.IsZero():
		return model.AuditLogPage{}, model.Deny(model.DenialInvalidCommand, text.DelegationAdminStoreIdInvalid())
	case f.Action != "" && !f.Action.Known():
		return model.AuditLogPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "action filter is invalid")
	case f.ResourceType != "" && !f.ResourceType.Valid():
		return model.AuditLogPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "resourceType filter is invalid")
	case f.Result != "" && f.Result != model.AuditSucceeded && f.Result != model.AuditFailed && f.Result != model.AuditReplayed:
		return model.AuditLogPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "result filter is invalid")
	}
	if err := model.ValidateRange(f.From, f.To); err != nil {
		return model.AuditLogPage{}, err
	}
	p, err := p.Normalize()
	if err != nil {
		return model.AuditLogPage{}, err
	}
	rows, err := q.ListDelegationAuditLogs(ctx, store.ListDelegationAuditLogsParams{
		SessionID: ids.UUIDPtr(f.SessionID), ActorAdminID: ids.UUIDPtr(f.AdminID), TargetStoreID: ids.UUIDPtr(f.StoreID), Action: string(f.Action),
		ResourceType: string(f.ResourceType), Result: string(f.Result), DateFrom: f.From, DateTo: f.To, ReadActions: model.ReadAuditActions(),
		AfterCreatedAt: afterTime(p.After), AfterID: afterUUID(p.After),
		RowLimit: p.Limit(),
	})
	if err != nil {
		return model.AuditLogPage{}, fmt.Errorf("delegation：列出代行稽核：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.ListDelegationAuditLogsRow) model.PageKey {
		return model.PageKey{CreatedAt: r.DelegationAdminOperationAuditLog.CreatedAt, ID: r.DelegationAdminOperationAuditLog.ID.String()}
	})
	total, err := q.CountDelegationAuditLogs(ctx, store.CountDelegationAuditLogsParams{
		SessionID: ids.UUIDPtr(f.SessionID), ActorAdminID: ids.UUIDPtr(f.AdminID), TargetStoreID: ids.UUIDPtr(f.StoreID), Action: string(f.Action),
		ResourceType: string(f.ResourceType), Result: string(f.Result), DateFrom: f.From, DateTo: f.To, ReadActions: model.ReadAuditActions(),
	})
	if err != nil {
		return model.AuditLogPage{}, fmt.Errorf("delegation：計算代行稽核數：%w", err)
	}
	page := model.AuditLogPage{Total: total, Paging: p, Next: next, Logs: []model.AuditLog{}}
	for _, r := range rows {
		l := toAuditLog(r.DelegationAdminOperationAuditLog)
		l.ReasonCode = r.ReasonCode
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

func afterUUID(k *model.PageKey) *uuid.UUID {
	if k == nil {
		return nil
	}
	id, err := uuid.Parse(k.ID)
	if err != nil {
		return nil
	}
	return &id
}
