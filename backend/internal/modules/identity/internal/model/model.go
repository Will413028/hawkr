package model

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	AccountID ids.AccountID
	AdminID   ids.AdminID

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
	ID     ids.SessionID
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
	ID ids.AccountID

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
	MeasureID ids.MeasureID
	AccountID ids.AccountID
	At        time.Time
	EndsAt    *time.Time
}

type AccountSuspension struct {
	MeasureID   ids.MeasureID
	AccountID   ids.AccountID
	SuspendedAt time.Time
	EndsAt      *time.Time
	ReleasedAt  *time.Time
}

type AccountSuspended struct {
	AccountID    ids.AccountID
	SuspensionID ids.MeasureID
	SuspendedAt  time.Time
}

type RemoveRoleInput struct {
	AccountID ids.AccountID
	Role      Role
}

type GrantRoleInput struct {
	AccountID ids.AccountID
	Role      Role
}

type Admin struct {
	ID    ids.AdminID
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
	AdminID ids.AdminID
	Email   string
	Role    adminperm.Role

	Reason string
	Source AdminRoleSource

	OSUser string
}

type AdminRoleChange struct {
	AdminID ids.AdminID
	Role    adminperm.Role
	Action  AdminRoleAction

	HolderRemains bool
}

type AdminRoleRevoked struct {
	AdminID   ids.AdminID
	Role      adminperm.Role
	RevokedAt time.Time
}

type AccountFilter struct {
	Role Role

	Query string

	Email string

	Owner ids.AccountID
}

type AdminCursor struct {
	CreatedAt time.Time
	ID        ids.AdminID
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
	ID        ids.AccountID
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
	AccountID ids.AccountID
	Name      string
}

type AccountDeleted struct {
	AccountID ids.AccountID
	DeletedAt time.Time
}

type AccountErasable struct {
	AccountID  ids.AccountID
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
	SessionID ids.SessionID

	AbsoluteExpiresAt time.Time
	AccountID         ids.AccountID

	Created bool
	Linked  bool
}

type SessionInfo struct {
	ID                ids.SessionID
	AccountID         ids.AccountID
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

	LinkAccountID *ids.AccountID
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
	LinkAccountID *ids.AccountID
}

func (AdminIdentity) LogValue() slog.Value { return slog.StringValue("***") }

func (AccessConfig) LogValue() slog.Value { return slog.StringValue("***") }

func (ProviderIdentity) LogValue() slog.Value { return slog.StringValue("***") }

func (LoginInput) LogValue() slog.Value { return slog.StringValue("***") }

func (LoginResult) LogValue() slog.Value { return slog.StringValue("***") }
