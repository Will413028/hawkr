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

func (m *Module) LookupOperation(ctx context.Context, in model.OperationAuditInput) (model.AuditLog, bool, error) {
	if err := validateOperation(in); err != nil {
		return model.AuditLog{}, false, err
	}
	existing, err := m.q(ctx).GetDelegationAuditLogByIdempotencyKey(ctx, store.GetDelegationAuditLogByIdempotencyKeyParams{
		SessionID: in.SessionID, IdempotencyKey: model.Optional(in.RequestID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AuditLog{}, false, nil
	}
	if err != nil {
		return model.AuditLog{}, false, fmt.Errorf("delegation：讀取稽核的冪等鍵：%w", err)
	}
	if !sameOperation(existing, in) {
		return model.AuditLog{}, false, model.Deny(model.DenialIdempotencyKeyReused, "request_id 已用於不同的請求內容")
	}
	out := toAuditLog(existing)
	replay, err := m.q(ctx).GetOperationReplay(ctx, existing.ID)
	switch {
	case err == nil:
		out.Replay = replay
	case !errors.Is(err, pgx.ErrNoRows):
		return model.AuditLog{}, false, fmt.Errorf("delegation：讀取代行重送的回應：%w", err)
	}
	if model.AuditAction(existing.Action) == model.AuditProductBatchUnpublish {
		items, err := m.q(ctx).ListDelegationAuditLogItems(ctx, existing.ID)
		if err != nil {
			return model.AuditLog{}, false, fmt.Errorf("delegation：讀取批次稽核的商品清單：%w", err)
		}
		for _, it := range items {
			out.Items = append(out.Items, model.AuditItem{
				ResourceID: it.ResourceID, ResourceName: deref(it.ResourceName),
				VersionBefore: deref(it.ResourceVersionBefore), VersionAfter: deref(it.ResourceVersionAfter),
			})
		}
	}
	return out, true, nil
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func (m *Module) RecordOperation(ctx context.Context, in model.OperationAuditInput, outcome model.OperationOutcome) error {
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
	notify := in.NotifySeller && in.Action.MayNotifySeller()
	row, err := q.InsertSucceededAuditLog(ctx, store.InsertSucceededAuditLogParams{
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
		OperationReason:       model.Optional(in.OperationReason),
		CaseReference:         s.CaseReference,
		RequestID:             in.RequestID,
		CorrelationID:         in.CorrelationID,
		IdempotencyKey:        in.RequestID,
		PayloadHash:           model.Optional(in.PayloadHash),
		ResourceVersionBefore: in.ResourceVersionBefore,
		UserAgent:             model.Optional(in.UserAgent),
		RiskLevel:             string(in.Action.RiskLevel()),
		NotifySeller:          notify,
		Now:                   now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrOperationKeyTaken
	}
	if err != nil {
		return fmt.Errorf("delegation：寫入代行稽核：%w", err)
	}
	var after *int64
	if outcome.VersionAfter != 0 {
		after = &outcome.VersionAfter
	}
	row, err = q.SetAuditLogOutcome(ctx, store.SetAuditLogOutcomeParams{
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
	if len(outcome.Snapshot) > 0 {
		if err := q.InsertOperationReplay(ctx, store.InsertOperationReplayParams{AuditLogID: row.ID, Response: outcome.Snapshot, Now: now}); err != nil {
			return fmt.Errorf("delegation：寫入代行重送的回應：%w", err)
		}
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
	if row.NotifiedAt != nil {
		return events.Publish(ctx, m.d.Events, delegationCompleted(row, s))
	}
	return nil
}

func sameOperation(l store.DelegationAdminOperationAuditLog, in model.OperationAuditInput) bool {
	if l.Action != string(in.Action) || l.ResourceType != string(in.ResourceType) {
		return false
	}
	if in.ResourceID != "" && (l.ResourceID == nil || *l.ResourceID != in.ResourceID) {
		return false
	}
	return l.PayloadHash != nil && *l.PayloadHash == in.PayloadHash
}

func validateOperation(in model.OperationAuditInput) error {
	switch {
	case !in.Action.Known() || in.Action.DenialOnly():
		return model.Deny(model.DenialInvalidCommand, "action 不是代行的寫入動作")
	case !in.ResourceType.Valid():
		return model.Deny(model.DenialInvalidCommand, "resourceType 不正確")
	case !in.Capability.Valid():
		return model.Deny(model.DenialInvalidCommand, "capability 不正確")
	case in.RequestID == "" || in.PayloadHash == "":
		return model.Deny(model.DenialInvalidCommand, "requestId 與請求內容雜湊為必填")
	}
	if _, ok := model.LegalOperationReason(in.OperationReason); !ok {
		return model.Deny(model.DenialInvalidCommand, "操作原因必須是去除首尾空白後 1 到 100 字、不含控制字元的文字")
	}
	return nil
}

func (m *Module) RecordFailure(ctx context.Context, in model.FailureAuditInput) error {
	if !in.Action.Known() || !in.ResourceType.Valid() || !in.Capability.Valid() {
		return fmt.Errorf("delegation：失敗稽核的動作、資源種類或能力不在登錄的值域內：%s %s %s", in.Action, in.ResourceType, in.Capability)
	}
	s := in.Session
	reason, _ := model.LegalOperationReason(in.OperationReason)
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
			OperationReason:       model.Optional(reason),
			CaseReference:         s.CaseReference,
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
