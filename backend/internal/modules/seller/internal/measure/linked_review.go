package measure

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) MarkLinkedAccountReviewed(ctx context.Context, in model.MarkLinkedAccountReviewedInput) error {
	if err := model.Positive(in.AdminID); err != nil {
		return err
	}
	if err := model.Positive(in.AccountID); err != nil {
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
	if !slices.ContainsFunc(hits, func(h model.LinkedHit) bool { return h.Identity == model.LinkedBankAccount }) {
		return notFound
	}
	_, err = q.MarkLinkedAccountReviewed(ctx, store.MarkLinkedAccountReviewedParams{
		MeasureID: in.MeasureID, AccountID: in.AccountID, Now: s.now(), AdminID: in.AdminID,
	})
	return err
}
