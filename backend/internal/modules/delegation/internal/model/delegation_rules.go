package model

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DelegationTTL = 1800 * time.Second

	DelegationIdleTimeout = 900 * time.Second

	DelegationAuditRetentionDays = 730
	AuditPurgeBatch              = 500
	delegationDefaultPageSize    = 20
	delegationMaxPageSize        = 50
)

const DelegationMaxBatch = 50

type Capability string

const (
	CapabilityStorefrontRead  Capability = "STOREFRONT_READ"
	CapabilityStorefrontWrite Capability = "STOREFRONT_WRITE"
	CapabilityProductsRead    Capability = "PRODUCTS_READ"
	CapabilityProductsWrite   Capability = "PRODUCTS_WRITE"
	CapabilityProductsPublish Capability = "PRODUCTS_PUBLISH"
	CapabilityProductsDelete  Capability = "PRODUCTS_DELETE"
	CapabilityPostsRead       Capability = "POSTS_READ"
	CapabilityPostsWrite      Capability = "POSTS_WRITE"
	CapabilityPostsPublish    Capability = "POSTS_PUBLISH"
	CapabilityPostsDelete     Capability = "POSTS_DELETE"
	CapabilityOrdersRead      Capability = "ORDERS_READ"
	CapabilityOrdersFulfill   Capability = "ORDERS_FULFILL"
	CapabilityOrdersRefund    Capability = "ORDERS_REFUND"

	CapabilityMediaUpload Capability = "MEDIA_UPLOAD"
)

func Capabilities() []Capability {
	return []Capability{
		CapabilityStorefrontRead, CapabilityStorefrontWrite,
		CapabilityProductsRead, CapabilityProductsWrite, CapabilityProductsPublish, CapabilityProductsDelete,
		CapabilityPostsRead, CapabilityPostsWrite, CapabilityPostsPublish, CapabilityPostsDelete,
		CapabilityOrdersRead, CapabilityOrdersFulfill, CapabilityOrdersRefund, CapabilityMediaUpload,
	}
}

func DefaultCapabilities() []Capability {
	optIn := []Capability{CapabilityProductsDelete, CapabilityPostsDelete, CapabilityOrdersFulfill, CapabilityOrdersRefund}
	return slices.DeleteFunc(Capabilities(), func(c Capability) bool { return slices.Contains(optIn, c) })
}

func IntersectCapabilities(held, granted []Capability) []Capability {
	out := make([]Capability, 0, len(held))
	for _, c := range held {
		if slices.Contains(granted, c) {
			out = append(out, c)
		}
	}
	return out
}

func (c Capability) Valid() bool { return slices.Contains(Capabilities(), c) }

var capabilityRisks = map[Capability]RiskLevel{
	CapabilityStorefrontRead:  RiskLow,
	CapabilityStorefrontWrite: RiskMedium,
	CapabilityProductsRead:    RiskLow,
	CapabilityProductsWrite:   RiskMedium,
	CapabilityProductsPublish: RiskMedium,
	CapabilityProductsDelete:  RiskHigh,
	CapabilityPostsRead:       RiskLow,
	CapabilityPostsWrite:      RiskMedium,
	CapabilityPostsPublish:    RiskMedium,
	CapabilityPostsDelete:     RiskHigh,
	CapabilityOrdersRead:      RiskMedium,
	CapabilityOrdersFulfill:   RiskHigh,
	CapabilityOrdersRefund:    RiskHigh,
	CapabilityMediaUpload:     RiskLow,
}

var capabilityDependencies = map[Capability][]Capability{
	CapabilityStorefrontWrite: {CapabilityStorefrontRead},
	CapabilityProductsWrite:   {CapabilityProductsRead},
	CapabilityProductsPublish: {CapabilityProductsRead, CapabilityProductsWrite},
	CapabilityPostsWrite:      {CapabilityPostsRead},
	CapabilityPostsPublish:    {CapabilityPostsRead, CapabilityPostsWrite},
	CapabilityPostsDelete:     {CapabilityPostsRead},
	CapabilityOrdersFulfill:   {CapabilityOrdersRead},
	CapabilityOrdersRefund:    {CapabilityOrdersRead},
}

