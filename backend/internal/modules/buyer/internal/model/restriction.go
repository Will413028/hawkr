package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type RestrictInput struct {
	MeasureID ids.MeasureID
	BuyerID   ids.BuyerID
	At        time.Time
	EndsAt    *time.Time
}

func RestrictedError() error {
	return apperr.DeveloperOnly(apperr.KindPermissionDenied, "the buyer identity is restricted and cannot perform this action").WithReason(apperr.ReasonBuyerRestricted)
}

type CurrentRestriction struct {
	MeasureID    ids.MeasureID
	RestrictedAt time.Time
}
