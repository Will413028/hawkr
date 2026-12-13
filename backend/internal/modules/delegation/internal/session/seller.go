package session

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func toSellerSession(r store.DelegationDelegatedOperationSession, c store.SessionActionCountsOfRow, now model.DelegationSession) model.SellerSession {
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
		Active:        now.Status == model.DelegationActive && r.EndedAt == nil,
		Revoked:       r.Status == string(model.DelegationRevoked),
		ReadCount:     c.ReadCount,
		ChangeCount:   c.ChangeCount,
		RevealCount:   c.RevealCount,
	}
}

func (m *Module) StoreSessions(ctx context.Context, storeID int64, p model.DelegationPaging) (model.SellerSessionPage, error) {
	if storeID <= 0 {
		return model.SellerSessionPage{}, model.Deny(model.DenialInvalidCommand, "storeId 不正確")
	}
	p, err := p.Normalize()
	if err != nil {
		return model.SellerSessionPage{}, err
	}
	q := m.q(ctx)
	rows, err := q.ListStoreDelegationSessions(ctx, store.ListStoreDelegationSessionsParams{
		TargetStoreID: storeID, AfterCreatedAt: afterTime(p.After), AfterID: afterInt64(p.After), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.SellerSessionPage{}, fmt.Errorf("delegation：列出本店的代行：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationDelegatedOperationSession) model.PageKey {
		return model.PageKey{CreatedAt: r.CreatedAt, ID: strconv.FormatInt(r.ID, 10)}
	})
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	counts, err := q.SessionActionCountsOf(ctx, ids)
	if err != nil {
		return model.SellerSessionPage{}, fmt.Errorf("delegation：計算本店代行的動作數：%w", err)
	}
	byID := make(map[int64]store.SessionActionCountsOfRow, len(counts))
	for _, c := range counts {
		byID[c.SessionID] = c
	}
	now := m.d.Now()
	out := model.SellerSessionPage{Sessions: make([]model.SellerSession, 0, len(rows)), Next: next}
	for _, r := range rows {
		out.Sessions = append(out.Sessions, toSellerSession(r, byID[r.ID], toDelegationSession(r, now)))
	}
	return out, nil
}

func (m *Module) StoreSession(ctx context.Context, storeID, sessionID int64) (model.SellerSession, error) {
	q := m.q(ctx)
	r, err := q.GetStoreDelegationSession(ctx, store.GetStoreDelegationSessionParams{ID: sessionID, TargetStoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SellerSession{}, model.Deny(model.DenialSessionNotFound, "找不到指定的代行紀錄")
	}
	if err != nil {
		return model.SellerSession{}, fmt.Errorf("delegation：讀取本店的代行：%w", err)
	}
	counts, err := q.SessionActionCounts(ctx, r.ID)
	if err != nil {
		return model.SellerSession{}, fmt.Errorf("delegation：計算本店代行的動作數：%w", err)
	}
	c := store.SessionActionCountsOfRow{SessionID: r.ID, ReadCount: counts.ReadCount, ChangeCount: counts.ChangeCount, RevealCount: counts.RevealCount}
	return toSellerSession(r, c, toDelegationSession(r, m.d.Now())), nil
}