func (c Capability) RiskLevel() RiskLevel {
	if r, ok := capabilityRisks[c]; ok {
		return r
	}
	return RiskHigh
}

func (c Capability) DependsOn() []Capability { return slices.Clone(capabilityDependencies[c]) }

func MissingCapabilityDependencies(caps []Capability) []Capability {
	have := make(map[Capability]bool, len(caps))
	for _, c := range caps {
		have[c] = true
	}
	var missing []Capability
	for _, c := range caps {
		for _, d := range capabilityDependencies[c] {
			if !have[d] && !slices.Contains(missing, d) {
				missing = append(missing, d)
			}
		}
	}
	slices.Sort(missing)
	return missing
}

type DelegationReason string

const (
	ReasonSellerRequest       DelegationReason = "SELLER_REQUEST"
	ReasonPlatformMaintenance DelegationReason = "PLATFORM_MAINTENANCE"
	ReasonContentGovernance   DelegationReason = "CONTENT_GOVERNANCE"
)

type DelegationReasonOption struct {
	Code  DelegationReason
	Label string
}

var delegationReasons = []DelegationReasonOption{
	{Code: ReasonSellerRequest, Label: "賣家請求（管理員記錄）"},
	{Code: ReasonPlatformMaintenance, Label: "平台維護"},
	{Code: ReasonContentGovernance, Label: "內容治理"},
}

func DelegationReasonOptions() []DelegationReasonOption { return slices.Clone(delegationReasons) }

func (r DelegationReason) option() (DelegationReasonOption, bool) {
	i := slices.IndexFunc(delegationReasons, func(o DelegationReasonOption) bool { return o.Code == r })
	if i < 0 {
		return DelegationReasonOption{}, false
	}
	return delegationReasons[i], true
}

func (r DelegationReason) Label() string {
	o, _ := r.option()
	return o.Label
}

type DelegationStatus string

const (
	DelegationActive  DelegationStatus = "ACTIVE"
	DelegationExpired DelegationStatus = "EXPIRED"
	DelegationRevoked DelegationStatus = "REVOKED"
)

const (
	RevokeReasonAuthorizationRevoked = "authorization_revoked"

	RevokeReasonAdminRoleRevoked = "admin_role_revoked"
)

type DelegationDenial int

const (
	_ DelegationDenial = iota

	DenialInvalidCommand

	DenialAdminRequired

	DenialCapabilityDenied

	DenialAuthorizationRevoked

	DenialStoreNotDelegable

	DenialActorBusy

	DenialStoreBusy

	DenialSessionExpired

	DenialSessionRevoked

	DenialStoreNotOperable

	DenialSessionNotFound

	DenialAuthorizationAlreadyActive

	DenialAuthorizationNotFound

	DenialAdminNotAllowlisted

	DenialStoreClosed
)

func (d DelegationDenial) kind() apperr.Kind {
	switch d {
	case DenialInvalidCommand:
		return apperr.KindInvalidInput
	case DenialAdminRequired:
		return apperr.KindUnauthenticated
	case DenialCapabilityDenied, DenialAdminNotAllowlisted:
		return apperr.KindPermissionDenied
	case DenialSessionNotFound, DenialAuthorizationNotFound:
		return apperr.KindNotFound
	case DenialAuthorizationAlreadyActive:
		return apperr.KindAlreadyExists
	case DenialAuthorizationRevoked, DenialStoreNotDelegable, DenialStoreClosed,
		DenialActorBusy, DenialStoreBusy, DenialSessionExpired, DenialSessionRevoked,
		DenialStoreNotOperable:
		return apperr.KindFailedPrecondition
	default:
		return apperr.KindFailedPrecondition
	}
}

type DelegationError struct {
	Denial DelegationDenial
	err    *apperr.Error
}

func (e *DelegationError) Error() string { return e.err.Error() }
func (e *DelegationError) Unwrap() error { return e.err }

func DelegationDenialOf(err error) (*DelegationError, bool) {
	var e *DelegationError
	ok := errors.As(err, &e)
	return e, ok
}

