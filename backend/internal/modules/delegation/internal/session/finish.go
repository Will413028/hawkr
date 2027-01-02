package session

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type finishScope string

const (
	scopeLive  finishScope = "LIVE"
	scopeStale finishScope = "STALE"
	scopeAny   finishScope = "ANY"
)

type revocation struct {
	ByAdminID *ids.AdminID
	Reason    string
}

type finishInput struct {
	Scope        finishScope
	Reason       model.EndReason
	ID           *ids.DelegationSessionID
	ActorAdminID *ids.AdminID
	StoreID      *ids.StoreID
	Revoke       *revocation
}

func endReasonOf(s *string) model.EndReason {
	if s == nil {
		return ""
	}
	return model.EndReason(*s)
}

func idsOf(rows []store.DelegationDelegatedOperationSession) []ids.DelegationSessionID {
	ids := make([]ids.DelegationSessionID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func (m *Module) finish(ctx context.Context, in finishInput) ([]store.DelegationDelegatedOperationSession, error) {
	if in.Scope != scopeStale && !in.Reason.Valid() {
		return nil, fmt.Errorf("delegation：結束代行缺少合法的結束原因 %q", in.Reason)
	}
	if (in.Revoke != nil) != in.Reason.Revokes() {
		return nil, fmt.Errorf("delegation：結束原因 %q 與是否撤銷不一致", in.Reason)
	}
	var out []store.DelegationDelegatedOperationSession
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		now := m.d.Now()
		q := m.q(ctx)
		p := store.FinishDelegationSessionsParams{
			Scope: string(in.Scope), IdleSeconds: int32(model.DelegationIdleTimeout / time.Second), //nolint:gosec // 900
			Now: now, IdleSince: model.IdleSince(now), EndReason: string(in.Reason),
			ID: ids.UUIDPtr(in.ID), ActorAdminID: ids.UUIDPtr(in.ActorAdminID), TargetStoreID: ids.UUIDPtr(in.StoreID),
		}
		if in.Revoke != nil {
			p.Revoke = true
			p.RevokedByAdminID = ids.UUIDPtr(in.Revoke.ByAdminID)
			p.RevokeReason = &in.Revoke.Reason
		}
		rows, err := q.FinishDelegationSessions(ctx, p)
		if err != nil {
			return err
		}
		for _, r := range rows {
			counts, err := q.SessionActionCounts(ctx, store.SessionActionCountsParams{SessionID: r.ID, ReadActions: model.ReadAuditActions()})
			if err != nil {
				return fmt.Errorf("delegation：計算代行動作數：%w", err)
			}
			if err := events.Publish(ctx, m.d.Events, model.SessionEnded{
				EventID: m.d.NewID(), OccurredAt: now,
				SessionID: r.ID, StoreID: r.TargetStoreID, SellerAccountID: r.TargetSellerAccountID,
				Reason: model.DelegationReason(r.ReasonCode), EndReason: endReasonOf(r.EndReason),
				ReadCount: counts.ReadCount, ChangeCount: counts.ChangeCount, RevealCount: counts.RevealCount,
			}); err != nil {
				return err
			}
		}
		out = rows
		return nil
	})
	return out, err
}

func (m *Module) SweepExpired(ctx context.Context) (int, error) {
	rows, err := m.finish(ctx, finishInput{Scope: scopeStale})
	if err != nil {
		return 0, fmt.Errorf("delegation：結束到期的代行：%w", err)
	}
	return len(rows), nil
}
