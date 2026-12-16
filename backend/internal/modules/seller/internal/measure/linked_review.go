package measure

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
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
	hit, err := q.BankFingerprintHitExists(ctx, store.BankFingerprintHitExistsParams{At: s.now(), MeasureID: in.MeasureID, AccountID: in.AccountID})
	if err != nil {
		return err
	}
	if !hit {
		return apperr.NotFound("找不到這筆措施的這個關聯帳號")
	}
	_, err = q.MarkLinkedAccountReviewed(ctx, store.MarkLinkedAccountReviewedParams{
		MeasureID: in.MeasureID, AccountID: in.AccountID, Now: s.now(), AdminID: in.AdminID,
	})
	return err
}
