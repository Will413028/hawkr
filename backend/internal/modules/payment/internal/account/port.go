package account

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Capabilities struct {
	RequirementCollection model.RequirementCollection

	EmbeddedRuntimes []model.EmbeddedRuntime
}

type CapabilityState string

const (
	CapabilityActive CapabilityState = "active"

	CapabilityPending CapabilityState = "pending"

	CapabilityRestricted CapabilityState = "restricted"

	CapabilityRejected CapabilityState = "rejected"

	CapabilityUnsupported CapabilityState = "unsupported"

	CapabilityUnknown CapabilityState = "unknown"
)

func (s CapabilityState) Valid() bool {
	switch s {
	case CapabilityActive, CapabilityPending, CapabilityRestricted, CapabilityRejected, CapabilityUnsupported:
		return true
	case CapabilityUnknown:
		return false
	}
	return false
}

type Resolution string

const (
	ResolutionSellerAction Resolution = "seller_action"

	ResolutionPlatformAction Resolution = "platform_action"

	ResolutionNone Resolution = "none"

	ResolutionUnknown Resolution = "unknown"
)

type StatusDetail struct {
	Resolution Resolution

	Reason string
}

type Snapshot struct {
	Transfers     CapabilityState
	Details       []StatusDetail
	PayoutsActive bool
	Requirements  json.RawMessage

	RequirementsDeadline *time.Time
	BankFingerprints     []string

	Closed bool
}

const ReasonClosed = "closed"

type AcquireInput struct {
	StoreID        ids.StoreID
	IdempotencyKey string
}

type ConfigureInput struct {
	ExternalID   string
	ContactEmail string
	Collection   model.RequirementCollection
}

type SessionInput struct {
	ExternalAccountID string
	Kind              SessionKind
	ReturnURL         string
	RefreshURL        string
}

type Event struct {
	ID                string
	ExternalAccountID string
}

type Provider interface {
	Name() string
	Capabilities() Capabilities

	AcquireAccount(ctx context.Context, in AcquireInput) (externalID string, err error)

	ConfigureAccount(ctx context.Context, in ConfigureInput) error

	CreateOnboardingSession(ctx context.Context, in SessionInput) (model.OnboardingSession, error)

	CreatePayoutViewSession(ctx context.Context, externalID string, collection model.RequirementCollection) (model.StripeEmbeddedSession, error)

	FetchAccount(ctx context.Context, externalID string) (Snapshot, error)

	CloseAccount(ctx context.Context, externalID string) error

	ParseEvent(header http.Header, body []byte) (Event, error)
}

var (
	ErrPermanent = errors.New("payment: permanent failure")

	ErrInvalidEvent = errors.New("payment: invalid event")

	ErrIgnoredEvent = errors.New("payment: ignored event")
)

const maxReasonLen = 200

type StatusNote string

const (
	NoteNone StatusNote = ""

	NoteUnknownResolution StatusNote = "unknown_resolution"

	NoteRestrictedWithoutDetail StatusNote = "restricted_without_detail"

	NoteUnknownState StatusNote = "unknown_state"
)

func StatusOf(s Snapshot) (model.PaymentAccountStatus, string, StatusNote) {
	if s.Closed {
		return model.PaymentDisabled, ReasonClosed, NoteNone
	}
	state := s.Transfers
	if !state.Valid() {
		state = CapabilityUnknown
	}
	sellerDetail, sellerCanAct := firstDetail(s.Details, ResolutionSellerAction)
	note := NoteNone
	switch state {
	case CapabilityActive:
		return model.PaymentEnabled, "", NoteNone
	case CapabilityRejected, CapabilityUnsupported:
		return model.PaymentDisabled, clipReason(cmp.Or(firstReason(s.Details), string(state))), NoteNone
	case CapabilityPending:
		if sellerCanAct {
			return model.PaymentActionRequired, clipReason(sellerDetail.Reason), NoteNone
		}
		if _, ok := firstDetail(s.Details, ResolutionUnknown); ok {
			note = NoteUnknownResolution
		}
	case CapabilityRestricted:
		if sellerCanAct {
			return model.PaymentActionRequired, clipReason(sellerDetail.Reason), NoteNone
		}
		if d, ok := firstDetail(s.Details, ResolutionPlatformAction, ResolutionNone); ok {
			return model.PaymentDisabled, clipReason(d.Reason), NoteNone
		}
		note = NoteRestrictedWithoutDetail
	case CapabilityUnknown:
		if sellerCanAct {
			return model.PaymentActionRequired, clipReason(sellerDetail.Reason), NoteNone
		}
		note = NoteUnknownState
	}
	return model.PaymentUnderReview, clipReason(firstReason(s.Details)), note
}

func firstDetail(details []StatusDetail, want ...Resolution) (StatusDetail, bool) {
	for _, d := range details {
		if slices.Contains(want, d.Resolution) {
			return d, true
		}
	}
	return StatusDetail{}, false
}

func firstReason(details []StatusDetail) string {
	for _, d := range details {
		if d.Reason != "" {
			return d.Reason
		}
	}
	return ""
}

func clipReason(r string) string {
	if utf8.RuneCountInString(r) <= maxReasonLen {
		return r
	}
	return string([]rune(r)[:maxReasonLen])
}
