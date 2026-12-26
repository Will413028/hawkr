package seller

import (
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

type MeasureBasis = model.Basis

type RiskGround = model.RiskGround

type TerminationGround = model.TerminationGround

type TerminationViolationRequirement = model.TerminationViolationRequirement

type LinkedIdentity = model.LinkedIdentity

const (
	GroundNotice             = model.GroundNotice
	GroundMaterialBreach     = model.GroundMaterialBreach
	GroundCeasedBusiness     = model.GroundCeasedBusiness
	GroundDissolution        = model.GroundDissolution
	GroundBankruptcy         = model.GroundBankruptcy
	GroundLicenseRevoked     = model.GroundLicenseRevoked
	GroundFoodSafetyIncident = model.GroundFoodSafetyIncident
	GroundFraud              = model.GroundFraud
	GroundPlatformSecurity   = model.GroundPlatformSecurity
	GroundOtherSerious       = model.GroundOtherSerious
	GroundLinkedAccount      = model.GroundLinkedAccount
	LinkedUBN                = model.LinkedUBN
	LinkedBankAccount        = model.LinkedBankAccount
	RiskTransaction          = model.RiskTransaction
	RiskFoodSafety           = model.RiskFoodSafety
	RiskFraud                = model.RiskFraud
	RiskPersonalData         = model.RiskPersonalData
	RiskInfringement         = model.RiskInfringement
	RiskSecurity             = model.RiskSecurity
	RiskFulfillment          = model.RiskFulfillment
	RiskExternalOrder        = model.RiskExternalOrder
	MaterialBreachCure       = model.MaterialBreachCure
	StoreRetireAfter         = model.StoreRetireAfter
)

func RiskGroundValues() []RiskGround { return model.RiskGroundValues() }

func TerminationViolationRequirementValues() []TerminationViolationRequirement {
	return model.TerminationViolationRequirementValues()
}

type (
	FileContent          = model.FileContent
	Deadline             = model.Deadline
	EffectiveRestriction = model.EffectiveRestriction
	RestrictionKind      = model.RestrictionKind
)

const (
	RestrictionSuspended  = model.RestrictionSuspended
	RestrictionTerminated = model.RestrictionTerminated
)

type TerminationTarget = model.TerminationTarget
