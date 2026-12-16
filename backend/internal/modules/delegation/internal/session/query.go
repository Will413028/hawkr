package session

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

func revokerDisplayName(admins map[int64]identity.Admin, id *int64) *string {
	if id == nil {
		return nil
	}
	if admin, ok := admins[*id]; ok {
		return &admin.Email
	}
	return nil
}

func delegationSessionRow(ctx context.Context, q *store.Queries, id int64) (store.DelegationDelegatedOperationSession, error) {
	s, err := q.GetDelegationSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, model.Deny(model.DenialSessionNotFound, "找不到指定的代行工作階段")
	}
	if err != nil {
		return s, fmt.Errorf("delegation：讀取代行：%w", err)
	}
	return s, nil
}

func (m *Module) Session(ctx context.Context, id int64) (model.DelegationSession, error) {
	row, err := delegationSessionRow(ctx, m.q(ctx), id)
	if err != nil {
		return model.DelegationSession{}, err
	}
	return toDelegationSession(row, m.d.Now()), nil
}

func (m *Module) SessionForAudit(ctx context.Context, in model.AuditSessionInput) (model.DelegationSession, error) {
	row, err := delegationSessionRow(ctx, m.q(ctx), in.ID)
	if err != nil {
		return model.DelegationSession{}, err
	}
	s := toDelegationSession(row, in.Now)
	switch s.Status {
	case model.DelegationRevoked:
		return s, model.Deny(model.DenialSessionRevoked, "代行工作階段已被撤銷")
	case model.DelegationExpired:
		if in.Origin != model.AuditScheduled {
			return s, model.Deny(model.DenialSessionExpired, "代行工作階段已逾時")
		}
	case model.DelegationActive:
	}
	return s, nil
}

func (m *Module) ActiveSessionsOfStore(ctx context.Context, storeID int64, now time.Time) (int64, error) {
	return m.q(ctx).CountActiveDelegationSessionsOfStore(ctx, store.CountActiveDelegationSessionsOfStoreParams{
		TargetStoreID: storeID, Now: now, IdleSince: model.IdleSince(now),
	})
}

var (
	fulfillmentAreaTerms = []string{"fulfillment", "shipment", "cancel"}
	financeAreaTerms     = []string{"refund", "payment", "finance"}
)

func likePatterns(terms []string) []string {
	out := make([]string, len(terms))
	for i, t := range terms {
		out[i] = "%" + t + "%"
	}
	return out
}

func (m *Module) DelegationSessionSummary(ctx context.Context, id int64) (model.DelegationSummary, error) {
	q := m.q(ctx)
	s, err := delegationSessionRow(ctx, q, id)
	if err != nil {
		return model.DelegationSummary{}, err
	}
	c, err := q.DelegationAuditSummary(ctx, store.DelegationAuditSummaryParams{
		FulfillmentPatterns: likePatterns(fulfillmentAreaTerms), FinancePatterns: likePatterns(financeAreaTerms), SessionID: id,
	})
	if err != nil {
		return model.DelegationSummary{}, fmt.Errorf("delegation：計算代行摘要：%w", err)
	}
	now := m.d.Now()
	end := now
	if s.EndedAt != nil && s.EndedAt.Before(end) {
		end = *s.EndedAt
	}
	if idleExpired(s, now) && s.LastActiveAt.Before(end) {
		end = s.LastActiveAt
	}
	if s.ExpiresAt.Before(end) {
		end = s.ExpiresAt
	}
	duration := max(end.Sub(s.IssuedAt).Truncate(time.Second), 0)
	session := toDelegationSession(s, now)
	if s.RevokedByAdminID != nil {
		admins, err := m.d.Identity.Admins(ctx, []int64{*s.RevokedByAdminID})
		if err != nil {
			return model.DelegationSummary{}, fmt.Errorf("delegation：讀取撤銷的管理員：%w", err)
		}
		session.RevokedByDisplayName = revokerDisplayName(admins, s.RevokedByAdminID)
	}
	return model.DelegationSummary{
		Session:                session,
		Duration:               duration,
		OperationCount:         c.SucceededCount,
		RiskOperationCount:     c.HighRiskCount,
		PendingAuditCount:      c.PendingCount,
		FulfillmentActionCount: c.FulfillmentCount,
		FinanceActionCount:     c.FinanceCount,
		AuditRetentionDays:     model.DelegationAuditRetentionDays,
	}, nil
}

