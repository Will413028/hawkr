package identity

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/account"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/admin"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/auth"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/login"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/session"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus

	Providers Providers

	Now    func() time.Time
	NewID  func() uuid.UUID
	Logger *slog.Logger

	Audit        *adminaudit.Log
	Jobs         *jobs.Client
	Preservation *preservation.Module
}

type Role = model.Role

type PrincipalKind = model.PrincipalKind

type Principal = model.Principal

type Authenticated = model.Authenticated

type AdminIdentity = model.AdminIdentity

type Account = model.Account

type SuspendInput = model.SuspendInput

type AccountSuspension = model.AccountSuspension

type RemoveRoleInput = model.RemoveRoleInput

type Lifecycle = model.Lifecycle

type ContactEmail = model.ContactEmail

type ContactEmailSource = model.ContactEmailSource

const (
	ContactEmailVerified = model.ContactEmailVerified

	ContactEmailSelfEntered = model.ContactEmailSelfEntered
)

type Admin = model.Admin

type AdminCursor = model.AdminCursor

type AdminPage = model.AdminPage

type ListAdminsInput = model.ListAdminsInput

type AdminRoleChangeInput = model.AdminRoleChangeInput

type AdminRoleChange = model.AdminRoleChange

type AdminRoleAction = model.AdminRoleAction

type AdminRoleSource = model.AdminRoleSource

type AccountFilter = model.AccountFilter

type AccountCursor = model.AccountCursor

type AccountPage = model.AccountPage

type GrantRoleInput = model.GrantRoleInput

type ListAccountsInput = model.ListAccountsInput

const (
	RoleSeller               = model.RoleSeller
	LifecycleActive          = model.LifecycleActive
	LifecyclePendingDeletion = model.LifecyclePendingDeletion
	LifecycleDeleted         = model.LifecycleDeleted
	PrincipalAccount         = model.PrincipalAccount
	PrincipalAdmin           = model.PrincipalAdmin
	AdminRoleActionGrant     = model.AdminRoleActionGrant
	AdminRoleActionRevoke    = model.AdminRoleActionRevoke
	AdminRoleSourceCLI       = model.AdminRoleSourceCLI
)

var ErrInvalidToken = model.ErrInvalidToken

var ErrRejected = model.ErrRejected

type Provider = model.Provider

type ClientKind = model.ClientKind

type ProviderIdentity = model.ProviderIdentity

type (
	LoginInput  = model.LoginInput
	LoginResult = model.LoginResult
)

type (
	SessionID      = ids.SessionID
	SessionInfo    = model.SessionInfo
	LinkedIdentity = model.LinkedIdentity
	SessionRef     = model.SessionRef
)

type (
	LoginFlowInput = model.LoginFlowInput
	LoginFlowStart = model.LoginFlowStart
	LoginFlow      = model.LoginFlow
)

const (
	ProviderGoogle = model.ProviderGoogle
	ProviderLine   = model.ProviderLine
	ClientWeb      = model.ClientWeb
	ClientApp      = model.ClientApp
)

func LoginProviders() []Provider { return model.ProviderValues() }
func ClientKinds() []ClientKind  { return model.ClientKinds() }

func PreferredLocales() []uitext.Locale { return model.Locales() }

const WebSessionCookieMaxAge = session.Absolute

const ReauthWindow = session.ReauthWindow

func SessionIdleTimeout(c ClientKind) time.Duration { return session.Idle(c) }

func SessionExpired(s SessionInfo, now time.Time) bool {
	return session.Expired(s.Client, s.LastUsedAt, s.AbsoluteExpiresAt, now)
}

func ValidReturnPath(p string) bool { return session.ValidReturnPath(p) }

func Roles() []Role { return model.Roles() }

type Module struct {
	account *account.Service
	admin   *admin.Service
	auth    *auth.Service
	session *session.Service
	login   *login.Service
}

