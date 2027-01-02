package delegation

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/audit"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/authorization"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/session"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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
	DB           *db.DB
	Events       *events.Bus
	Identity     *identity.Module
	Seller       *seller.Reader
	Social       *social.Module
	Jobs         *jobs.Client
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type auditor interface {
	RecordReplay(ctx context.Context, in model.OperationAuditInput) error
	SucceededOperationExists(ctx context.Context, id ids.AdminAuditLogID) (bool, error)
	RecordOperation(ctx context.Context, in model.OperationAuditInput, outcome model.OperationOutcome) error
	RecordFailure(ctx context.Context, in model.FailureAuditInput) error
	DelegationAuditLogs(ctx context.Context, f model.AuditLogFilter, p model.DelegationPaging[ids.AdminAuditLogID]) (model.AuditLogPage, error)
	RecordScheduledPublish(ctx context.Context, in model.ScheduledPublishAuditInput) error
	StoreSessionActions(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID, p model.DelegationPaging[ids.AdminAuditLogID]) (model.SellerActionPage, error)
	PurgeExpired(ctx context.Context) (int64, error)
}

type Module struct {
	db                   *db.DB
	adminAudit           *adminaudit.Log
	seller               sellerStores
	social               socialSchedules
	jobs                 jobs.Enqueuer
	cancelStoreSchedules func(ctx context.Context, storeID ids.StoreID) error
	logger               *slog.Logger
	authorization        *authorization.Module
	audit                auditor
	session              *session.Module
	newID                func() uuid.UUID
}

func storeStateOf(s sellerStores) func(context.Context, ids.StoreID) (model.StoreState, error) {
	return func(ctx context.Context, storeID ids.StoreID) (model.StoreState, error) {
		_, out, err := readStore(ctx, s, storeID)
		return out, err
	}
}

func readStore(ctx context.Context, s sellerStores, storeID ids.StoreID) (seller.Store, model.StoreState, error) {
	st, err := s.Store(ctx, storeID)
	switch {
	case apperr.KindOf(err) == apperr.KindNotFound:
		return seller.Store{}, model.StoreState{StoreID: storeID}, nil
	case err != nil:
		return seller.Store{}, model.StoreState{}, err
	}
	out := model.StoreState{
		Found: true, StoreID: st.StoreID, SellerAccountID: st.AccountID, Name: st.StoreName, Closed: st.Status == seller.Closed,
	}
	reasons := st.ActionUnavailableReasons(seller.StoreActionDelegate)
	out.Operable = len(reasons) == 0
	if !out.Operable {
		out.UnavailableText = seller.StoreActionUnavailableText(reasons[0], seller.StoreActionDelegate)
	}
	return st, out, nil
}

func New(d Deps) *Module {
	required.Deps("delegation.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Identity": d.Identity == nil, "Seller": d.Seller == nil, "Social": d.Social == nil, "Jobs": d.Jobs == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil, "Logger": d.Logger == nil})
	return newModule(portsOf(d))
}

func newModule(d ports) *Module {
	storeState := storeStateOf(d.Seller)
	s := session.New(session.Deps{
		DB: d.DB, Events: d.Events, NewID: d.NewID, Identity: d.Identity, RoleAllows: d.Identity.AdminAllowsNow, StoreState: storeState,
		CancelSchedules:           cancelSessionSchedules(d.Social),
		PendingScheduleSessionIDs: pendingScheduleSessionIDs(d.Social),
		Now:                       d.Now, Logger: d.Logger,
	})
	auditModule := audit.New(audit.Deps{
		DB: d.DB, Events: d.Events, Session: s, NewID: d.NewID, Now: d.Now, Gate: retention.NewStoreGate(d.Preservation, d.StoreAccounts),
	})
	cancelStoreSchedules := func(ctx context.Context, storeID ids.StoreID) error {
		_, err := d.Social.CancelDelegatedSchedulesOfStore(ctx, storeID, social.CancelAuthorityLost)
		return err
	}
	return &Module{
		db:                   d.DB,
		adminAudit:           newAdminAudit(d),
		cancelStoreSchedules: cancelStoreSchedules,
		social:               d.Social,
		jobs:                 d.Jobs,
		session:              s,
		audit:                auditModule,
		newID:                d.NewID,
		seller:               d.Seller,
		logger:               d.Logger,
		authorization: authorization.New(authorization.Deps{
			DB: d.DB, Identity: d.Identity, Session: s, StoreState: storeState, NewID: d.NewID, Now: d.Now,
			CancelSchedulesOfStore: cancelStoreSchedules,
		}),
	}
}

