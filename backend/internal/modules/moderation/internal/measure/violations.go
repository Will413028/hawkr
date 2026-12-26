package measure

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s *Service) Violation(ctx context.Context, violationID uuid.UUID) (sanction.Violation, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.ViolationByID(ctx, violationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.Violation{}, apperr.ForUser(apperr.KindNotFound, text.MeasureViolationNotFound())
	}
	if err != nil {
		return sanction.Violation{}, err
	}
	out, err := toViolations(ctx, q, []store.ModerationViolation{row})
	if err != nil {
		return sanction.Violation{}, err
	}
	return out[0], nil
}

func (s *Service) Violations(ctx context.Context, in sanction.ViolationListInput) (sanction.ViolationPage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.ViolationPage{}, err
	}
	if in.StoreID < 0 || in.AccountID < 0 {
		return sanction.ViolationPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive")
	}
	params := store.AdminViolationsParams{PageSize: size + 1}
	if in.StoreID > 0 {
		params.StoreID = &in.StoreID
	}
	if in.AccountID > 0 {
		params.AccountID = &in.AccountID
	}
	if in.Status != nil {
		if err := sanction.OneOf(*in.Status, sanction.ViolationStatusValues(), "Status", apperr.DeveloperOnly(apperr.KindInvalidInput, "violation status is invalid")); err != nil {
			return sanction.ViolationPage{}, err
		}
		params.Status = (*string)(in.Status)
	}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.AdminViolations(ctx, params)
	if err != nil {
		return sanction.ViolationPage{}, err
	}
	items, err := toViolations(ctx, q, rows)
	if err != nil {
		return sanction.ViolationPage{}, err
	}
	page := sanction.ViolationPage{Items: items}
	if len(page.Items) > int(size) {
		page.Items = page.Items[:size]
		last := page.Items[size-1]
		page.Next = &sanction.ViolationCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}
