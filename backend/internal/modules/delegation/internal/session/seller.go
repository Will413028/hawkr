package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func toSellerSession(r store.DelegationDelegatedOperationSession, c store.SessionActionCountsOfRow, at time.Time) model.SellerSession {
	now := toDelegationSession(r, at)
	return model.SellerSession{
		ID:            r.ID,
		DisplayCode:   r.DisplayCode,
		AdminName:     r.ActorDisplayName,
		Reason:        model.DelegationReason(r.ReasonCode),
		CaseReference: r.CaseReference,
		Capabilities:  now.Capabilities,
		IssuedAt:      r.IssuedAt,
		EndedAt:       r.EndedAt,
		EndReason:     endReasonOf(r.EndReason),
		Active:        now.Status == model.DelegationActive,
		Revoked:       r.Status == string(model.DelegationRevoked),
		ReadCount:     c.ReadCount,
		ChangeCount:   c.ChangeCount,
		RevealCount:   c.RevealCount,

		RecordsExpired: recordsExpired(r.IssuedAt, at),
	}
}

func recordsExpired(issuedAt, now time.Time) bool {
	return issuedAt.Before(model.AuditRetentionCutoff(now))
}

func (m *Module) StoreSessions(ctx context.Context, storeID ids.StoreID, p model.DelegationPaging[ids.DelegationSessionID]) (model.SellerSessionPage, error) {
	if storeID.IsZero() {
		return model.SellerSessionPage{}, model.DenyDeveloper(model.DenialInvalidCommand, "storeId is invalid")
	}
	p, err := p.Normalize()
	if err != nil {
		return model.SellerSessionPage{}, err
	}
	q := m.q(ctx)
	rows, err := q.ListStoreDelegationSessions(ctx, store.ListStoreDelegationSessionsParams{
		TargetStoreID: storeID, AfterCreatedAt: model.AfterTime(p.After), AfterID: model.AfterUUID(p.After), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.SellerSessionPage{}, fmt.Errorf("delegation：列出本店的代行：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationDelegatedOperationSession) model.PageKey[ids.DelegationSessionID] {
		return model.PageKey[ids.DelegationSessionID]{CreatedAt: r.CreatedAt, ID: r.ID}
	})
	sessionIDs := make([]ids.DelegationSessionID, len(rows))
	for i, r := range rows {
		sessionIDs[i] = r.ID
	}
	counts, err := q.SessionActionCountsOf(ctx, store.SessionActionCountsOfParams{SessionIds: ids.UUIDs(sessionIDs), ReadActions: model.ReadAuditActions()})
	if err != nil {
		return model.SellerSessionPage{}, fmt.Errorf("delegation：計算本店代行的動作數：%w", err)
	}
	byID := make(map[ids.DelegationSessionID]store.SessionActionCountsOfRow, len(counts))
	for _, c := range counts {
		byID[c.SessionID] = c
	}
	now := m.d.Now()
	out := model.SellerSessionPage{Sessions: make([]model.SellerSession, 0, len(rows)), Next: next, AuditRetentionDays: model.DelegationAuditRetentionDays}
	for _, r := range rows {
		out.Sessions = append(out.Sessions, toSellerSession(r, byID[r.ID], now))
	}
	return out, nil
}

func (m *Module) StoreSession(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID) (model.SellerSession, error) {
	q := m.q(ctx)
	r, err := q.GetStoreDelegationSession(ctx, store.GetStoreDelegationSessionParams{ID: sessionID, TargetStoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SellerSession{}, model.Deny(model.DenialSessionNotFound, text.DelegationRecordNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.SellerSession{}, fmt.Errorf("delegation：讀取本店的代行：%w", err)
	}
	counts, err := q.SessionActionCounts(ctx, store.SessionActionCountsParams{SessionID: r.ID, ReadActions: model.ReadAuditActions()})
	if err != nil {
		return model.SellerSession{}, fmt.Errorf("delegation：計算本店代行的動作數：%w", err)
	}
	c := store.SessionActionCountsOfRow{SessionID: r.ID, ReadCount: counts.ReadCount, ChangeCount: counts.ChangeCount, RevealCount: counts.RevealCount}
	return toSellerSession(r, c, m.d.Now()), nil
}
