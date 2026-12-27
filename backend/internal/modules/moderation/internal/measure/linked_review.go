package measure

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) MarkLinkedAccountReviewed(ctx context.Context, in sanction.MarkLinkedAccountReviewedInput) error {
	if err := sanction.Positive(in.AdminID); err != nil {
		return err
	}
	if err := sanction.Positive(in.AccountID); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	notFound := apperr.ForUser(apperr.KindNotFound, text.MeasureLinkedAccountNotFound())
	measure, err := q.MeasureByID(ctx, in.MeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	if err != nil {
		return err
	}
	hits, err := s.d.Linked.LinkedAccountHits(ctx, s.now(), measure.ID, measure.AccountID, &in.AccountID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(hits, func(h seller.LinkedHit) bool { return h.Identity == seller.LinkedBankAccount }) {
		return notFound
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		marked, err := store.New(s.d.DB.Conn(ctx)).MarkLinkedAccountReviewed(ctx, store.MarkLinkedAccountReviewedParams{
			MeasureID: in.MeasureID, AccountID: in.AccountID, Now: s.now(), AdminID: in.AdminID,
		})
		if err != nil || marked == 0 {
			return err
		}
		return s.audit(ctx, in.AdminID, in.Action, in.MeasureID, map[string]any{"linked_account_id": in.AccountID})
	})
}
