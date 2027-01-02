package model

import (
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Basis string

type TerminationGround string

const (
	GroundNotice TerminationGround = "NOTICE"

	GroundMaterialBreach TerminationGround = "MATERIAL_BREACH"

	GroundCeasedBusiness TerminationGround = "CEASED_BUSINESS"

	GroundDissolution TerminationGround = "DISSOLUTION"

	GroundBankruptcy TerminationGround = "BANKRUPTCY"

	GroundLicenseRevoked TerminationGround = "LICENSE_REVOKED"

	GroundFoodSafetyIncident TerminationGround = "FOOD_SAFETY_INCIDENT"

	GroundFraud TerminationGround = "FRAUD"

	GroundPlatformSecurity TerminationGround = "PLATFORM_SECURITY"

	GroundOtherSerious TerminationGround = "OTHER_SERIOUS"

	GroundLinkedAccount TerminationGround = "LINKED_ACCOUNT"
)

func (g TerminationGround) ContractOnly() bool { return g == GroundNotice || g == GroundLinkedAccount }

type TerminationViolationRequirement string

const (
	ViolationForbidden TerminationViolationRequirement = "FORBIDDEN"

	ViolationRequired TerminationViolationRequirement = "REQUIRED"

	ViolationOptional TerminationViolationRequirement = "OPTIONAL"
)

func TerminationViolationRequirementValues() []TerminationViolationRequirement {
	return []TerminationViolationRequirement{ViolationRequired, ViolationOptional, ViolationForbidden}
}

func (g TerminationGround) CitedFindingMinAge() time.Duration {
	if g.ViolationRequirement() == ViolationRequired {
		return MaterialBreachCure
	}
	return 0
}

func (g TerminationGround) ViolationRequirement() TerminationViolationRequirement {
	switch {
	case g.ContractOnly():
		return ViolationForbidden
	case g == GroundMaterialBreach:
		return ViolationRequired
	default:
		return ViolationOptional
	}
}

const (
	MaterialBreachCure = 7 * 24 * time.Hour

	StoreRetireAfter = 720 * time.Hour
)

const (
	StoreRetireAfterHours = int32(StoreRetireAfter / time.Hour)
)

type RiskGround string

const (
	RiskTransaction RiskGround = "TRANSACTION"

	RiskFoodSafety RiskGround = "FOOD_SAFETY"

	RiskFraud RiskGround = "FRAUD"

	RiskPersonalData RiskGround = "PERSONAL_DATA"

	RiskInfringement RiskGround = "INFRINGEMENT"

	RiskSecurity RiskGround = "SECURITY"

	RiskFulfillment RiskGround = "FULFILLMENT"

	RiskExternalOrder RiskGround = "EXTERNAL_ORDER"
)

func RiskGroundValues() []RiskGround {
	return []RiskGround{
		RiskTransaction, RiskFoodSafety, RiskFraud, RiskPersonalData, RiskInfringement, RiskSecurity, RiskFulfillment, RiskExternalOrder,
	}
}

type EffectiveRestriction struct {
	SourceID          uuid.UUID
	Kind              RestrictionKind
	TerminationGround *TerminationGround
	Basis             Basis
	RiskGround        *RiskGround
}

type RestrictionKind string

const (
	RestrictionSuspended RestrictionKind = "SUSPENDED"

	RestrictionTerminated RestrictionKind = "TERMINATED"
)

func RestrictionKindValues() []RestrictionKind {
	return []RestrictionKind{RestrictionSuspended, RestrictionTerminated}
}

type RestrictionSource string

const RestrictionFromMeasure RestrictionSource = "MEASURE"

func RestrictionSourceValues() []RestrictionSource {
	return []RestrictionSource{RestrictionFromMeasure}
}

type LinkedIdentity string

const (
	LinkedUBN LinkedIdentity = "UBN"

	LinkedBankAccount LinkedIdentity = "BANK_ACCOUNT"
)

func (i LinkedIdentity) CountsAsGround() bool { return i != LinkedBankAccount }

type LinkedHit struct {
	AccountID ids.AccountID
	Identity  LinkedIdentity
}

type TerminationTarget struct {
	Closed, LatestOfAccount bool
}

func (t TerminationTarget) AllowsMeasure() bool { return !t.Closed }

type TerminationBlock string

const (
	TerminationBlockStoreClosed TerminationBlock = "STORE_CLOSED"

	TerminationBlockStoreSuperseded TerminationBlock = "STORE_SUPERSEDED"
)

func (t TerminationTarget) BlockFor(g TerminationGround) TerminationBlock {
	switch {
	case !t.Closed:
		return ""
	case g == GroundNotice:
		return TerminationBlockStoreClosed
	case !t.LatestOfAccount:
		return TerminationBlockStoreSuperseded
	}
	return ""
}