type AuditAction = model.AuditAction

func AuditActions() []AuditAction { return model.AuditActions() }

type AuditLog = model.AuditLog
type AuditLogFilter = model.AuditLogFilter
type AuditLogPage = model.AuditLogPage
type AuditOrigin = model.AuditOrigin
type AuditResourceType = model.AuditResourceType
type AuditResult = model.AuditResult
type AuthorizationHistoryPage = model.AuthorizationHistoryPage
type AuthorizationAction = model.AuthorizationAction
type AuthorizationSource = model.AuthorizationSource
type AuthorizationStatusFilter = model.AuthorizationStatusFilter
type Capability = model.Capability
type ChangedField = model.ChangedField
type DelegationActor = model.DelegationActor
type DelegationAuthorization = model.DelegationAuthorization
type DelegationAuthorizationChange = model.DelegationAuthorizationChange
type DelegationAuthorizationFilter = model.DelegationAuthorizationFilter
type DelegationAuthorizationPage = model.DelegationAuthorizationPage
type DelegationAuthorizationPanel = model.DelegationAuthorizationPanel
type DelegationAuthorizationRevocation = model.DelegationAuthorizationRevocation
type DelegationDenial = model.DelegationDenial
type DelegationError = model.DelegationError
type DelegationPaging[I any] = model.DelegationPaging[I]
type DelegationPreflight = model.DelegationPreflight
type DelegationPreflightInput = model.DelegationPreflightInput
type DelegationReason = model.DelegationReason
type DelegationSession = model.DelegationSession
type DelegationStatus = model.DelegationStatus
type DelegationSessionFilter = model.DelegationSessionFilter
type DelegationSessionPage = model.DelegationSessionPage
type DelegationSummary = model.DelegationSummary
type ActionCount = model.ActionCount
type DelegationTarget = model.DelegationTarget
type ListDelegationAuthorizationsInput = model.ListDelegationAuthorizationsInput
type DelegationAuthorizationHistoryInput = model.DelegationAuthorizationHistoryInput
type GrantedAuthorization = model.GrantedAuthorization
type GrantOutcome = model.GrantOutcome
type RevokeDelegationInput = model.RevokeDelegationInput
type RevokedAuthorization = model.RevokedAuthorization
type StartDelegationInput = model.StartDelegationInput
type StartedDelegation = model.StartedDelegation

type RiskLevel = model.RiskLevel

type AuditItem = model.AuditItem

const (
	CapabilityStorefrontRead  = model.CapabilityStorefrontRead
	CapabilityStorefrontWrite = model.CapabilityStorefrontWrite
	CapabilityProductsRead    = model.CapabilityProductsRead
	CapabilityProductsWrite   = model.CapabilityProductsWrite
	CapabilityProductsPublish = model.CapabilityProductsPublish
	CapabilityProductsDelete  = model.CapabilityProductsDelete
	CapabilityPostsRead       = model.CapabilityPostsRead
	CapabilityMediaUpload     = model.CapabilityMediaUpload
	CapabilityPostsWrite      = model.CapabilityPostsWrite
	CapabilityPostsPublish    = model.CapabilityPostsPublish
	CapabilityPostsDelete     = model.CapabilityPostsDelete
	CapabilityOrdersRead      = model.CapabilityOrdersRead
	CapabilityOrdersFulfill   = model.CapabilityOrdersFulfill
	CapabilityOrdersRefund    = model.CapabilityOrdersRefund
)

const (
	ReasonSellerRequest       = model.ReasonSellerRequest
	ReasonPlatformMaintenance = model.ReasonPlatformMaintenance
	ReasonContentGovernance   = model.ReasonContentGovernance
)

const (
	DelegationActive  = model.DelegationActive
	DelegationExpired = model.DelegationExpired
	DelegationRevoked = model.DelegationRevoked
)

