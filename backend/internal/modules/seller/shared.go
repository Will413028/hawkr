package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
)

const (
	RestrictionFromMeasure          = model.RestrictionFromMeasure
	TerminationBlockStoreClosed     = model.TerminationBlockStoreClosed
	TerminationBlockStoreSuperseded = model.TerminationBlockStoreSuperseded
	ViolationForbidden              = model.ViolationForbidden
	ViolationOptional               = model.ViolationOptional
	ViolationRequired               = model.ViolationRequired
)

func ErrStoreActionUnavailable(reasons []StoreActionUnavailableReason, a StoreAction) error {
	return model.ErrStoreActionUnavailable(reasons, a)
}

func StoreError(ctx context.Context, err error) error { return model.Error(ctx, err) }

func ErrStoreNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
}
