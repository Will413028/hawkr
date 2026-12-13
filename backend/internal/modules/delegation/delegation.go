package delegation

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/audit"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/authorization"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/session"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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

type Seller interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Social interface {
	CancelScheduledBy(ctx context.Context, kind social.ScheduleKind, refs []string, reason social.CancelReason) ([]uuid.UUID, error)
	CancelDelegatedSchedulesOfStore(ctx context.Context, storeID int64, reason social.CancelReason) ([]uuid.UUID, error)
	PendingSchedulerRefs(ctx context.Context, kind social.ScheduleKind) ([]string, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Identity *identity.Module
	Seller   Seller
	Social   Social
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type auditor interface {
	RecordReplay(ctx context.Context, in model.OperationAuditInput) error
	SucceededOperationExists(ctx context.Context, id uuid.UUID) (bool, error)
	RecordOperation(ctx context.Context, in model.OperationAuditInput, outcome model.OperationOutcome) error
	RecordFailure(ctx context.Context, in model.FailureAuditInput) error
	DelegationAuditLogs(ctx context.Context, f model.AuditLogFilter, p model.DelegationPaging) (model.AuditLogPage, error)
	RecordDelegationAuditIntent(ctx context.Context, in model.AuditIntentInput) (model.AuditIntent, error)
	RecordDelegationAuditIntents(ctx context.Context, items []model.AuditIntentInput) ([]model.AuditIntentOutcome, error)
	ConfirmDelegationAudit(ctx context.Context, in model.AuditConfirmInput) (model.AuditLog, error)
	ConfirmDelegationAudits(ctx context.Context, items []model.AuditConfirmInput) ([]model.AuditLog, error)
	RecordScheduledPublish(ctx context.Context, in model.ScheduledPublishAuditInput) error
	StoreSessionActions(ctx context.Context, storeID, sessionID int64, p model.DelegationPaging) (model.SellerActionPage, error)
}

type Module struct {
	db                   *db.DB
	adminAudit           *adminaudit.Log
	seller               Seller
	cancelStoreSchedules func(ctx context.Context, storeID int64) error
	logger               *slog.Logger
	authorization        *authorization.Module
	audit                auditor
	session              *session.Module
	newID                func() uuid.UUID
}

func storeStateOf(s Seller) func(context.Context, int64) (model.StoreState, error) {
	return func(ctx context.Context, storeID int64) (model.StoreState, error) {
		_, out, err := readStore(ctx, s, storeID)
		return out, err
	}
}

func readStore(ctx context.Context, s Seller, storeID int64) (seller.Store, model.StoreState, error) {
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
		out.UnavailableText = seller.StoreActionUnavailableText(reasons[0], seller.StoreActionDelegate).Text
	}
	return st, out, nil
}

func New(d Deps) *Module {
	if d.Seller == nil {
		panic("delegation: missing dependency Seller")
	}
	if d.Social == nil {
		panic("delegation: missing dependency Social")
	}
	if d.Events == nil {
		panic("delegation: missing dependency Events")
	}
	if d.NewID == nil {
		panic("delegation: missing dependency NewID")
	}
	storeState := storeStateOf(d.Seller)
	s := session.New(session.Deps{
		DB: d.DB, Events: d.Events, NewID: d.NewID, Identity: d.Identity, StoreState: storeState,
		CancelSchedules: func(ctx context.Context, sessionIDs []int64) error {
			refs := make([]string, len(sessionIDs))
			for i, id := range sessionIDs {
				refs[i] = strconv.FormatInt(id, 10)
			}
			_, err := d.Social.CancelScheduledBy(ctx, social.ScheduleByDelegation, refs, social.CancelAuthorityLost)
			return err
		},
		PendingScheduleSessionIDs: func(ctx context.Context) ([]int64, error) {
			refs, err := d.Social.PendingSchedulerRefs(ctx, social.ScheduleByDelegation)
			if err != nil {
				return nil, err
			}
			ids := make([]int64, 0, len(refs))
			for _, r := range refs {
				if id, err := strconv.ParseInt(r, 10, 64); err == nil {
					ids = append(ids, id)
				}
			}
			return ids, nil
		},
		Now: d.Now, Logger: d.Logger,
	})
	auditModule := audit.New(audit.Deps{
		DB: d.DB, Events: d.Events, Session: s, NewID: d.NewID, Now: d.Now,
	})
	cancelStoreSchedules := func(ctx context.Context, storeID int64) error {
		_, err := d.Social.CancelDelegatedSchedulesOfStore(ctx, storeID, social.CancelAuthorityLost)
		return err
	}
	return &Module{
		db:                   d.DB,
		adminAudit:           newAdminAudit(d),
		cancelStoreSchedules: cancelStoreSchedules,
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

type AdminEligibilityChange = model.AdminEligibilityChange
type AuditConfirmInput = model.AuditConfirmInput
type AuditIntent = model.AuditIntent
type AuditIntentInput = model.AuditIntentInput
type AuditIntentOutcome = model.AuditIntentOutcome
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
type DelegationPaging = model.DelegationPaging
type DelegationPreflight = model.DelegationPreflight
type DelegationPreflightInput = model.DelegationPreflightInput
type DelegationReason = model.DelegationReason
type DelegationSession = model.DelegationSession
type DelegationStatus = model.DelegationStatus
type DelegationSessionFilter = model.DelegationSessionFilter
type DelegationSessionPage = model.DelegationSessionPage
type DelegationSummary = model.DelegationSummary
type DelegationTarget = model.DelegationTarget
type ListDelegationAuthorizationsInput = model.ListDelegationAuthorizationsInput
type DelegationAuthorizationHistoryInput = model.DelegationAuthorizationHistoryInput
type GrantedAuthorization = model.GrantedAuthorization
type GrantOutcome = model.GrantOutcome
type RedeemedDelegation = model.RedeemedDelegation
type RevokeDelegationInput = model.RevokeDelegationInput
type RevokedAuthorization = model.RevokedAuthorization
type StartDelegationInput = model.StartDelegationInput
type StartedDelegation = model.StartedDelegation

type IssueHandoffInput = model.IssueHandoffInput

type IssuedHandoff = model.IssuedHandoff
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
	CapabilityOrdersRead      = model.CapabilityOrdersRead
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
	AuditStorefrontLogoUpdate  = model.AuditStorefrontLogoUpdate
	AuditStorefrontCoverUpdate = model.AuditStorefrontCoverUpdate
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
	AuditOrderPIIReveal        = model.AuditOrderPIIReveal
	AuditStorefrontRead        = model.AuditStorefrontRead
	AuditProductRead           = model.AuditProductRead
	AuditPostRead              = model.AuditPostRead
	AuditMediaUpload           = model.AuditMediaUpload
	AuditOrderRead             = model.AuditOrderRead
	AuditCorrection            = model.AuditCorrection
)

const (
	RiskLow    = model.RiskLow
	RiskMedium = model.RiskMedium
	RiskHigh   = model.RiskHigh
)

const (
	AuditPending   = model.AuditPending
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

type PageKey = model.PageKey

const AuditReplayed = model.AuditReplayed

func Capabilities() []Capability { return model.Capabilities() }

func AuditResourceTypes() []AuditResourceType {
	return []AuditResourceType{ResourceStorefront, ResourceProduct, ResourcePost, ResourceOrder, ResourceMedia}
}

func AuditResults() []AuditResult {
	return []AuditResult{AuditPending, AuditSucceeded, AuditFailed, AuditReplayed}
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
const DenialAuditIntentFailed = model.DenialAuditIntentFailed
const DenialAuthorizationAlreadyActive = model.DenialAuthorizationAlreadyActive
const DenialAuthorizationNotFound = model.DenialAuthorizationNotFound
const DenialAuthorizationRevoked = model.DenialAuthorizationRevoked
const DenialCapabilityDenied = model.DenialCapabilityDenied
const DenialCredentialInvalid = model.DenialCredentialInvalid
const DenialHandoffInvalid = model.DenialHandoffInvalid
const DenialIdempotencyKeyReused = model.DenialIdempotencyKeyReused
const DenialInvalidCommand = model.DenialInvalidCommand
const DenialSessionExpired = model.DenialSessionExpired
const DenialSessionNotFound = model.DenialSessionNotFound
const DenialSessionRevoked = model.DenialSessionRevoked
const DenialStoreBusy = model.DenialStoreBusy
const DenialStoreNotDelegable = model.DenialStoreNotDelegable
const DenialStoreNotOperable = model.DenialStoreNotOperable
const DenialStoreClosed = model.DenialStoreClosed

func DenialBizCodes() map[DelegationDenial]int32 { return model.DenialBizCodes() }

func DenialCodes() map[DelegationDenial]string { return model.DenialCodes() }

func DenialOfCode(code string) (DelegationDenial, bool) { return model.DenialOfCode(code) }

const FailureReasonInternal = model.FailureReasonInternal

func DelegationDenialOf(err error) (*DelegationError, bool) { return model.DelegationDenialOf(err) }

func (m *Module) DelegationAuthorizations(ctx context.Context, in ListDelegationAuthorizationsInput) (DelegationAuthorizationPage, error) {
	return m.authorization.DelegationAuthorizations(ctx, in)
}

func (m *Module) DelegationAuthorizationOfStore(ctx context.Context, adminID, storeID int64) (DelegationAuthorizationPanel, error) {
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

func (m *Module) DelegationSessionSummary(ctx context.Context, id int64) (DelegationSummary, error) {
	return m.session.DelegationSessionSummary(ctx, id)
}

func (m *Module) DelegationSessions(ctx context.Context, f DelegationSessionFilter, p DelegationPaging) (DelegationSessionPage, error) {
	return m.session.DelegationSessions(ctx, f, p)
}

func (m *Module) DelegationPreflight(ctx context.Context, in DelegationPreflightInput) (DelegationPreflight, error) {
	return m.session.DelegationPreflight(ctx, in)
}

func (m *Module) StartDelegation(ctx context.Context, in StartDelegationInput) (StartedDelegation, error) {
	return m.session.StartDelegation(ctx, in)
}

func (m *Module) IssueDelegationHandoff(ctx context.Context, in IssueHandoffInput) (IssuedHandoff, error) {
	return m.session.IssueDelegationHandoff(ctx, in)
}

func (m *Module) RedeemDelegationHandoff(ctx context.Context, code string) (RedeemedDelegation, error) {
	return m.session.RedeemDelegationHandoff(ctx, code)
}

func (m *Module) ResolveDelegation(ctx context.Context, credential string, activity bool) (DelegationSession, error) {
	return m.session.ResolveDelegation(ctx, credential, activity)
}

func (m *Module) TouchDelegation(ctx context.Context, sessionID int64) error {
	return m.session.TouchDelegation(ctx, sessionID)
}

func (m *Module) EndDelegation(ctx context.Context, credential string) error {
	return m.session.EndDelegation(ctx, credential)
}

func (m *Module) RevokeDelegation(ctx context.Context, in RevokeDelegationInput) (DelegationSession, error) {
	return m.session.RevokeDelegation(ctx, in)
}

func (m *Module) DelegationAuditLogs(ctx context.Context, f AuditLogFilter, p DelegationPaging) (AuditLogPage, error) {
	return m.audit.DelegationAuditLogs(ctx, f, p)
}

func (m *Module) RecordDelegationAuditIntent(ctx context.Context, in AuditIntentInput) (AuditIntent, error) {
	return m.audit.RecordDelegationAuditIntent(ctx, in)
}

func (m *Module) RecordDelegationAuditIntents(ctx context.Context, items []AuditIntentInput) ([]AuditIntentOutcome, error) {
	return m.audit.RecordDelegationAuditIntents(ctx, items)
}

func (m *Module) ConfirmDelegationAudit(ctx context.Context, in AuditConfirmInput) (AuditLog, error) {
	return m.audit.ConfirmDelegationAudit(ctx, in)
}

func (m *Module) ConfirmDelegationAudits(ctx context.Context, items []AuditConfirmInput) ([]AuditLog, error) {
	return m.audit.ConfirmDelegationAudits(ctx, items)
}

func (m *Module) SetAdminEligibility(ctx context.Context, in AdminEligibilityChange) error {
	return m.session.SetAdminEligibility(ctx, in)
}

func (m *Module) OnAdminRoleRevoked(ctx context.Context, e identity.AdminRoleRevoked) error {
	return m.session.OnAdminRoleRevoked(ctx, e)
}

func (m *Module) EndDelegationsOfAdmin(ctx context.Context, adminID int64) error {
	return m.session.EndDelegationsOfAdmin(ctx, adminID)
}

func (m *Module) OnStoreSuspended(ctx context.Context, e seller.StoreSuspended) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) OnStorePendingDeletion(ctx context.Context, e seller.StorePendingDeletion) error {
	return m.storeNotDelegable(ctx, e.StoreID)
}

func (m *Module) storeNotDelegable(ctx context.Context, storeID int64) error {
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
	sessionID, err := strconv.ParseInt(e.ScheduledBy.Ref, 10, 64)
	if err != nil {
		return fmt.Errorf("delegation：排程 %s 的發起者 ref %q 不是代行 session ID：%w", e.ScheduleID, e.ScheduledBy.Ref, err)
	}
	return m.audit.RecordScheduledPublish(ctx, model.ScheduledPublishAuditInput{
		SessionID: sessionID, ScheduleID: e.ScheduleID, PostID: e.PostID, Preview: e.Preview,
	})
}

type scheduleAuthorizer struct{ session *session.Module }

func (a scheduleAuthorizer) AuthorizeScheduledPublish(ctx context.Context, p social.ScheduledPublish) error {
	sessionID, err := strconv.ParseInt(p.By.Ref, 10, 64)
	if err != nil {
		return fmt.Errorf("%w：發起者 ref %q 不是代行 session ID", social.ErrScheduleDenied, p.By.Ref)
	}
	ok, reason, err := a.session.SessionAuthority(ctx, sessionID, p.StoreID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w：%s", social.ErrScheduleDenied, reason)
	}
	return nil
}

func NewScheduleAuthorizer(d Deps) social.ScheduleAuthorizer {
	if d.Seller == nil {
		panic("delegation: missing dependency Seller")
	}
	return scheduleAuthorizer{session: session.New(session.Deps{
		DB: d.DB, Identity: d.Identity, StoreState: storeStateOf(d.Seller), Now: d.Now, Logger: d.Logger,
	})}
}

func (m *Module) RecordAdminAction(ctx context.Context, e adminaudit.Entry) error {
	return m.adminAudit.Record(ctx, e)
}

func (m *Module) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return m.db.InTx(ctx, fn)
}

func newAdminAudit(d Deps) *adminaudit.Log {
	if d.DB == nil || d.Now == nil {
		return nil
	}
	return adminaudit.New(d.DB, d.Now)
}

func MissingCapabilityDependencies(caps []Capability) []Capability {
	return model.MissingCapabilityDependencies(caps)
}
