package model

import (
	"slices"
	"strings"
	"time"

	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const MaxBatchSize = 100

func BatchIDs[I comparable](ids []I) error {
	if len(ids) > MaxBatchSize {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("a batch accepts at most %d ids", MaxBatchSize))
	}
	return Positive(ids...)
}

type ExposableStore struct {
	StoreID     ids.StoreID
	PublishedAt time.Time
}

type Requirement string

const (
	RequirementActive Requirement = "STORE_ACTIVE"

	RequirementNotSuspended Requirement = "NOT_SUSPENDED"

	RequirementOnboardingComplete Requirement = "ONBOARDING_COMPLETE"

	RequirementStoreName Requirement = "STORE_NAME"

	RequirementLogo Requirement = "LOGO"

	RequirementAddress Requirement = "ADDRESS"

	RequirementNotClosing Requirement = "NOT_CLOSING"
)

func Requirements() []Requirement {
	return []Requirement{
		RequirementActive, RequirementNotSuspended, RequirementOnboardingComplete, RequirementStoreName, RequirementLogo, RequirementAddress,
		RequirementNotClosing,
	}
}

const MissingRequirementsMetadataKey = "missingRequirements"

func NewRequirementMissing(missing []Requirement) *apperr.Error {
	all := Requirements()
	sorted := slices.Clone(missing)
	slices.SortFunc(sorted, func(a, b Requirement) int { return slices.Index(all, a) - slices.Index(all, b) })
	labels := make([]string, len(sorted))
	for i, r := range sorted {
		labels[i] = string(r)
	}
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "requirements for this operation are not met").
		WithReason(apperr.ReasonSellerRequirementMissing).WithMetadata(MissingRequirementsMetadataKey, strings.Join(labels, ","))
}

func MissingExposure(s Store) []Requirement {
	var missing []Requirement
	for _, r := range Requirements() {
		if !met(r, s) {
			missing = append(missing, r)
		}
	}
	return missing
}

func met(r Requirement, s Store) bool {
	if r == RequirementNotSuspended {
		return !s.Suspended()
	}
	c := s.Conditions
	if !c.Derived {
		return false
	}
	switch r {
	case RequirementActive:
		return c.Active
	case RequirementNotClosing:
		return c.NotClosing
	case RequirementOnboardingComplete:
		return c.OnboardingComplete()
	case RequirementStoreName:
		return c.StoreName
	case RequirementLogo:
		return c.Logo
	case RequirementAddress:
		return c.Address
	case RequirementNotSuspended:
	}
	return false
}

type StoreFacts struct {
	StoreID      ids.StoreID
	Currency     string
	Exists       bool
	Closed       bool
	FirstExposed bool
	Suspended    bool
	Closing      bool
}

func HasPublicCard(firstExposedAt *time.Time, exposable bool) bool {
	return firstExposedAt != nil || exposable
}

type PublicStore struct {
	Store
	UpdateTime time.Time
}

func PublicStoreUpdateTime(createdAt time.Time, publicUpdatedAt *time.Time) time.Time {
	if publicUpdatedAt != nil {
		return *publicUpdatedAt
	}
	return createdAt
}

type PublicStoreCursor struct {
	CreatedAt time.Time
	StoreID   ids.StoreID
}

func (c PublicStoreCursor) Valid() bool { return !c.StoreID.IsZero() && !c.CreatedAt.IsZero() }

type ListPublicStoresInput struct {
	PageSize int32
	After    *PublicStoreCursor
}

type PublicStorePage struct {
	Items []PublicStore
	Next  *PublicStoreCursor
}
