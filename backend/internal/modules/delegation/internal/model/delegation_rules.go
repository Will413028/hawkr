package model

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	DelegationTTL = 1800 * time.Second

	DelegationIdleTimeout = 900 * time.Second

	DelegationHandoffTTL = 60 * time.Second

	DelegationAuditRetentionDays = 730
	delegationMaxBatch           = 50
	delegationDefaultPageSize    = 20
	delegationMaxPageSize        = 50
)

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
	CapabilityOrdersRead      Capability = "ORDERS_READ"

	CapabilityMediaUpload Capability = "MEDIA_UPLOAD"
)

func Capabilities() []Capability {
	return []Capability{
		CapabilityStorefrontRead, CapabilityStorefrontWrite,
		CapabilityProductsRead, CapabilityProductsWrite, CapabilityProductsPublish, CapabilityProductsDelete,
		CapabilityPostsRead, CapabilityPostsWrite, CapabilityPostsPublish,
		CapabilityOrdersRead, CapabilityMediaUpload,
	}
}

func DefaultCapabilities() []Capability {
	return slices.DeleteFunc(Capabilities(), func(c Capability) bool { return c == CapabilityProductsDelete })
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
	CapabilityProductsPublish: RiskHigh,
	CapabilityProductsDelete:  RiskHigh,
	CapabilityPostsRead:       RiskLow,
	CapabilityPostsWrite:      RiskMedium,
	CapabilityPostsPublish:    RiskHigh,
	CapabilityOrdersRead:      RiskHigh,
	CapabilityMediaUpload:     RiskLow,
}

var capabilityDependencies = map[Capability][]Capability{
	CapabilityStorefrontWrite: {CapabilityStorefrontRead},
	CapabilityProductsWrite:   {CapabilityProductsRead},
	CapabilityProductsPublish: {CapabilityProductsRead, CapabilityProductsWrite},
	CapabilityPostsWrite:      {CapabilityPostsRead},
	CapabilityPostsPublish:    {CapabilityPostsRead, CapabilityPostsWrite},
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
	Code                  DelegationReason
	Label                 string
	CaseReferenceRequired bool
}

