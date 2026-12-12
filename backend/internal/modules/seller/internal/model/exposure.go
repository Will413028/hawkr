package model

import (
	"slices"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const MaxBatchSize = 100

func BatchIDs(ids []int64) error {
	if len(ids) > MaxBatchSize {
		return apperr.InvalidInput("批次最多接受 %d 個 ID", MaxBatchSize)
	}
	return Positive(ids...)
}

type ExposableStore struct {
	StoreID     int64
	PublishedAt time.Time
}

type Requirement string

const (
	RequirementActive Requirement = "STORE_ACTIVE"

	RequirementNotSuspended Requirement = "NOT_SUSPENDED"

	RequirementOnboardingComplete Requirement = "ONBOARDING_COMPLETE"

	RequirementStoreName Requirement = "STORE_NAME"

	RequirementLogo Requirement = "LOGO"

	RequirementTownCode Requirement = "TOWN_CODE"

	RequirementNotPendingDeletion Requirement = "NOT_PENDING_DELETION"
)

func Requirements() []Requirement {
	return []Requirement{
		RequirementActive, RequirementNotSuspended, RequirementOnboardingComplete, RequirementStoreName, RequirementLogo, RequirementTownCode,
		RequirementNotPendingDeletion,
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
	return apperr.FailedPrecondition("requirements for this operation are not met").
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
	case RequirementNotPendingDeletion:
		return c.NotPendingDeletion
	case RequirementOnboardingComplete:
		return c.OnboardingComplete()
	case RequirementStoreName:
		return c.StoreName
	case RequirementLogo:
		return c.Logo
	case RequirementTownCode:
		return c.TownCode
	case RequirementNotSuspended:
	}
	return false
}

type StoreExposure struct {
	Store     Store
	Exposable bool

	HasPublicCard bool
}

type StoreFacts struct {
	StoreID         int64
	Exists          bool
	Closed          bool
	FirstExposed    bool
	Suspended       bool
	PendingDeletion bool
}

func HasPublicCard(firstExposedAt *time.Time, exposable bool) bool {
	return firstExposedAt != nil || exposable
}

type PublicStore struct {
	Store
	UpdateTime time.Time
}

func PublicStoreUpdateTime(updatedAt time.Time, firstExposedAt, announcedAt *time.Time) time.Time {
	latest := updatedAt
	for _, t := range []*time.Time{firstExposedAt, announcedAt} {
		if t != nil && t.After(latest) {
			latest = *t
		}
	}
	return latest
}

type PublicStoreCursor struct {
	StoreID int64
}

func (c PublicStoreCursor) Valid() bool { return c.StoreID > 0 }

type ListPublicStoresInput struct {
	PageSize int32
	After    *PublicStoreCursor
}

type PublicStorePage struct {
	Items []PublicStore
	Next  *PublicStoreCursor
}
