package model

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Role string

const RoleSeller Role = "SELLER"

func Roles() []Role { return []Role{RoleSeller} }

type PrincipalKind int

const (
	PrincipalAccount PrincipalKind = iota + 1
	PrincipalAdmin
)

type Principal struct {
	Kind      PrincipalKind
	AccountID uuid.UUID
	AdminID   uuid.UUID

	Roles []Role

	AdminRoles []adminperm.Role
}

func (p Principal) AdminAllows(perm adminperm.Permission) bool {
	return p.Kind == PrincipalAdmin && adminperm.Allows(p.AdminRoles, perm)
}

type Authenticated struct {
	Principal Principal

	SuspendedAt *time.Time

	Session *SessionRef
}

type SessionRef struct {
	ID     uuid.UUID
	Client ClientKind
}

var ErrInvalidToken = errors.New("identity：token 無效")

type AdminIdentity struct {
	Subject string
	Email   string
}

type AdminVerifier interface {
	Issuer() string
	Verify(ctx context.Context, token string) (AdminIdentity, error)
}

type Account struct {
	ID uuid.UUID

	Email string

	Roles     []Role
	Suspended bool

	Lifecycle Lifecycle
	Deleted   bool
	Erasable  bool
	CreatedAt time.Time
}

type ContactEmailSource string

const (
	ContactEmailVerified ContactEmailSource = "VERIFIED"

	ContactEmailSelfEntered ContactEmailSource = "SELF_ENTERED"
)

type ContactEmail struct {
	Address string
	Source  ContactEmailSource
}

type Lifecycle string

const (
	LifecycleActive Lifecycle = "ACTIVE"

	LifecyclePendingDeletion Lifecycle = "PENDING_DELETION"

	LifecycleDeleted Lifecycle = "DELETED"
)

type SuspendInput struct {
	MeasureID uuid.UUID
	AccountID uuid.UUID
	At        time.Time
	EndsAt    *time.Time
}

type AccountSuspension struct {
	MeasureID   uuid.UUID
	AccountID   uuid.UUID
	SuspendedAt time.Time
	EndsAt      *time.Time
	ReleasedAt  *time.Time
}

type AccountSuspended struct {
	AccountID    uuid.UUID
	SuspensionID uuid.UUID
	SuspendedAt  time.Time
}

type RemoveRoleInput struct {
	AccountID uuid.UUID
	Role      Role
}

type GrantRoleInput struct {
	AccountID uuid.UUID
	Role      Role
}

type Admin struct {
	ID    uuid.UUID
	Email string
}

type AdminRoleAction string

const (
	AdminRoleActionGrant  AdminRoleAction = "GRANT"
	AdminRoleActionRevoke AdminRoleAction = "REVOKE"
)

type AdminRoleSource string

const AdminRoleSourceCLI AdminRoleSource = "CLI"

type AdminRoleChangeInput struct {
	AdminID uuid.UUID
	Email   string
	Role    adminperm.Role

	Reason string
	Source AdminRoleSource

	OSUser string
}

type AdminRoleChange struct {
	AdminID uuid.UUID
	Role    adminperm.Role
	Action  AdminRoleAction

	HolderRemains bool
}

type AdminRoleRevoked struct {
	AdminID   uuid.UUID
	Role      adminperm.Role
	RevokedAt time.Time
}

type AccountFilter struct {
	Role Role

	Query string

	Email string

	Owner uuid.UUID
}

type AdminCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type AdminPage struct {
	Admins []Admin

	Next *AdminCursor
}

type ListAdminsInput struct {
	After *AdminCursor
	Size  int32
}

type AccountCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type AccountPage struct {
	Accounts []Account

	Next *AccountCursor

	Total int64
}

type ListAccountsInput struct {
	Filter AccountFilter
	After  *AccountCursor
	Size   int32
}

type AccountCreated struct {
	AccountID uuid.UUID
	Name      string
}

type AccountDeleted struct {
	AccountID uuid.UUID
	DeletedAt time.Time
}

type AccountErasable struct {
	AccountID  uuid.UUID
	ErasableAt time.Time
}

type AccessConfig struct {
	TeamDomain string
	Audience   string
	HTTPClient *http.Client
	Context    context.Context
}

var ErrRejected = errors.New("identity：provider 拒絕，重試不會成功")

type Provider string

const (
	ProviderGoogle Provider = "GOOGLE"
	ProviderLine   Provider = "LINE"
)

func ProviderValues() []Provider { return []Provider{ProviderGoogle, ProviderLine} }

func (p Provider) Valid() bool { return slices.Contains(ProviderValues(), p) }

type ClientKind string

const (
	ClientWeb ClientKind = "WEB"
	ClientApp ClientKind = "APP"
)

func ClientKinds() []ClientKind { return []ClientKind{ClientWeb, ClientApp} }

func (c ClientKind) Valid() bool { return slices.Contains(ClientKinds(), c) }

type ProviderIdentity struct {
	Provider      Provider
	Subject       string
	Email         string
	EmailVerified bool
	HostedDomain  string

	Name string
}

type LoginInput struct {
	Identity ProviderIdentity
	Client   ClientKind

	PreviousToken string

	Locale uitext.Locale
}

func ValidLocale(l uitext.Locale) bool { return slices.Contains(Locales(), l) }

func Locales() []uitext.Locale { return []uitext.Locale{uitext.ZhTW, uitext.EN} }

type LoginResult struct {
	Token     string
	SessionID uuid.UUID

	AbsoluteExpiresAt time.Time
	AccountID         uuid.UUID

	Created bool
	Linked  bool
}

type SessionInfo struct {
	ID                uuid.UUID
	AccountID         uuid.UUID
	Client            ClientKind
	CreatedAt         time.Time
	LastUsedAt        time.Time
	AbsoluteExpiresAt time.Time

	AuthTime time.Time
}

type LinkedIdentity struct {
	Provider Provider
	LinkedAt time.Time
}

type LoginFlowInput struct {
	Provider   Provider
	ReturnPath string

	LinkAccountID *uuid.UUID
}

type LoginFlowStart struct {
	State        string
	Nonce        string
	CodeVerifier string
	Binding      string
}

type LoginFlow struct {
	Provider      Provider
	CodeVerifier  string
	Nonce         string
	ReturnPath    string
	LinkAccountID *uuid.UUID
}

func (AdminIdentity) LogValue() slog.Value { return slog.StringValue("***") }

func (AccessConfig) LogValue() slog.Value { return slog.StringValue("***") }

func (ProviderIdentity) LogValue() slog.Value { return slog.StringValue("***") }

func (LoginInput) LogValue() slog.Value { return slog.StringValue("***") }

func (LoginResult) LogValue() slog.Value { return slog.StringValue("***") }