func (m *Module) DelegationSessions(ctx context.Context, f model.DelegationSessionFilter, p model.DelegationPaging) (model.DelegationSessionPage, error) {
	switch {
	case f.AdminID != nil && *f.AdminID <= 0:
		return model.DelegationSessionPage{}, model.Deny(model.DenialInvalidCommand, "actorAdminId 不正確")
	case f.StoreID != nil && *f.StoreID <= 0:
		return model.DelegationSessionPage{}, model.Deny(model.DenialInvalidCommand, "targetStoreId 不正確")
	case f.DisplayCode != "" && !validDisplayCode(f.DisplayCode):
		return model.DelegationSessionPage{}, model.Deny(model.DenialInvalidCommand, "displayCode 格式不正確")
	}
	if err := model.ValidateRange(f.From, f.To); err != nil {
		return model.DelegationSessionPage{}, err
	}
	p, err := p.Normalize()
	if err != nil {
		return model.DelegationSessionPage{}, err
	}
	q := m.q(ctx)
	rows, err := q.ListDelegationSessions(ctx, store.ListDelegationSessionsParams{
		ActorAdminID: f.AdminID, TargetStoreID: f.StoreID, DisplayCode: f.DisplayCode, DateFrom: f.From, DateTo: f.To,
		AfterCreatedAt: afterTime(p.After), AfterID: afterInt64(p.After),
		RowOffset: p.Offset(), RowLimit: p.Limit(),
	})
	if err != nil {
		return model.DelegationSessionPage{}, fmt.Errorf("delegation：列出代行：%w", err)
	}
	rows, next := model.TrimPage(rows, p, func(r store.DelegationDelegatedOperationSession) model.PageKey {
		return model.PageKey{CreatedAt: r.CreatedAt, ID: strconv.FormatInt(r.ID, 10)}
	})
	total, err := q.CountDelegationSessions(ctx, store.CountDelegationSessionsParams{
		ActorAdminID: f.AdminID, TargetStoreID: f.StoreID, DisplayCode: f.DisplayCode, DateFrom: f.From, DateTo: f.To,
	})
	if err != nil {
		return model.DelegationSessionPage{}, fmt.Errorf("delegation：計算代行數：%w", err)
	}
	now := m.d.Now()
	page := model.DelegationSessionPage{Total: total, Paging: p, Next: next, Sessions: []model.DelegationSession{}}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.RevokedByAdminID != nil {
			ids = append(ids, *r.RevokedByAdminID)
		}
	}
	admins, err := m.d.Identity.Admins(ctx, ids)
	if err != nil {
		return model.DelegationSessionPage{}, fmt.Errorf("delegation：讀取撤銷的管理員：%w", err)
	}
	for _, r := range rows {
		s := toDelegationSession(r, now)
		s.RevokedByDisplayName = revokerDisplayName(admins, s.RevokedByAdminID)
		page.Sessions = append(page.Sessions, s)
	}
	return page, nil
}

func afterTime(k *model.PageKey) *time.Time {
	if k == nil {
		return nil
	}
	return &k.CreatedAt
}

func afterInt64(k *model.PageKey) *int64 {
	if k == nil {
		return nil
	}
	id, err := strconv.ParseInt(k.ID, 10, 64)
	if err != nil {
		return nil
	}
	return &id
}

func validDisplayCode(s string) bool {
	if len(s) != 17 || s[:4] != "OPS-" {
		return false
	}
	for i := 4; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}