func SessionNotFound(ctx context.Context) error {
	return Deny(DenialSessionNotFound, text.DelegationSessionNotFound(uitext.LocaleFrom(ctx)))
}

func Deny(d DelegationDenial, m uitext.Message) error {
	return &DelegationError{Denial: d, err: apperr.ForUser(d.kind(), m)}
}

func DenyDeveloper(d DelegationDenial, message string) error {
	return &DelegationError{Denial: d, err: apperr.DeveloperOnly(d.kind(), message)}
}

func DeniedLabel(d DelegationDenial) uitext.Message {
	switch d {
	case DenialStoreNotDelegable:
		return text.DelegationAdminDeniedStore()
	case DenialAdminNotAllowlisted:
		return text.DelegationAdminDeniedPermission()
	case DenialAuthorizationNotFound:
		return text.DelegationAdminAuthorizationNotEnabled()
	case DenialAuthorizationRevoked:
		return text.DelegationAdminAuthorizationLapsed()
	case DenialActorBusy:
		return text.DelegationAdminSessionActorBusy()
	case DenialStoreBusy:
		return text.DelegationAdminSessionStoreBusy()
	case DenialInvalidCommand, DenialAdminRequired, DenialCapabilityDenied,
		DenialSessionExpired, DenialSessionRevoked,
		DenialSessionNotFound, DenialAuthorizationAlreadyActive,
		DenialStoreNotOperable, DenialStoreClosed:
		return text.DelegationAdminDeniedUnavailable()
	default:
		return text.DelegationAdminDeniedUnavailable()
	}
}

type StoreState struct {
	Found bool

	StoreID         ids.StoreID
	SellerAccountID ids.AccountID
	Name            string

	Operable bool

	Closed bool

	UnavailableText uitext.Message
}

type PageKey[I any] struct {
	CreatedAt time.Time
	ID        I
}

type DelegationPaging[I any] struct {
	PageSize int32
	After    *PageKey[I]
}

func (p DelegationPaging[I]) Limit() int32 { return p.PageSize + 1 }

func AfterTime[I any](k *PageKey[I]) *time.Time {
	if k == nil {
		return nil
	}
	return &k.CreatedAt
}

func AfterUUID[I interface{ UUID() uuid.UUID }](k *PageKey[I]) *uuid.UUID {
	if k == nil {
		return nil
	}
	id := k.ID.UUID()
	return &id
}

func TrimPage[T, I any](rows []T, p DelegationPaging[I], key func(T) PageKey[I]) ([]T, *PageKey[I]) {
	if int32(len(rows)) <= p.PageSize { //nolint:gosec // page size is at most 50
		return rows, nil
	}
	rows = rows[:p.PageSize]
	k := key(rows[len(rows)-1])
	return rows, &k
}

func (p DelegationPaging[I]) Normalize() (DelegationPaging[I], error) {
	if p.PageSize == 0 {
		p.PageSize = delegationDefaultPageSize
	}
	if p.PageSize < 1 || p.PageSize > delegationMaxPageSize {
		return p, DenyDeveloper(DenialInvalidCommand, "page size is out of range")
	}
	return p, nil
}

func ValidateCaseReference(ref string) error {
	if problem := auditreason.CaseReferenceProblem(ref); problem != "" {
		return Deny(DenialInvalidCommand, text.DelegationAdminCaseReferenceInvalid(text.DelegationAdminCaseReferenceInvalidArgs{Problem: problem}))
	}
	return nil
}

func ValidateCapabilities(field string, caps []Capability) error {
	if len(caps) == 0 {
		return Deny(DenialInvalidCommand, text.DelegationAdminCapabilitiesEmpty())
	}
	if len(caps) > len(Capabilities()) {
		return DenyDeveloper(DenialInvalidCommand, field+" has more values than there are capabilities")
	}
	seen := make(map[Capability]bool, len(caps))
	for _, c := range caps {
		if !c.Valid() {
			return DenyDeveloper(DenialInvalidCommand, field+" contains an unknown capability")
		}
		if seen[c] {
			return DenyDeveloper(DenialInvalidCommand, field+" must not repeat a capability")
		}
		seen[c] = true
	}
	if missing := MissingCapabilityDependencies(caps); len(missing) > 0 {
		names := make([]string, len(missing))
		for i, c := range missing {
			label, _ := uitext.Staff().DelegationCapability(string(c))
			names[i] = label.String()
		}
		return Deny(DenialInvalidCommand, text.DelegationAdminCapabilityDependencies(text.DelegationAdminCapabilityDependenciesArgs{Missing: strings.Join(names, "、")}))
	}
	return nil
}

