package audit

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (m *Module) StoreSessionActions(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID, p model.DelegationPaging[ids.AdminAuditLogID]) (model.SellerActionPage, error) {
	p, err := p.Normalize()
	if err != nil {
		return model.SellerActionPage{}, err
	}
	rows, err := m.q(ctx).ListStoreSessionActions(ctx, store.ListStoreSessionActionsParams{
		SessionID: sessionID, TargetStoreID: storeID, AfterCreatedAt: model.AfterTime(p.After), AfterID: model.AfterUUID(p.After), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.SellerActionPage{}, fmt.Errorf("delegation：列出本店代行的動作：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationAdminOperationAuditLog) model.PageKey[ids.AdminAuditLogID] {
		return model.PageKey[ids.AdminAuditLogID]{CreatedAt: r.CreatedAt, ID: r.ID}
	})
	out := model.SellerActionPage{Actions: make([]model.SellerAction, 0, len(rows)), Next: next}
	for _, r := range rows {
		a := model.SellerAction{
			ID: r.ID, Action: model.AuditAction(r.Action), Capability: model.Capability(r.Capability),
			ResourceType: model.AuditResourceType(r.ResourceType), Result: model.AuditResult(r.Result), OccurredAt: r.CreatedAt,
		}
		if r.ResourceID != nil {
			a.ResourceID = *r.ResourceID
		}
		if r.ResourceName != nil {
			a.ResourceName = *r.ResourceName
		}
		out.Actions = append(out.Actions, a)
	}
	return out, nil
}