var delegationReasons = []DelegationReasonOption{
	{Code: ReasonSellerRequest, Label: "賣家請求（管理員記錄）", CaseReferenceRequired: true},
	{Code: ReasonPlatformMaintenance, Label: "平台維護", CaseReferenceRequired: true},
	{Code: ReasonContentGovernance, Label: "內容治理", CaseReferenceRequired: true},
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

func (r DelegationReason) CaseReferenceRequired() bool {
	o, ok := r.option()
	return !ok || o.CaseReferenceRequired
}

func AnyCaseReferenceRequired() bool {
	return slices.ContainsFunc(delegationReasons, func(o DelegationReasonOption) bool { return o.CaseReferenceRequired })
}

type DelegationStatus string

const (
	DelegationActive  DelegationStatus = "ACTIVE"
	DelegationExpired DelegationStatus = "EXPIRED"
	DelegationRevoked DelegationStatus = "REVOKED"
)

const (
	RevokeReasonDelegationDisabled = "delegation_disabled"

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

	DenialIdempotencyKeyReused

	DenialActorBusy

	DenialStoreBusy

	DenialSessionExpired

	DenialSessionRevoked

	DenialStoreNotOperable

	DenialCredentialInvalid

	DenialSessionNotFound

	DenialAuditIntentFailed

	DenialHandoffInvalid

	DenialAuthorizationAlreadyActive

	DenialAuthorizationNotFound

	DenialAdminNotAllowlisted

	DenialStoreClosed
)

func (d DelegationDenial) newError(format string, args ...any) *apperr.Error {
	switch d {
	case DenialInvalidCommand:
		return apperr.InvalidInput(format, args...)
	case DenialAdminRequired, DenialCredentialInvalid, DenialHandoffInvalid:
		return apperr.Unauthenticated(format, args...)
	case DenialCapabilityDenied, DenialAdminNotAllowlisted:
		return apperr.PermissionDenied(format, args...)
	case DenialSessionNotFound, DenialAuthorizationNotFound:
		return apperr.NotFound(format, args...)
	case DenialAuthorizationAlreadyActive:
		return apperr.AlreadyExists(format, args...)
	case DenialAuthorizationRevoked, DenialStoreNotDelegable, DenialStoreClosed, DenialIdempotencyKeyReused,
		DenialActorBusy, DenialStoreBusy, DenialSessionExpired, DenialSessionRevoked,
		DenialStoreNotOperable, DenialAuditIntentFailed:
		return apperr.FailedPrecondition(format, args...)
	default:
		return apperr.FailedPrecondition(format, args...)
	}
}

type DelegationError struct {
	Denial DelegationDenial
	err    *apperr.Error
}

func (e *DelegationError) Error() string { return e.err.Error() }
func (e *DelegationError) Unwrap() error { return e.err }

func (e *DelegationError) Message() string { return e.err.Message }

func DelegationDenialOf(err error) (*DelegationError, bool) {
	var e *DelegationError
	ok := errors.As(err, &e)
	return e, ok
}

func DenyWithReason(d DelegationDenial, reason apperr.Reason, format string, args ...any) error {
	return &DelegationError{Denial: d, err: apperr.FailedPrecondition(format, args...).WithReason(reason)}
}

func Deny(d DelegationDenial, format string, args ...any) error {
	return &DelegationError{Denial: d, err: d.newError(format, args...)}
}

func DeniedLabel(d DelegationDenial) string {
	switch d {
	case DenialStoreNotDelegable:
		return "此店家目前不可代行"
	case DenialAdminNotAllowlisted:
		return "此管理員尚未開通代行營運，請洽有治理權限的管理員"
	case DenialAuthorizationNotFound:
		return "此店家尚未開通代行營運"
	case DenialAuthorizationRevoked:
		return "此店家的代行營運授權已撤回或已到期，請重新開通"
	case DenialActorBusy:
		return "您已有進行中的代行工作階段，請先結束"
	case DenialStoreBusy:
		return "此店家已有其他管理員正在代行"
	case DenialInvalidCommand, DenialAdminRequired, DenialCapabilityDenied,
		DenialIdempotencyKeyReused, DenialSessionExpired, DenialSessionRevoked,
		DenialCredentialInvalid, DenialSessionNotFound, DenialAuditIntentFailed,
		DenialHandoffInvalid, DenialAuthorizationAlreadyActive,
		DenialStoreNotOperable, DenialStoreClosed:
		return "目前不可代行"
	default:
		return "目前不可代行"
	}
}

type StoreState struct {
	Found bool

	StoreID         int64
	SellerAccountID int64
	Name            string

	Operable bool

	Closed bool

	UnavailableText string
}

type PageKey struct {
	CreatedAt time.Time
	ID        string
}

type DelegationPaging struct {
	Page     int32
	PageSize int32
	After    *PageKey
}

func (p DelegationPaging) Limit() int32 { return p.PageSize + 1 }

func TrimPage[T any](rows []T, p DelegationPaging, key func(T) PageKey) ([]T, *PageKey) {
	if int32(len(rows)) <= p.PageSize { //nolint:gosec // page size is at most 50
		return rows, nil
	}
	rows = rows[:p.PageSize]
	k := key(rows[len(rows)-1])
	return rows, &k
}

func (p DelegationPaging) Normalize() (DelegationPaging, error) {
	if p.Page == 0 {
		p.Page = 1
	}
	if p.PageSize == 0 {
		p.PageSize = delegationDefaultPageSize
	}
	if p.Page < 1 || p.PageSize < 1 || p.PageSize > delegationMaxPageSize {
		return p, Deny(DenialInvalidCommand, "分頁參數超出範圍")
	}
	return p, nil
}

func (p DelegationPaging) Offset() int32 {
	if p.After != nil {
		return 0
	}
	return (p.Page - 1) * p.PageSize
}

func ValidateCaseReference(ref string) error {
	if strings.TrimSpace(ref) != ref {
		return Deny(DenialInvalidCommand, "caseReference 不得有首尾空白")
	}
	if n := utf8.RuneCountInString(ref); n < 4 || n > 200 {
		return Deny(DenialInvalidCommand, "caseReference 長度必須介於 4 與 200 之間")
	}
	hasDigit := false
	for _, r := range ref {
		if r < 0x20 || r == 0x7f {
			return Deny(DenialInvalidCommand, "caseReference 不得含控制字元")
		}
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
	}
	if !hasDigit {
		return Deny(DenialInvalidCommand, "caseReference 至少需含一個數字")
	}
	return nil
}

func ValidateCapabilities(field string, caps []Capability) error {
	if len(caps) == 0 {
		return Deny(DenialInvalidCommand, "%s 不得為空", field)
	}
	if len(caps) > len(Capabilities()) {
		return Deny(DenialInvalidCommand, "%s 超出可授權的能力數量", field)
	}
	seen := make(map[Capability]bool, len(caps))
	for _, c := range caps {
		if !c.Valid() {
			return Deny(DenialInvalidCommand, "%s 含未知的能力值", field)
		}
		if seen[c] {
			return Deny(DenialInvalidCommand, "%s 不得重複", field)
		}
		seen[c] = true
	}
	if missing := MissingCapabilityDependencies(caps); len(missing) > 0 {
		return Deny(DenialInvalidCommand, "%s must include its dependencies: %s", field, strings.Join(FromCapabilities(missing), ", "))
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

const (
	HandoffPrefix    = "dhof_"
	CredentialPrefix = "dops_"
	tokenLength      = 48
)

func NewHandoffCode() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return HandoffPrefix + base64.RawURLEncoding.EncodeToString(b)
}

func NewOperationCredential() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return CredentialPrefix + base64.RawURLEncoding.EncodeToString(b)
}

func TokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func WellFormedToken(s, prefix string) bool {
	if len(s) != tokenLength || s[:len(prefix)] != prefix {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(s[len(prefix):])
	return err == nil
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

var denialBizCodes = map[DelegationDenial]int32{
	DenialInvalidCommand:             9260,
	DenialAdminRequired:              9261,
	DenialCapabilityDenied:           9262,
	DenialAuthorizationRevoked:       9264,
	DenialStoreNotDelegable:          9265,
	DenialStoreClosed:                9265,
	DenialIdempotencyKeyReused:       9267,
	DenialActorBusy:                  9268,
	DenialStoreBusy:                  9269,
	DenialSessionExpired:             9270,
	DenialSessionRevoked:             9271,
	DenialStoreNotOperable:           9272,
	DenialCredentialInvalid:          9274,
	DenialSessionNotFound:            9277,
	DenialAuditIntentFailed:          9279,
	DenialHandoffInvalid:             9282,
	DenialAuthorizationAlreadyActive: 9285,
	DenialAuthorizationNotFound:      9286,
	DenialAdminNotAllowlisted:        9288,
}

func DenialBizCodes() map[DelegationDenial]int32 { return maps.Clone(denialBizCodes) }

var denialCodes = map[DelegationDenial]string{ //nolint:gosec // G101 false positive: CREDENTIAL_INVALID is a denial code name, not a secret
	DenialInvalidCommand:             "INVALID_COMMAND",
	DenialAdminRequired:              "ADMIN_REQUIRED",
	DenialCapabilityDenied:           "CAPABILITY_DENIED",
	DenialAuthorizationRevoked:       "AUTHORIZATION_REVOKED",
	DenialStoreNotDelegable:          "STORE_NOT_DELEGABLE",
	DenialStoreClosed:                "STORE_CLOSED",
	DenialIdempotencyKeyReused:       "IDEMPOTENCY_KEY_REUSED",
	DenialActorBusy:                  "ACTOR_BUSY",
	DenialStoreBusy:                  "STORE_BUSY",
	DenialSessionExpired:             "SESSION_EXPIRED",
	DenialSessionRevoked:             "SESSION_REVOKED",
	DenialStoreNotOperable:           "STORE_NOT_OPERABLE",
	DenialCredentialInvalid:          "CREDENTIAL_INVALID",
	DenialSessionNotFound:            "SESSION_NOT_FOUND",
	DenialAuditIntentFailed:          "AUDIT_INTENT_FAILED",
	DenialHandoffInvalid:             "HANDOFF_INVALID",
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

func CheckSession(s DelegationSession, c Capability) error {
	switch s.Status {
	case DelegationRevoked:
		return Deny(DenialSessionRevoked, "代行工作階段已被撤銷")
	case DelegationExpired:
		return Deny(DenialSessionExpired, "代行工作階段已逾時")
	case DelegationActive:
	}
	if !slices.Contains(s.Capabilities, c) {
		return Deny(DenialCapabilityDenied, "此工作階段未取得執行該操作的能力")
	}
	return nil
}
