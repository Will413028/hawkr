package audit

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func (m *Module) RecordOperation(ctx context.Context, in model.OperationAuditInput, outcome model.OperationOutcome) error {
	return m.recordOperation(ctx, in, outcome, model.AuditSucceeded)
}

func (m *Module) recordOperation(ctx context.Context, in model.OperationAuditInput, outcome model.OperationOutcome, result model.AuditResult) error {
	if err := validateOperation(in); err != nil {
		return err
	}
	now := m.d.Now()
	s, err := m.d.Session.SessionForAudit(ctx, model.AuditSessionInput{ID: in.SessionID, Origin: model.AuditInteractive, Now: now})
	if err != nil {
		return err
	}
	if err := model.CheckSession(s, in.Capability); err != nil {
		return err
	}
	q := m.q(ctx)
	id := in.AuditID
	if id == (uuid.UUID{}) {
		id = m.d.NewID()
	}
	row, err := q.InsertOperationAuditLog(ctx, store.InsertOperationAuditLogParams{
		Result:                string(result),
		ID:                    id,
		SessionID:             s.ID,
		ActorAdminID:          s.Actor.AdminID,
		ActorDisplayName:      s.Actor.DisplayName,
		TargetStoreID:         s.Target.StoreID,
		TargetSellerAccountID: s.Target.SellerAccountID,
		TargetStoreName:       s.Target.StoreName,
		Capability:            string(in.Capability),
		Action:                string(in.Action),
		ResourceType:          string(in.ResourceType),
		ResourceID:            model.Optional(in.ResourceID),
		ResourceName:          model.Optional(truncateRunes(in.ResourceName, model.ResourceNameMaxRunes)),
		RequestID:             in.RequestID,
		CorrelationID:         in.CorrelationID,
		PayloadHash:           model.Optional(in.PayloadHash),
		ResourceVersionBefore: in.ResourceVersionBefore,
		UserAgent:             model.Optional(in.UserAgent),
		RiskLevel:             string(in.Action.RiskLevel()),
		Now:                   now,
	})
	if err != nil {
		return fmt.Errorf("delegation：寫入代行稽核：%w", err)
	}
	var after *int64
	if outcome.VersionAfter != 0 {
		after = &outcome.VersionAfter
	}
	changed, err := encodeChangedFields(outcome.ChangedFields)
	if err != nil {
		return fmt.Errorf("delegation：編碼變更的欄位：%w", err)
	}
	row, err = q.SetAuditLogOutcome(ctx, store.SetAuditLogOutcomeParams{
		ChangedFields:        changed,
		ID:                   row.ID,
		ResourceID:           model.Optional(outcome.ResourceID),
		ResourceName:         model.Optional(truncateRunes(outcome.ResourceName, model.ResourceNameMaxRunes)),
		ResourceVersionAfter: after,
	})
	if err != nil {
		return fmt.Errorf("delegation：補上代行稽核的資源：%w", err)
	}
	if len(outcome.Items) > 0 && in.Action != model.AuditProductBatchUnpublish {
		return fmt.Errorf("delegation：只有批次動作的稽核列帶商品清單，卻收到 %s 的 %d 項", in.Action, len(outcome.Items))
	}
	for _, it := range outcome.Items {
		before, after := it.VersionBefore, it.VersionAfter
		if err := q.InsertDelegationAuditLogItem(ctx, store.InsertDelegationAuditLogItemParams{
			AuditLogID: row.ID, ResourceID: it.ResourceID, ResourceName: model.Optional(truncateRunes(it.ResourceName, model.ResourceNameMaxRunes)),
			ResourceVersionBefore: &before, ResourceVersionAfter: &after,
		}); err != nil {
			return fmt.Errorf("delegation：寫入批次稽核的商品 %s：%w", it.ResourceID, err)
		}
	}
	return nil
}

func (m *Module) SucceededOperationExists(ctx context.Context, id uuid.UUID) (bool, error) {
	ok, err := m.q(ctx).SucceededAuditLogExists(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delegation：讀取這次代行寫入的稽核列：%w", err)
	}
	return ok, nil
}

