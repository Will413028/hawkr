package measure

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) linkedAccounts(ctx context.Context, q *store.Queries, m store.ModerationMeasure) ([]sanction.LinkedAccount, error) {
	if m.Status != string(sanction.MeasureStatusEnforced) || !sanction.MeasureKind(m.Kind).Restrictive() {
		return nil, nil
	}
	hits, err := s.d.Linked.LinkedAccountHits(ctx, s.now(), m.ID, m.AccountID, nil)
	if err != nil || len(hits) == 0 {
		return nil, err
	}
	matched := map[ids.AccountID][]seller.LinkedIdentity{}
	ground := map[ids.AccountID]bool{}
	var accounts []ids.AccountID
	for _, h := range hits {
		if _, ok := matched[h.AccountID]; !ok {
			accounts = append(accounts, h.AccountID)
		}
		matched[h.AccountID] = append(matched[h.AccountID], h.Identity)
		ground[h.AccountID] = ground[h.AccountID] || h.Identity.CountsAsGround()
	}
	linked, err := q.LinkedMeasuresOf(ctx, &m.ID)
	if err != nil {
		return nil, err
	}
	linkedMeasure := make(map[ids.AccountID]ids.MeasureID, len(linked))
	for _, l := range linked {
		linkedMeasure[l.AccountID] = l.ID
	}
	pendingRows, err := q.SharedBankAccountPendingAccounts(ctx, store.SharedBankAccountPendingAccountsParams{At: s.now(), MeasureID: m.ID.UUID()})
	if err != nil {
		return nil, err
	}
	pending := make(map[ids.AccountID]bool, len(pendingRows))
	for _, id := range pendingRows {
		pending[ids.From[ids.AccountID](id)] = true
	}
	reviewRows, err := q.MeasureLinkedReviews(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	reviewedAt := make(map[ids.AccountID]time.Time, len(reviewRows))
	for _, r := range reviewRows {
		reviewedAt[r.AccountID] = r.ReviewedAt
	}
	slices.SortFunc(accounts, ids.AccountID.Compare)
	out := make([]sanction.LinkedAccount, 0, len(accounts))
	for _, accountID := range accounts {
		target, err := s.d.Stores.CurrentStoreStanding(ctx, accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			target, err = s.d.Stores.LatestStoreStanding(ctx, accountID)
		}
		if err != nil {
			return nil, err
		}
		entry := sanction.LinkedAccount{AccountID: accountID, StoreID: target.StoreID, StoreCode: target.StoreCode, Matched: firstMatched(matched[accountID])}
		entry.SharedBankAccountPending = pending[accountID]
		if at, ok := reviewedAt[accountID]; ok {
			entry.ReviewedAt = &at
		}
		id, alreadyLinked := linkedMeasure[accountID]
		if alreadyLinked {
			entry.LinkedMeasureID = &id
		}
		entry.CanCreateLinkedTermination = sanction.CanCreateLinkedTermination(
			sanction.LinkedSourceOf(m.Status, m.Kind, m.TerminationGround, m.AccountID), accountID, ground[accountID], alreadyLinked,
			seller.TerminationTarget{Closed: target.Closed, LatestOfAccount: true},
		)
		if entry.CanCreateLinkedTermination {
			effect := sanction.NewTerminationEffect(seller.GroundLinkedAccount, s.now())
			entry.TerminationEffect = &effect
		}
		out = append(out, entry)
	}
	return out, nil
}

func firstMatched(found []seller.LinkedIdentity) seller.LinkedIdentity {
	for _, kind := range sanction.LinkedIdentityValues() {
		if slices.Contains(found, kind) {
			return kind
		}
	}
	return ""
}
