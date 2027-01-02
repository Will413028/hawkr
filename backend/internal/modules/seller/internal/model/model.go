package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Status string

const (
	Active Status = "ACTIVE"

	Closing Status = "CLOSING"

	Closed Status = "CLOSED"
)

func StatusValues() []Status { return []Status{Active, Closing, Closed} }

type Profile struct {
	StoreName                                string
	Description, ContactPhone                *string
	ContactName, ContactMobile, SupportEmail *string
	Address                                  *postaladdr.Address
	Prize, WebsiteURL                        *string
	OnboardingCompleted                      bool
}

type Sanctions struct {
	Restrictions []EffectiveRestriction
}

func NoSanctions() *Sanctions { return &Sanctions{Restrictions: []EffectiveRestriction{}} }

func SanctionedBy(measures ...EffectiveRestriction) *Sanctions {
	return &Sanctions{Restrictions: append([]EffectiveRestriction{}, measures...)}
}

func (s *Sanctions) Suspended() bool { return s == nil || len(s.Restrictions) > 0 }

func (s *Sanctions) Terminated() bool {
	if s == nil {
		return false
	}
	for _, m := range s.Restrictions {
		if m.Kind == RestrictionTerminated {
			return true
		}
	}
	return false
}

type OpeningState struct {
	HasStore         bool
	AccountActive    bool
	AccountSuspended bool
	BuyerRestricted  bool
	Sanctions        *Sanctions
}

type OpeningBlocker string

const (
	OpeningTerminated OpeningBlocker = "TERMINATED"

	OpeningSuspended OpeningBlocker = "SUSPENDED"

	OpeningAccountDeleting OpeningBlocker = "ACCOUNT_DELETING"

	OpeningBuyerRestricted OpeningBlocker = "BUYER_RESTRICTED"

	OpeningStoreExists OpeningBlocker = "STORE_EXISTS"
)

func OpeningBlockerValues() []OpeningBlocker {
	return []OpeningBlocker{OpeningTerminated, OpeningSuspended, OpeningAccountDeleting, OpeningBuyerRestricted, OpeningStoreExists}
}

func OpeningBlockers(st OpeningState) []OpeningBlocker {
	var out []OpeningBlocker
	if st.Sanctions.Terminated() {
		out = append(out, OpeningTerminated)
	}
	if st.AccountSuspended || st.Sanctions == nil || slices.ContainsFunc(st.Sanctions.Restrictions, func(m EffectiveRestriction) bool { return m.Kind != RestrictionTerminated }) {
		out = append(out, OpeningSuspended)
	}
	if !st.AccountActive {
		out = append(out, OpeningAccountDeleting)
	}
	if st.BuyerRestricted && !st.HasStore {
		out = append(out, OpeningBuyerRestricted)
	}
	if st.HasStore {
		out = append(out, OpeningStoreExists)
	}
	return out
}

func (b OpeningBlocker) Text(l uitext.Locale) uitext.Message {
	switch b {
	case OpeningTerminated:
		return text.OpeningUnavailableTerminated(l)
	case OpeningSuspended:
		return text.OpeningUnavailableSuspended(l)
	case OpeningAccountDeleting:
		return text.OpeningUnavailableAccountDeleting(l)
	case OpeningBuyerRestricted:
		return text.OpeningUnavailableBuyerRestricted(l)
	case OpeningStoreExists:
		return text.OpeningUnavailableStoreExists(l)
	}
	return uitext.Message{}
}

func (b OpeningBlocker) Err(l uitext.Locale) error {
	switch b {
	case OpeningTerminated:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "account has an effective termination").WithReason(apperr.ReasonStoreOpeningTerminated)
	case OpeningSuspended:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "account is suspended").WithReason(apperr.ReasonStoreOpeningSuspended)
	case OpeningAccountDeleting:
		return apperr.ForUser(apperr.KindFailedPrecondition, b.Text(l))
	case OpeningBuyerRestricted:
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "the buyer identity is restricted and cannot open a store").WithReason(apperr.ReasonBuyerRestricted)
	case OpeningStoreExists:
		return apperr.ForUser(apperr.KindAlreadyExists, b.Text(l))
	default:
		return fmt.Errorf("seller：不認得的開店原因 %q", string(b))
	}
}

func OpeningUnavailabilities(l uitext.Locale, blockers []OpeningBlocker) []OpeningUnavailability {
	var out []OpeningUnavailability
	for _, b := range blockers {
		out = append(out, OpeningUnavailability{Blocker: b, Message: b.Text(l)})
	}
	return out
}

type StoreOpening struct {
	CanApply    bool
	Unavailable []OpeningUnavailability
}

func OpeningBlock(l uitext.Locale, st OpeningState) error {
	if blockers := OpeningBlockers(st); len(blockers) > 0 {
		return blockers[0].Err(l)
	}
	return nil
}

