//go:build integration

package app

import (
	"context"
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type noCatalogSeller struct{}

func (noCatalogSeller) hasActive(context.Context, uuid.UUID) (bool, error)         { return false, nil }
func (noCatalogSeller) hasOpenReview(context.Context, uuid.UUID) (bool, error)     { return false, nil }
func (noCatalogSeller) shippingFeeConfigured(context.Context, int64) (bool, error) { return true, nil }
func (noCatalogSeller) assessRepost(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	return seller.AssessRepostResult{}, errors.New("app test: seller repost assessment is not wired")
}
func (noCatalogSeller) linkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) {
	return nil, errors.New("app test: seller identity lookup is not wired")
}