func (m *Module) RecordReplay(ctx context.Context, in model.OperationAuditInput) error {
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		first, err := m.q(ctx).GetFirstSucceededOperationByRequest(ctx, store.GetFirstSucceededOperationByRequestParams{
			SessionID: in.SessionID, RequestID: in.RequestID, Action: string(in.Action),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return m.recordOperation(ctx, in, model.OperationOutcome{ResourceID: in.ResourceID, ResourceName: in.ResourceName}, model.AuditReplayed)
		}
		if err != nil {
			return fmt.Errorf("delegation：讀取重送的第一次稽核列：%w", err)
		}
		outcome := model.OperationOutcome{ResourceID: deref(first.ResourceID), ResourceName: deref(first.ResourceName), VersionAfter: deref(first.ResourceVersionAfter), ChangedFields: decodeChangedFields(first.ChangedFields)}
		if in.Action == model.AuditProductBatchUnpublish {
			items, err := m.q(ctx).ListDelegationAuditLogItems(ctx, first.ID)
			if err != nil {
				return fmt.Errorf("delegation：讀取批次稽核的商品清單：%w", err)
			}
			for _, it := range items {
				outcome.Items = append(outcome.Items, model.AuditItem{
					ResourceID: it.ResourceID, ResourceName: deref(it.ResourceName),
					VersionBefore: deref(it.ResourceVersionBefore), VersionAfter: deref(it.ResourceVersionAfter),
				})
			}
		}
		return m.recordOperation(ctx, in, outcome, model.AuditReplayed)
	})
}

func validateOperation(in model.OperationAuditInput) error {
	switch {
	case !in.Action.Known() || in.Action.DenialOnly():
		return model.Deny(model.DenialInvalidCommand, "action 不是代行可記成功的動作")
	case !in.ResourceType.Valid():
		return model.Deny(model.DenialInvalidCommand, "resourceType 不正確")
	case !in.Capability.Valid():
		return model.Deny(model.DenialInvalidCommand, "capability 不正確")
	case in.RequestID == "" || (in.PayloadHash == "" && !in.Action.IsRead()):
		return model.Deny(model.DenialInvalidCommand, "requestId 與請求內容雜湊為必填")
	}
	return nil
}

func (m *Module) RecordFailure(ctx context.Context, in model.FailureAuditInput) error {
	if !in.Action.Known() || !in.ResourceType.Valid() || !in.Capability.Valid() {
		return fmt.Errorf("delegation：失敗稽核的動作、資源種類或能力不在登錄的值域內：%s %s %s", in.Action, in.ResourceType, in.Capability)
	}
	s := in.Session
	return m.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := m.q(ctx).InsertFailedAuditLog(ctx, store.InsertFailedAuditLogParams{
			ID:                    m.d.NewID(),
			SessionID:             s.ID,
			ActorAdminID:          s.Actor.AdminID,
			ActorDisplayName:      s.Actor.DisplayName,
			TargetStoreID:         s.Target.StoreID,
			TargetSellerAccountID: s.Target.SellerAccountID,
			TargetStoreName:       s.Target.StoreName,
			Capability:            string(in.Capability),
			Action:                string(in.Action),
			ResourceType:          string(in.ResourceType),
			ResourceID:            model.Optional(in.ResourceID),
			ResourceName:          model.Optional(truncateRunes(in.ResourceName, model.ResourceNameMaxRunes)),
			FailureReason:         model.FailureReasonOf(in.Cause),
			RequestID:             in.RequestID,
			CorrelationID:         in.CorrelationID,
			ResourceVersionBefore: in.ResourceVersionBefore,
			UserAgent:             model.Optional(in.UserAgent),
			RiskLevel:             string(in.Action.RiskLevel()),
			Now:                   m.d.Now(),
		})
		if err != nil {
			return fmt.Errorf("delegation：寫入失敗的代行稽核：%w", err)
		}
		return nil
	})
}