func New(d Deps) *Module {
	required.Deps("identity.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	if d.Audit == nil {
		d.Audit = adminaudit.New(d.DB, d.Now)
	}
	a := account.New(account.Deps{NewID: d.NewID,
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events,
		Now: d.Now, Logger: d.Logger, Audit: d.Audit, Jobs: d.Jobs,
	})
	sess := session.New(session.Deps{DB: d.DB, Now: d.Now, Logger: d.Logger})
	return &Module{
		account: a,
		session: sess,
		login:   login.New(login.Deps{DB: d.DB, Events: d.Events, Sessions: sess, Now: d.Now, NewID: d.NewID, Logger: d.Logger}),
		admin:   admin.New(admin.Deps{DB: d.DB, Events: d.Events, Now: d.Now, Logger: d.Logger}),
		auth: auth.New(auth.Deps{
			DB: d.DB, Sessions: sess, Admin: adminOf(d.Providers.Admin),
			Now: d.Now, NewID: d.NewID, Logger: d.Logger,
		}),
	}
}

func (m *Module) AdminRevealEmail(ctx context.Context, actor adminaudit.Actor, accountID ids.AccountID, grounds reveal.ContactGrounds) (string, error) {
	return m.account.AdminRevealEmail(ctx, actor, accountID, grounds)
}

func (m *Module) Account(ctx context.Context, id ids.AccountID) (Account, error) {
	return m.account.Account(ctx, id)
}

func (m *Module) Accounts(ctx context.Context, ids []ids.AccountID) ([]Account, error) {
	return m.account.Accounts(ctx, ids)
}

func (m *Module) ContactEmail(ctx context.Context, accountID ids.AccountID) (ContactEmail, bool, error) {
	return m.account.ContactEmail(ctx, accountID)
}

func (m *Module) PreferredLocale(ctx context.Context, accountID ids.AccountID) (uitext.Locale, error) {
	return m.account.PreferredLocale(ctx, accountID)
}

func (m *Module) SetPreferredLocale(ctx context.Context, accountID ids.AccountID, locale uitext.Locale) (bool, error) {
	return m.account.SetPreferredLocale(ctx, accountID, locale)
}

func (m *Module) SetSelfEnteredEmail(ctx context.Context, accountID ids.AccountID, email string) (ContactEmail, error) {
	return m.account.SetSelfEnteredEmail(ctx, accountID, email)
}

func (m *Module) GrantRole(ctx context.Context, in GrantRoleInput) error {
	return m.account.GrantRole(ctx, in)
}

func (m *Module) RemoveRole(ctx context.Context, in RemoveRoleInput) error {
	return m.account.RemoveRole(ctx, in)
}

func (m *Module) BeginDeletion(ctx context.Context, accountID ids.AccountID) error {
	return m.account.BeginDeletion(ctx, accountID)
}

func (m *Module) LockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error) {
	return m.account.LockAccount(ctx, id)
}

func (m *Module) ShareLockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error) {
	return m.account.ShareLockAccount(ctx, id)
}

func (m *Module) SuspendAccount(ctx context.Context, in SuspendInput) error {
	return m.account.SuspendAccount(ctx, in)
}

func (m *Module) RescheduleSuspension(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID, endsAt *time.Time) error {
	return m.account.RescheduleSuspension(ctx, accountID, measureID, endsAt)
}

func (m *Module) UnsuspendAccount(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID, at time.Time) error {
	return m.account.UnsuspendAccount(ctx, accountID, measureID, at)
}

func (m *Module) CurrentSuspension(ctx context.Context, accountID ids.AccountID) (AccountSuspension, bool, error) {
	return m.account.CurrentSuspension(ctx, accountID)
}

func (m *Module) DeleteAccount(ctx context.Context, accountID ids.AccountID) error {
	return m.account.DeleteAccount(ctx, accountID)
}

func (m *Module) ListAccounts(ctx context.Context, in ListAccountsInput) (AccountPage, error) {
	return m.account.ListAccounts(ctx, in)
}

func (m *Module) Admin(ctx context.Context, id ids.AdminID) (Admin, error) {
	return m.admin.Admin(ctx, id)
}

