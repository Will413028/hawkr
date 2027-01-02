package model

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type PaymentAccountStatus string

const (
	PaymentNotCreated PaymentAccountStatus = "NOT_CREATED"

	PaymentUnderReview PaymentAccountStatus = "UNDER_REVIEW"

	PaymentActionRequired PaymentAccountStatus = "ACTION_REQUIRED"

	PaymentEnabled PaymentAccountStatus = "ENABLED"

	PaymentDisabled PaymentAccountStatus = "DISABLED"
)

func PaymentAccountStatusValues() []PaymentAccountStatus {
	return []PaymentAccountStatus{PaymentNotCreated, PaymentUnderReview, PaymentActionRequired, PaymentEnabled, PaymentDisabled}
}

type RequirementCollection string

const (
	CollectionProvider RequirementCollection = "PROVIDER"

	CollectionPlatform RequirementCollection = "PLATFORM"
)

func RequirementCollectionValues() []RequirementCollection {
	return []RequirementCollection{CollectionProvider, CollectionPlatform}
}

type EmbeddedRuntime string

const (
	RuntimeStripeConnectJS EmbeddedRuntime = "STRIPE_CONNECT_JS"
)

func EmbeddedRuntimeValues() []EmbeddedRuntime { return []EmbeddedRuntime{RuntimeStripeConnectJS} }

type PaymentAccount struct {
	StoreID  ids.StoreID
	Provider string

	ExternalAccountID     *string
	RequirementCollection RequirementCollection
	Status                PaymentAccountStatus
	TransfersActive       bool
	PayoutsActive         bool

	Requirements json.RawMessage

	StatusReason *string
	FetchedAt    *time.Time

	RequirementsDeadline *time.Time
	FirstActivatedAt     *time.Time

	CreateFailedAt *time.Time

	PurgeBlockedAt     *time.Time
	PurgeBlockedReason *string

	PurgePendingAt *time.Time

	CreateUnresolved bool

	PurgeReplayPending bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type OnboardingSession interface {
	onboardingSession()
}

type HostedSession struct {
	URL string
}

type StripeEmbeddedSession struct {
	ClientSecret   string
	PublishableKey string
}

func (HostedSession) onboardingSession()         {}
func (StripeEmbeddedSession) onboardingSession() {}

type PayoutAccountChanged struct {
	OccurredAt           time.Time
	StoreID              ids.StoreID
	Provider             string
	TransfersActive      bool
	BankFingerprints     []string
	FirstActivation      bool
	RequirementsDeadline *time.Time
}

type DeadlineTier string

const (
	DeadlineSevenDays DeadlineTier = "SEVEN_DAYS"
	DeadlineOneDay    DeadlineTier = "ONE_DAY"
)

type PayoutDeadlineApproaching struct {
	OccurredAt time.Time
	StoreID    ids.StoreID
	Deadline   time.Time
	Tier       DeadlineTier
}

func NonNil[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids are required")
		}
	}
	return nil
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive")
		}
	}
	return nil
}

func (HostedSession) LogValue() slog.Value { return slog.StringValue("***") }

func (StripeEmbeddedSession) LogValue() slog.Value { return slog.StringValue("***") }