func ToCapabilities(s []string) []Capability {
	out := make([]Capability, len(s))
	for i, c := range s {
		out[i] = Capability(c)
	}
	return out
}

func FromCapabilities(c []Capability) []string {
	out := make([]string, len(c))
	for i, v := range c {
		out[i] = string(v)
	}
	return out
}

func SameCapabilitySet(a, b []Capability) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

const displayCodeAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func NewDisplayCode() string {
	out := make([]byte, 0, 17)
	out = append(out, "OPS-"...)
	var buf [32]byte
	for len(out) < cap(out) {
		_, _ = rand.Read(buf[:])
		for _, b := range buf {
			if b < 252 && len(out) < cap(out) {
				out = append(out, displayCodeAlphabet[b%36])
			}
		}
	}
	return string(out)
}

var denialCodes = map[DelegationDenial]string{
	DenialInvalidCommand:             "INVALID_COMMAND",
	DenialAdminRequired:              "ADMIN_REQUIRED",
	DenialCapabilityDenied:           "CAPABILITY_DENIED",
	DenialAuthorizationRevoked:       "AUTHORIZATION_REVOKED",
	DenialStoreNotDelegable:          "STORE_NOT_DELEGABLE",
	DenialStoreClosed:                "STORE_CLOSED",
	DenialActorBusy:                  "ACTOR_BUSY",
	DenialStoreBusy:                  "STORE_BUSY",
	DenialSessionExpired:             "SESSION_EXPIRED",
	DenialSessionRevoked:             "SESSION_REVOKED",
	DenialStoreNotOperable:           "STORE_NOT_OPERABLE",
	DenialSessionNotFound:            "SESSION_NOT_FOUND",
	DenialAuthorizationAlreadyActive: "AUTHORIZATION_ALREADY_ACTIVE",
	DenialAuthorizationNotFound:      "AUTHORIZATION_NOT_FOUND",
	DenialAdminNotAllowlisted:        "ADMIN_NOT_ALLOWLISTED",
}

const FailureReasonInternal = "INTERNAL"

func (d DelegationDenial) Code() string { return denialCodes[d] }

func DenialCodes() map[DelegationDenial]string { return maps.Clone(denialCodes) }

func DenialOfCode(code string) (DelegationDenial, bool) {
	for d, c := range denialCodes {
		if c == code {
			return d, true
		}
	}
	return 0, false
}

var failureReasonFormat = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)

func LegalFailureReason(s string) bool {
	return failureReasonFormat.MatchString(s) && s != "UNSPECIFIED"
}

func FailureReasonOf(err error) string {
	if d, ok := DelegationDenialOf(err); ok {
		if c := d.Denial.Code(); c != "" {
			return c
		}
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if r := ae.Reason.String(); r != "" {
			return r
		}
		if k := apperr.KindOf(err); k != apperr.KindInternal {
			return strings.ToUpper(k.String())
		}
	}
	return FailureReasonInternal
}

func CheckSession(ctx context.Context, s DelegationSession, c Capability) error {
	switch s.Status {
	case DelegationRevoked:
		return Deny(DenialSessionRevoked, text.DelegationSessionRevoked(uitext.LocaleFrom(ctx)))
	case DelegationExpired:
		return Deny(DenialSessionExpired, text.DelegationSessionExpired(uitext.LocaleFrom(ctx)))
	case DelegationActive:
	}
	if !slices.Contains(s.Capabilities, c) {
		return Deny(DenialCapabilityDenied, text.DelegationCapabilityMissing(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func AuditRetentionCutoff(now time.Time) time.Time {
	return now.Add(-DelegationAuditRetentionDays * 24 * time.Hour)
}