const (
	AuthorizationContract       = model.AuthorizationContract
	AuthorizationTicket         = model.AuthorizationTicket
	AuthorizationPlatformPolicy = model.AuthorizationPlatformPolicy
)

const (
	AuthorizationGrant     = model.AuthorizationGrant
	AuthorizationReinstate = model.AuthorizationReinstate
	AuthorizationUpdate    = model.AuthorizationUpdate
	AuthorizationRevoke    = model.AuthorizationRevoke
)

const (
	AuthorizationAny         = model.AuthorizationAny
	AuthorizationEffective   = model.AuthorizationEffective
	AuthorizationIneffective = model.AuthorizationIneffective
)

const (
	GrantCreated    = model.GrantCreated
	GrantReinstated = model.GrantReinstated
)

const (
	AuditStorefrontUpdate      = model.AuditStorefrontUpdate
	AuditProductCreate         = model.AuditProductCreate
	AuditProductUpdate         = model.AuditProductUpdate
	AuditProductPublish        = model.AuditProductPublish
	AuditProductUnpublish      = model.AuditProductUnpublish
	AuditProductBatchUnpublish = model.AuditProductBatchUnpublish
	AuditProductDelete         = model.AuditProductDelete
	AuditProductStockAdjust    = model.AuditProductStockAdjust
	AuditProductStockSet       = model.AuditProductStockSet
	AuditProductDraft          = model.AuditProductDraft
	AuditPostCreate            = model.AuditPostCreate
	AuditPostUpdate            = model.AuditPostUpdate
	AuditPostPublish           = model.AuditPostPublish
	AuditPostUnpublish         = model.AuditPostUnpublish
	AuditPostSchedule          = model.AuditPostSchedule
	AuditPostScheduleCancel    = model.AuditPostScheduleCancel
	AuditPostDelete            = model.AuditPostDelete
	AuditOrderPIIReveal        = model.AuditOrderPIIReveal
	AuditOrderShip             = model.AuditOrderShip
	AuditOrderCancel           = model.AuditOrderCancel
	AuditOrderRefund           = model.AuditOrderRefund
	AuditStorefrontRead        = model.AuditStorefrontRead
	AuditProductRead           = model.AuditProductRead
	AuditPostRead              = model.AuditPostRead
	AuditMediaUpload           = model.AuditMediaUpload
	AuditOrderRead             = model.AuditOrderRead
)

const (
	RiskLow    = model.RiskLow
	RiskMedium = model.RiskMedium
	RiskHigh   = model.RiskHigh
)

const (
	AuditSucceeded = model.AuditSucceeded
	AuditFailed    = model.AuditFailed
)

const (
	AuditInteractive = model.AuditInteractive
	AuditScheduled   = model.AuditScheduled
)

const (
	ResourceStorefront = model.ResourceStorefront
	ResourceProduct    = model.ResourceProduct
	ResourcePost       = model.ResourcePost
	ResourceMedia      = model.ResourceMedia
	ResourceOrder      = model.ResourceOrder
)

const DelegationMaxBatch = model.DelegationMaxBatch
const DelegationTTL = model.DelegationTTL
const DelegationIdleTimeout = model.DelegationIdleTimeout

type PageKey[I any] = model.PageKey[I]

const AuditReplayed = model.AuditReplayed

func Capabilities() []Capability { return model.Capabilities() }

func AuditResourceTypes() []AuditResourceType {
	return []AuditResourceType{ResourceStorefront, ResourceProduct, ResourcePost, ResourceOrder, ResourceMedia}
}

func AuditResults() []AuditResult {
	return []AuditResult{AuditSucceeded, AuditFailed, AuditReplayed}
}

func RiskLevels() []RiskLevel { return []RiskLevel{RiskLow, RiskMedium, RiskHigh} }

func AuditOrigins() []AuditOrigin { return []AuditOrigin{AuditInteractive, AuditScheduled} }

func DelegationReasons() []DelegationReason {
	return []DelegationReason{ReasonSellerRequest, ReasonPlatformMaintenance, ReasonContentGovernance}
}

func AuthorizationSources() []AuthorizationSource {
	return []AuthorizationSource{AuthorizationContract, AuthorizationTicket, AuthorizationPlatformPolicy}
}

