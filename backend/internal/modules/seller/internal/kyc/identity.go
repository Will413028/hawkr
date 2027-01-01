package kyc

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Service) match(ctx context.Context, q *store.Queries, row store.SellerKycApplication, accountID uuid.UUID, now time.Time) (blocked bool, err error) {
	if row.TaxID == nil {
		return false, nil
	}
	matches, err := q.MeasureIdentityMatches(ctx, store.MeasureIdentityMatchesParams{At: now, Hashes: s.p.hashes(taxInput(*row.TaxID)), AccountID: accountID})
	if err != nil {
		return false, err
	}
	for _, m := range matches {
		if model.SanctionIdentityKind(m.Kind) == model.IdentityTaxID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) LinkedAccountHits(ctx context.Context, at time.Time, measureID uuid.UUID, exceptAccountID uuid.UUID, accountID *uuid.UUID) ([]model.LinkedHit, error) {
	rows, err := store.New(s.d.DB.Conn(ctx)).LinkedAccountHits(ctx, store.LinkedAccountHitsParams{At: at, MeasureID: measureID, ExceptAccountID: exceptAccountID, AccountID: accountID})
	if err != nil {
		return nil, err
	}
	hits := make([]model.LinkedHit, 0, len(rows))
	for _, r := range rows {
		identity, ok := linkedIdentityOf(r.Field)
		if !ok {
			return nil, fmt.Errorf("seller：關聯帳號比對命中不認得的欄位 %s", r.Field)
		}
		hits = append(hits, model.LinkedHit{AccountID: r.AccountID, Identity: identity})
	}
	return hits, nil
}

func (s *Service) MeasureLinkedAccountIDs(ctx context.Context, q db.DBTX, accountID uuid.UUID) ([]uuid.UUID, error) {
	return store.New(q).MeasureLinkedAccountIDs(ctx, accountID)
}
