package kyc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) match(ctx context.Context, q *store.Queries, row store.SellerKycApplication, accountID ids.AccountID, now time.Time) (blocked bool, err error) {
	if row.TaxID == nil {
		return false, nil
	}
	matches, err := q.MeasureIdentityMatches(ctx, store.MeasureIdentityMatchesParams{At: now, Hashes: s.p.hashes(taxInput(*row.TaxID)), AccountID: accountID.UUID()})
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

func (s *Service) LinkedAccountHits(ctx context.Context, at time.Time, measureID ids.MeasureID, exceptAccountID ids.AccountID, accountID *ids.AccountID) ([]model.LinkedHit, error) {
	rows, err := store.New(s.d.DB.Conn(ctx)).LinkedAccountHits(ctx, store.LinkedAccountHitsParams{At: at, MeasureID: measureID.UUID(), ExceptAccountID: exceptAccountID.UUID(), AccountID: ids.UUIDPtr(accountID)})
	if err != nil {
		return nil, err
	}
	hits := make([]model.LinkedHit, 0, len(rows))
	for _, r := range rows {
		identity, ok := linkedIdentityOf(r.Field)
		if !ok {
			return nil, fmt.Errorf("seller：關聯帳號比對命中不認得的欄位 %s", r.Field)
		}
		hits = append(hits, model.LinkedHit{AccountID: ids.From[ids.AccountID](r.AccountID), Identity: identity})
	}
	return hits, nil
}

func (s *Service) MeasureLinkedAccountIDs(ctx context.Context, q db.DBTX, accountID ids.AccountID) ([]ids.AccountID, error) {
	linked, err := store.New(q).MeasureLinkedAccountIDs(ctx, accountID.UUID())
	return ids.FromSlice[ids.AccountID](linked), err
}
