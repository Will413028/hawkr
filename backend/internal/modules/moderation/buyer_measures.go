package moderation

import "github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"

type (
	BuyerMeasureKind         = buyermeasure.Kind
	BuyerMeasurePeriod       = buyermeasure.Period
	BuyerMeasure             = buyermeasure.Measure
	CreateBuyerMeasureInput  = buyermeasure.CreateInput
	CreateBuyerMeasureResult = buyermeasure.CreateResult
	UpdateBuyerMeasureInput  = buyermeasure.UpdateInput
	RevokeBuyerMeasureInput  = buyermeasure.RevokeInput
	BuyerMeasureEndCause     = buyermeasure.EndCause
)

const (
	BuyerWarning         = buyermeasure.Warning
	BuyerRestriction     = buyermeasure.Restriction
	AccountSuspension    = buyermeasure.Suspension
	BuyerContentTakedown = buyermeasure.Takedown

	BuyerMeasureRevokedEnd    = buyermeasure.EndRevoked
	BuyerMeasureExpired       = buyermeasure.EndExpired
	BuyerMeasureAccountClosed = buyermeasure.EndAccountDeleted
)

func BuyerMeasureKindValues() []BuyerMeasureKind { return buyermeasure.KindValues() }