func (s *Sanctions) IDs() []ids.MeasureID {
	if s == nil {
		return []ids.MeasureID{}
	}
	ids := make([]ids.MeasureID, len(s.Restrictions))
	for i, m := range s.Restrictions {
		ids[i] = m.SourceID
	}
	return ids
}

type Conditions struct {
	Derived    bool
	Active     bool
	NotClosing bool

	KYCApproved     bool
	TransfersActive bool
	StoreName       bool
	Logo            bool
	Address         bool
}

func (c Conditions) OnboardingComplete() bool { return c.KYCApproved && c.TransfersActive }

type Store struct {
	Profile
	StoreID              ids.StoreID
	StoreCode            int64
	AccountID            ids.AccountID
	Version              int64
	Currency             string
	Status               Status
	Sanctions            *Sanctions
	Conditions           Conditions
	LogoKey, CoverKey    *string
	CreatedAt, UpdatedAt time.Time

	Closure        *Closure
	ClosingReasons []ClosingReason
}

func (s Store) Suspended() bool { return s.Sanctions.Suspended() }

func (s Store) EffectiveRestrictions() []EffectiveRestriction {
	if s.Sanctions == nil {
		return nil
	}
	return s.Sanctions.Restrictions
}

type ClosedBy string

const (
	ClosedByOwner ClosedBy = "ACCOUNT_OWNER"

	ClosedByTermination ClosedBy = "TERMINATION"

	ClosedByDeletion ClosedBy = "ACCOUNT_DELETION"
)

func ClosedByValues() []ClosedBy {
	return []ClosedBy{ClosedByOwner, ClosedByTermination, ClosedByDeletion}
}

type StoreCursor struct {
	CreatedAt time.Time
	StoreID   ids.StoreID
}

func (c StoreCursor) Valid() bool { return !c.StoreID.IsZero() && !c.CreatedAt.IsZero() }

type StoreListInput struct {
	Statuses []Status
	Query    string

	KYCStatus *KYCStatus

	KYCAwaitingReview bool

	AccountID *ids.AccountID

	Suspended *bool
	PageSize  int32
	After     *StoreCursor
}

type StoreListItem struct {
	Store     Store
	KYCStatus *KYCStatus
}

type StorePage struct {
	Items []StoreListItem
	Next  *StoreCursor
}

type StoreStats struct {
	Total, KYCAwaitingReview, KYCApproved, KYCRejected, NewThisMonth int32
}

type ApplyInput struct {
	AccountID                                   ids.AccountID
	StoreName, Description, ContactPhone, Prize string

	Address *postaladdr.Address

	AcceptedAgreements  []AgreementAcceptance
	ClientIP, UserAgent string
}

type UpdateProfileInput struct {
	StoreID                   ids.StoreID
	ExpectedVersion           int64
	StoreName                 *string
	Description, ContactPhone *string

	ContactName, ContactMobile, SupportEmail *string
	Address                                  *postaladdr.Address
	Prize, WebsiteURL                        *string

	LogoToken, CoverToken string
	UploaderID            ids.AccountID
}

type StoreProfileWritten struct {
	OccurredAt    time.Time
	EventID       uuid.UUID
	StoreID       ids.StoreID
	Version       int64
	StoreName     string
	ChangedFields []string
	Actor         *delegatedactor.Actor
}

type StoreProfileUpdated struct{ StoreProfileWritten }

type StoreProfileUpdateRepeated struct{ StoreProfileWritten }

const StoreOpenedShippingSubscriber = "shipping.store_opened"

const (
	StoreOpenedMeasureSubscriber  = "moderation.measure_store_opened"
	StoreClosedMeasureSubscriber  = "moderation.measure_store_closed"
	StoreRetiredMeasureSubscriber = "moderation.measure_store_retired"
)

type StoreOpened struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
}

type StoreSuspended struct {
	OccurredAt   time.Time
	EventID      uuid.UUID
	StoreID      ids.StoreID
	AccountID    ids.AccountID
	SuspensionID uuid.UUID
}

type StoreUnsuspended struct {
	OccurredAt   time.Time
	EventID      uuid.UUID
	StoreID      ids.StoreID
	AccountID    ids.AccountID
	SuspensionID uuid.UUID
}

type StoreClosing struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
	Reason     ClosedBy
}

type StoreClosingReasonAdded struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Reason     ClosedBy
}

type StoreResumed struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
}

type StoreClosed struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
}

type StoreReopened struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
}

type StoreRetired struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	StoreID    ids.StoreID
	StoreCode  int64
	AccountID  ids.AccountID
}

func Error(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
	}
	return err
}

type StoreAccount struct {
	StoreID   ids.StoreID
	AccountID ids.AccountID
}

const MaxLiveStoresPage = 1000

func NonNil[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID is required")
		}
	}
	return nil
}

func Positive[I comparable](ids ...I) error {
	var zero I
	for _, id := range ids {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ID must be positive")
		}
	}
	return nil
}