func (m *Module) ListAdmins(ctx context.Context, in ListAdminsInput) (AdminPage, error) {
	return m.admin.ListAdmins(ctx, in)
}

func (m *Module) AdminIDOfSubject(ctx context.Context, subject string) (ids.AdminID, bool, error) {
	return m.admin.IDBySubject(ctx, subject)
}

func (m *Module) Admins(ctx context.Context, ids []ids.AdminID) (map[ids.AdminID]Admin, error) {
	return m.admin.Admins(ctx, ids)
}

func (m *Module) GrantAdminRole(ctx context.Context, in AdminRoleChangeInput) (AdminRoleChange, error) {
	return m.admin.GrantRole(ctx, in)
}

func (m *Module) RevokeAdminRole(ctx context.Context, in AdminRoleChangeInput) (AdminRoleChange, error) {
	return m.admin.RevokeRole(ctx, in)
}

func (m *Module) AdminAllows(ctx context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error) {
	return m.admin.AdminAllows(ctx, adminID, perm)
}

func (m *Module) AdminAllowsNow(ctx context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error) {
	return m.admin.AdminAllowsNow(ctx, adminID, perm)
}

func (m *Module) Authenticate(ctx context.Context, token string) (Authenticated, error) {
	return m.auth.Authenticate(ctx, token)
}

func (m *Module) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	return m.login.Login(ctx, in)
}

func (m *Module) LinkIdentity(ctx context.Context, accountID ids.AccountID, id ProviderIdentity) error {
	return m.login.Link(ctx, accountID, id)
}

func (m *Module) ListLinkedIdentities(ctx context.Context, accountID ids.AccountID) ([]LinkedIdentity, error) {
	return m.login.ListLinked(ctx, accountID)
}

func (m *Module) SignOut(ctx context.Context, token string) error {
	return m.session.SignOut(ctx, token)
}

func (m *Module) ListSessions(ctx context.Context, accountID ids.AccountID) ([]SessionInfo, error) {
	return m.session.List(ctx, accountID)
}

func (m *Module) RevokeSession(ctx context.Context, accountID ids.AccountID, sessionID SessionID) error {
	return m.session.Revoke(ctx, accountID, sessionID)
}

func (m *Module) BeginLoginFlow(ctx context.Context, in LoginFlowInput) (LoginFlowStart, error) {
	return m.session.BeginLoginFlow(ctx, in)
}

func (m *Module) ConsumeLoginFlow(ctx context.Context, state, binding string, want Provider) (LoginFlow, error) {
	return m.session.ConsumeLoginFlow(ctx, state, binding, want)
}

func (m *Module) IssueAppNonce(ctx context.Context) (string, time.Time, error) {
	return m.session.IssueAppNonce(ctx)
}

func (m *Module) ConsumeAppNonce(ctx context.Context, nonce string) error {
	return m.session.ConsumeAppNonce(ctx, nonce)
}

func (m *Module) DevSession(ctx context.Context, accountID ids.AccountID) (string, error) {
	if err := m.account.RequireDevAccount(ctx, accountID); err != nil {
		return "", err
	}
	issued, err := m.session.Create(ctx, accountID, ClientApp)
	if err != nil {
		return "", err
	}
	return issued.Token, nil
}

func (m *Module) DevNewAccount(ctx context.Context) (ids.AccountID, error) {
	return m.account.CreateDevAccount(ctx)
}

func (m *Module) DevNewSession(ctx context.Context) (ids.AccountID, string, error) {
	id, err := m.DevNewAccount(ctx)
	if err != nil {
		return ids.AccountID{}, "", err
	}
	tok, err := m.DevSession(ctx, id)
	return id, tok, err
}

func (m *Module) ReleaseErasure(ctx context.Context, accountID ids.AccountID) error {
	return m.account.ReleaseErasure(ctx, accountID)
}

func (m *Module) ReleaseErasureSweep(ctx context.Context) error {
	return m.account.ReleaseErasureSweep(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) { m.account.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return account.PeriodicJobs() }