func AuthorizationActions() []AuthorizationAction {
	return []AuthorizationAction{AuthorizationGrant, AuthorizationReinstate, AuthorizationUpdate, AuthorizationRevoke}
}

const RevokeReasonAuthorizationRevoked = model.RevokeReasonAuthorizationRevoked
const RevokeReasonAdminRoleRevoked = model.RevokeReasonAdminRoleRevoked

const DenialActorBusy = model.DenialActorBusy
const DenialAdminNotAllowlisted = model.DenialAdminNotAllowlisted
const DenialAdminRequired = model.DenialAdminRequired
const DenialAuthorizationAlreadyActive = model.DenialAuthorizationAlreadyActive
const DenialAuthorizationNotFound = model.DenialAuthorizationNotFound
const DenialAuthorizationRevoked = model.DenialAuthorizationRevoked
const DenialCapabilityDenied = model.DenialCapabilityDenied
const DenialInvalidCommand = model.DenialInvalidCommand
const DenialSessionExpired = model.DenialSessionExpired
const DenialSessionNotFound = model.DenialSessionNotFound
const DenialSessionRevoked = model.DenialSessionRevoked
const DenialStoreBusy = model.DenialStoreBusy
const DenialStoreNotDelegable = model.DenialStoreNotDelegable
const DenialStoreNotOperable = model.DenialStoreNotOperable
const DenialStoreClosed = model.DenialStoreClosed

func DenialCodes() map[DelegationDenial]string { return model.DenialCodes() }

func DenySessionNotFound(ctx context.Context) error { return model.SessionNotFound(ctx) }

func DenialOfCode(code string) (DelegationDenial, bool) { return model.DenialOfCode(code) }

const FailureReasonInternal = model.FailureReasonInternal

func IsDelegationDenial(err error) bool {
	_, ok := model.DelegationDenialOf(err)
	return ok
}

func (m *Module) DelegationAuthorizations(ctx context.Context, in ListDelegationAuthorizationsInput) (DelegationAuthorizationPage, error) {
	return m.authorization.DelegationAuthorizations(ctx, in)
}

func (m *Module) DelegationAuthorizationOfStore(ctx context.Context, adminID ids.AdminID, storeID ids.StoreID) (DelegationAuthorizationPanel, error) {
	return m.authorization.DelegationAuthorizationOfStore(ctx, adminID, storeID)
}

func (m *Module) GrantDelegationAuthorization(ctx context.Context, in DelegationAuthorizationChange) (GrantedAuthorization, error) {
	return m.authorization.GrantDelegationAuthorization(ctx, in)
}

func (m *Module) UpdateDelegationAuthorization(ctx context.Context, in DelegationAuthorizationChange) (DelegationAuthorization, error) {
	return m.authorization.UpdateDelegationAuthorization(ctx, in)
}

func (m *Module) RevokeDelegationAuthorization(ctx context.Context, in DelegationAuthorizationRevocation) (RevokedAuthorization, error) {
	return m.authorization.RevokeDelegationAuthorization(ctx, in)
}

func (m *Module) DelegationAuthorizationHistory(ctx context.Context, in DelegationAuthorizationHistoryInput) (AuthorizationHistoryPage, error) {
	return m.authorization.DelegationAuthorizationHistory(ctx, in)
}

func (m *Module) DelegationSessionSummary(ctx context.Context, id ids.DelegationSessionID) (DelegationSummary, error) {
	return m.session.DelegationSessionSummary(ctx, id)
}

func (m *Module) DelegationSessions(ctx context.Context, f DelegationSessionFilter, p DelegationPaging[ids.DelegationSessionID]) (DelegationSessionPage, error) {
	return m.session.DelegationSessions(ctx, f, p)
}

func (m *Module) DelegationPreflight(ctx context.Context, in DelegationPreflightInput) (DelegationPreflight, error) {
	return m.session.DelegationPreflight(ctx, in)
}

func (m *Module) StartDelegation(ctx context.Context, in StartDelegationInput) (StartedDelegation, error) {
	return m.session.StartDelegation(ctx, in)
}

func (m *Module) OwnDelegationSession(ctx context.Context, sessionID ids.DelegationSessionID, adminID ids.AdminID) (DelegationSession, error) {
	return m.session.OwnSession(ctx, sessionID, adminID)
}

