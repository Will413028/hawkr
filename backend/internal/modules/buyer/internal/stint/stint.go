package stint

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func Require(ctx context.Context, queries *store.Queries, id int64, active bool) (store.BuyerBuyer, error) {
	l := uitext.LocaleFrom(ctx)
	if err := model.Positive(id); err != nil {
		return store.BuyerBuyer{}, err
	}
	buyerRow, err := queries.LockBuyer(ctx, id)
	if err != nil {
		return buyerRow, model.Error(ctx, err)
	}
	if buyerRow.Status == string(model.Closed) {
		return buyerRow, apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(l))
	}
	if active && buyerRow.Status != string(model.Active) {
		return buyerRow, apperr.ForUser(apperr.KindFailedPrecondition, text.BuyerBeingDeleted(l))
	}
	return buyerRow, nil
}

func RequireActive(ctx context.Context, queries *store.Queries, id int64) error {
	if err := model.Positive(id); err != nil {
		return err
	}
	buyerRow, err := queries.ByID(ctx, id)
	return judgeActive(ctx, buyerRow, err)
}

func RequireActiveShared(ctx context.Context, queries *store.Queries, id int64) error {
	if err := model.Positive(id); err != nil {
		return err
	}
	buyerRow, err := queries.LockBuyerShared(ctx, id)
	return judgeActive(ctx, buyerRow, err)
}

func RequireNotClosed(ctx context.Context, queries *store.Queries, id int64) error {
	if err := model.Positive(id); err != nil {
		return err
	}
	buyerRow, err := queries.ByID(ctx, id)
	return judgeNotClosed(ctx, buyerRow, err)
}

func RequireNotClosedShared(ctx context.Context, queries *store.Queries, id int64) error {
	if err := model.Positive(id); err != nil {
		return err
	}
	buyerRow, err := queries.LockBuyerShared(ctx, id)
	return judgeNotClosed(ctx, buyerRow, err)
}

func judgeActive(ctx context.Context, buyerRow store.BuyerBuyer, err error) error {
	if err := judgeNotClosed(ctx, buyerRow, err); err != nil {
		return err
	}
	if buyerRow.Status != string(model.Active) {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.BuyerBeingDeleted(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func judgeNotClosed(ctx context.Context, buyerRow store.BuyerBuyer, err error) error {
	if err != nil {
		return model.Error(ctx, err)
	}
	if Closed(buyerRow.Status, buyerRow.PiiClearedAt) {
		return apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func Closed(status string, piiClearedAt *time.Time) bool {
	return status == string(model.Closed) || piiClearedAt != nil
}

func Profile(buyerRow store.BuyerBuyer) model.Profile {
	profile := model.Profile{
		BuyerID:      buyerRow.BuyerID,
		AccountID:    buyerRow.AccountID,
		Version:      buyerRow.Version,
		Status:       model.Status(buyerRow.Status),
		Phone:        buyerRow.Phone,
		Avatar:       buyerRow.Avatar,
		City:         buyerRow.City,
		Job:          buyerRow.Job,
		CreatedAt:    buyerRow.CreatedAt,
		UpdatedAt:    buyerRow.UpdatedAt,
		DeletedAt:    buyerRow.DeletedAt,
		PIIClearedAt: buyerRow.PiiClearedAt,
	}
	if buyerRow.DisplayName != nil {
		profile.DisplayName = *buyerRow.DisplayName
	}
	if buyerRow.Gender != nil {
		gender := model.Gender(*buyerRow.Gender)
		profile.Gender = &gender
	}
	if buyerRow.BirthDate.Valid {
		profile.BirthDate = &buyerRow.BirthDate.Time
	}
	return profile
}