func (m *Module) EndOwnDelegationSession(ctx context.Context, sessionID ids.DelegationSessionID, adminID ids.AdminID) (DelegationSession, error) {
	return m.session.EndOwnSession(ctx, sessionID, adminID)
}

func (m *Module) TouchDelegation(ctx context.Context, sessionID ids.DelegationSessionID) error {
	return m.session.TouchDelegation(ctx, sessionID)
}

func (m *Module) RevokeDelegation(ctx context.Context, in RevokeDelegationInput) (DelegationSession, error) {
	return m.session.RevokeDelegation(ctx, in)
}

func (m *Module) DelegationAuditLogs(ctx context.Context, f AuditLogFilter, p DelegationPaging[ids.AdminAuditLogID]) (AuditLogPage, error) {
	return m.audit.DelegationAuditLogs(ctx, f, p)
}

func (m *Module) OnAdminRoleRevoked(ctx context.Context, e identity.AdminRoleRevoked) error {
	return m.session.OnAdminRoleRevoked(ctx, e)
}

func (m *Module) EndDelegationsOfAdmin(ctx context.Context, adminID ids.AdminID) error {
	return m.session.EndDelegationsOfAdmin(ctx, adminID)
}

func (m *Module) OnStoreSuspended(ctx context.Context, e seller.StoreSuspended) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) OnStoreClosing(ctx context.Context, e seller.StoreClosing) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) storeNotDelegable(ctx context.Context, storeID ids.StoreID) error {
	if err := m.cancelStoreSchedules(ctx, storeID); err != nil {
		return err
	}
	return m.session.EndDelegationsOfStore(ctx, storeID)
}

func (m *Module) OnPostPublished(ctx context.Context, e social.PostPublished) error {
	if e.Actor != nil {
		return m.recordPostWriteBy(ctx, postPublishWrite, e.Actor, e.PostID, e.StoreID, e.Preview, e.Version)
	}
	if e.Origin != social.OriginScheduled || e.ScheduledBy.Kind != social.ScheduleByDelegation {
		return nil
	}
	sessionID, ok := parseSessionRef(e.ScheduledBy.Ref)
	if !ok {
		return fmt.Errorf("delegation：排程 %s 的發起者 ref %q 不是代行 session ID", e.ScheduleID, e.ScheduledBy.Ref)
	}
	return m.audit.RecordScheduledPublish(ctx, model.ScheduledPublishAuditInput{
		SessionID: sessionID, ScheduleID: e.ScheduleID, PostID: e.PostID, Preview: e.Preview,
	})
}

func parseSessionRef(ref string) (ids.DelegationSessionID, bool) {
	id, err := ids.Parse[ids.DelegationSessionID](ref)
	if err != nil || len(ref) != 36 {
		return ids.DelegationSessionID{}, false
	}
	return id, true
}

type StartAuditDetail struct {
	Reason     DelegationReason
	TTLSeconds int32
}

type AuthorizationAuditDetail struct {
	Source       AuthorizationSource
	Capabilities int
}

type AdminAction struct {
	AdminID       ids.AdminID
	Action        string
	TargetType    string
	TargetID      string
	Start         *StartAuditDetail
	Authorization *AuthorizationAuditDetail
}

func (m *Module) RecordAdminAction(ctx context.Context, a AdminAction) error {
	var detail map[string]any
	switch {
	case a.Start != nil:
		detail = map[string]any{"reason": string(a.Start.Reason), "ttl_seconds": a.Start.TTLSeconds}
	case a.Authorization != nil:
		detail = map[string]any{"source": string(a.Authorization.Source), "capabilities": a.Authorization.Capabilities}
	}
	return m.adminAudit.Record(ctx, adminaudit.Entry{
		Actor: adminaudit.Actor{AdminID: a.AdminID, Action: a.Action}, TargetType: a.TargetType, TargetID: a.TargetID, Detail: detail,
	})
}

func newAdminAudit(d ports) *adminaudit.Log {
	if d.DB == nil || d.Now == nil {
		return nil
	}
	return adminaudit.New(d.DB, d.Now)
}

func MissingCapabilityDependencies(caps []Capability) []Capability {
	return model.MissingCapabilityDependencies(caps)
}
