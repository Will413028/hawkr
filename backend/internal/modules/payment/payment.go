package payment

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/account"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/charge"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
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
	Jobs   *jobs.Client
	Inbox  *inbox.Inbox

	Audit    *adminaudit.Log
	Provider *Provider
	Identity *identity.Module
	Now      func() time.Time
	Logger   *slog.Logger

	Charge       *ChargeProvider
	Preservation *preservation.Module
}

type ports struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer
	Inbox  *inbox.Inbox

	Audit    *adminaudit.Log
	Provider account.Provider
	Identity account.Identity
	Now      func() time.Time
	Logger   *slog.Logger

	Charge       charge.Provider
	Preservation *preservation.Module
}

type Module struct {
	accounts *account.Service
	charges  *charge.Service
}

func New(d Deps) *Module {
	required.Deps("payment.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Inbox": d.Inbox == nil, "Audit": d.Audit == nil, "Identity": d.Identity == nil, "Now": d.Now == nil, "Logger": d.Logger == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Inbox: d.Inbox, Audit: d.Audit, Now: d.Now, Logger: d.Logger, Jobs: d.Jobs, Identity: d.Identity,
		Provider: account.ProviderOf(d.Provider), Charge: charge.ProviderOf(d.Charge),
	}
}

func newModule(d ports) *Module {
	m := &Module{}
	m.charges = charge.New(charge.Deps{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Inbox: d.Inbox, Provider: d.Charge, Audit: d.Audit, Now: d.Now, Logger: d.Logger,
	})
	m.accounts = account.New(account.Deps{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Inbox: d.Inbox, Audit: d.Audit, Provider: d.Provider, Identity: d.Identity, Now: d.Now, Logger: d.Logger,
		OnTransfersActivated: m.charges.RequeueStoreOrders,
		Gate:                 retention.NewStoreGate(d.Preservation, account.StoreAccounts(d.DB)),
	})
	return m
}

type Snapshot = account.Snapshot

const ReasonClosed = account.ReasonClosed

const MaxPaymentOrders = charge.MaxPaymentOrders

type CapabilityState = account.CapabilityState

const (
	CapabilityActive      = account.CapabilityActive
	CapabilityPending     = account.CapabilityPending
	CapabilityRestricted  = account.CapabilityRestricted
	CapabilityRejected    = account.CapabilityRejected
	CapabilityUnsupported = account.CapabilityUnsupported
	CapabilityUnknown     = account.CapabilityUnknown
)

type Resolution = account.Resolution

const (
	ResolutionSellerAction   = account.ResolutionSellerAction
	ResolutionPlatformAction = account.ResolutionPlatformAction
	ResolutionNone           = account.ResolutionNone
	ResolutionUnknown        = account.ResolutionUnknown
)

type StatusDetail = account.StatusDetail

type Capabilities = account.Capabilities

type Event = account.Event

type AcquireInput = account.AcquireInput

type ConfigureInput = account.ConfigureInput

type SessionInput = account.SessionInput

type AccountStatus = model.PaymentAccountStatus

type RequirementCollection = model.RequirementCollection

type EmbeddedRuntime = model.EmbeddedRuntime

type Account = model.PaymentAccount

type OnboardingSession = model.OnboardingSession

type HostedSession = model.HostedSession

type StripeEmbeddedSession = model.StripeEmbeddedSession

const (
	StatusNotCreated     = model.PaymentNotCreated
	StatusUnderReview    = model.PaymentUnderReview
	StatusActionRequired = model.PaymentActionRequired
	StatusEnabled        = model.PaymentEnabled
	StatusDisabled       = model.PaymentDisabled
)

const (
	CollectionProvider     = model.CollectionProvider
	CollectionPlatform     = model.CollectionPlatform
	RuntimeStripeConnectJS = model.RuntimeStripeConnectJS
)

var ErrPermanent = account.ErrPermanent

var ErrInvalidEvent = account.ErrInvalidEvent

var ErrIgnoredEvent = account.ErrIgnoredEvent

const FakeIgnoredEventHeader = account.FakeIgnoredEventHeader

const FakeEventHeader = account.FakeEventHeader

const FakeName = account.FakeName

const EventRetention = account.EventRetention

const IdempotencyRetention = account.IdempotencyRetention

const UnresolvedDeadline = account.UnresolvedDeadline

const PurgeDeadline = account.PurgeDeadline

type Provider = account.Supplier

func NewStripe(client *stripe.Client, collection RequirementCollection, publishableKey string) (*Provider, error) {
	p, err := account.NewStripe(client, collection, publishableKey)
	if err != nil {
		return nil, err
	}
	return account.SupplierOf(p), nil
}

func NewAutoActiveFake() *Provider {
	f := account.NewFake()
	f.AutoActive = true
	return account.SupplierOf(f)
}

func AccountStatusValues() []AccountStatus { return model.PaymentAccountStatusValues() }

func EmbeddedRuntimeValues() []EmbeddedRuntime { return model.EmbeddedRuntimeValues() }

func RequirementCollectionValues() []RequirementCollection {
	return model.RequirementCollectionValues()
}

func (m *Module) Configured() bool { return m.accounts.Configured() }

func (m *Module) RequestAccount(ctx context.Context, storeID ids.StoreID, ownerAccountID ids.AccountID, now time.Time) error {
	return m.accounts.RequestAccount(ctx, storeID, ownerAccountID, now)
}

func (m *Module) Account(ctx context.Context, storeID ids.StoreID) (Account, error) {
	return m.accounts.Account(ctx, storeID)
}

func (m *Module) CreateOnboardingSession(ctx context.Context, storeID ids.StoreID, returnURL, refreshURL string, runtimes []EmbeddedRuntime) (OnboardingSession, error) {
	return m.accounts.CreateOnboardingSession(ctx, storeID, returnURL, refreshURL, runtimes)
}

func (m *Module) CreatePayoutViewSession(ctx context.Context, storeID ids.StoreID, runtimes []EmbeddedRuntime) (StripeEmbeddedSession, error) {
	return m.accounts.CreatePayoutViewSession(ctx, storeID, runtimes)
}

func (m *Module) EarningsMismatchAmounts(ctx context.Context, paymentOrderIDs []ids.PaymentOrderID) (map[ids.PaymentOrderID]EarningsMismatch, error) {
	return m.charges.EarningsMismatchAmounts(ctx, paymentOrderIDs)
}

func (m *Module) StoreBalances(ctx context.Context, storeID ids.StoreID) (StoreBalances, error) {
	return m.charges.StoreBalances(ctx, storeID)
}

func (m *Module) EarningsSummary(ctx context.Context, storeID ids.StoreID, month EarningsMonth) ([]CurrencySummary, error) {
	return m.charges.EarningsSummary(ctx, storeID, month)
}

func (m *Module) EarningsEntries(ctx context.Context, storeID ids.StoreID, pageSize int32, after *TimeCursor[ids.EarningsEntryID]) (EarningsEntryPage, error) {
	return m.charges.EarningsEntries(ctx, storeID, pageSize, after)
}

func (m *Module) PayoutTransfers(ctx context.Context, storeID ids.StoreID, pageSize int32, after *TimeCursor[uuid.UUID]) (PayoutTransferPage, error) {
	return m.charges.PayoutTransfers(ctx, storeID, pageSize, after)
}

func (m *Module) RefreshAccount(ctx context.Context, storeID ids.StoreID) (Account, error) {
	return m.accounts.Refresh(ctx, storeID)
}

type AdminActor = adminaudit.Actor

func (m *Module) RetryAccountCreate(ctx context.Context, actor AdminActor, storeID ids.StoreID, acknowledgeNoProviderAccount bool) (Account, error) {
	return m.accounts.RetryCreate(ctx, actor, storeID, acknowledgeNoProviderAccount)
}

func (m *Module) RetryAccountPurge(ctx context.Context, actor AdminActor, storeID ids.StoreID) (Account, error) {
	return m.accounts.RetryPurge(ctx, actor, storeID)
}

func (m *Module) DeleteAccountMapping(ctx context.Context, actor AdminActor, storeID ids.StoreID) error {
	return m.accounts.DeleteMapping(ctx, actor, storeID)
}

func (m *Module) ReceiveEvent(ctx context.Context, header http.Header, body []byte) error {
	return m.accounts.ReceiveEvent(ctx, header, body)
}

func (m *Module) ForgetOwners(ctx context.Context, storeIDs []ids.StoreID) error {
	return m.accounts.ForgetOwners(ctx, storeIDs)
}

func (m *Module) EnsureAccount(ctx context.Context, storeID ids.StoreID, finalAttempt bool) error {
	return m.accounts.Ensure(ctx, storeID, finalAttempt)
}

func (m *Module) SyncAccount(ctx context.Context, storeID ids.StoreID) (again bool, err error) {
	return m.accounts.Sync(ctx, storeID)
}

func (m *Module) SyncAccountUnlessFresh(ctx context.Context, storeID ids.StoreID) error {
	return m.accounts.SyncUnlessFresh(ctx, storeID)
}

func (m *Module) SweepAccounts(ctx context.Context) (synced, ensured int, err error) {
	return m.accounts.Sweep(ctx)
}

func (m *Module) ResolveUnresolvedAccount(ctx context.Context, storeID ids.StoreID, finalAttempt bool) error {
	return m.accounts.Resolve(ctx, storeID, finalAttempt)
}

func (m *Module) ReplayUnresolvedAccount(ctx context.Context, storeID ids.StoreID, finalAttempt bool) error {
	return m.accounts.Replay(ctx, storeID, finalAttempt)
}

func (m *Module) PurgeAccount(ctx context.Context, storeID ids.StoreID, finalAttempt bool) error {
	return m.accounts.Purge(ctx, storeID, finalAttempt)
}

func (m *Module) ScanPayoutDeadlines(ctx context.Context) (published int, err error) {
	return m.accounts.ScanDeadlines(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	m.accounts.AddWorkers(workers)
	m.charges.AddWorkers(workers)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return append(m.accounts.PeriodicJobs(), m.charges.PeriodicJobs()...)
}

type ChargeProvider = charge.Supplier

type (
	ChargeDisputeSnapshot = charge.DisputeSnapshot
	ChargeDisputeStatus   = charge.DisputeStatus
	ChargeDisputeDebit    = charge.DisputeDebit
)

const (
	ChargeDisputeWarningNeedsResponse = charge.DisputeWarningNeedsResponse
	ChargeDisputeWarningClosed        = charge.DisputeWarningClosed
	ChargeDisputeNeedsResponse        = charge.DisputeNeedsResponse
	ChargeDisputeUnderReview          = charge.DisputeUnderReview
	ChargeDisputeAppealNeedsResponse  = charge.DisputeAppealNeedsResponse
	ChargeDisputeWon                  = charge.DisputeWon
	ChargeDisputeLost                 = charge.DisputeLost
	ChargeDisputePrevented            = charge.DisputePrevented
)

func NewChargeStripe(client *stripe.Client) (*ChargeProvider, error) {
	p, err := charge.NewStripe(client)
	if err != nil {
		return nil, err
	}
	return charge.SupplierOf(p), nil
}

const ChargeStripeName = charge.StripeName

const ChargeFakeName = charge.FakeName

const ChargeFakeEventHeader = charge.FakeEventHeader

const ChargeFakeIgnoredEventHeader = charge.FakeIgnoredEventHeader

type PaymentOrder = charge.Order

type PaymentSnapshot = charge.Snapshot

type PaymentState = charge.State

const (
	PaymentStateAwaitingPayment = charge.StateAwaitingPayment
	PaymentStateProcessing      = charge.StateProcessing
	PaymentStateSucceeded       = charge.StateSucceeded
	PaymentStateCanceled        = charge.StateCanceled
	PaymentStateUnknown         = charge.StateUnknown
)

type Payment = model.Payment

type PaymentOrderReceivable = model.PaymentOrder

type OrderPayment = model.OrderPayment

type PaymentStatus = model.PaymentStatus

const (
	PaymentCreating        = model.PaymentCreating
	PaymentAwaitingPayment = model.PaymentAwaitingPayment
	PaymentProcessing      = model.PaymentProcessing
	PaymentSucceeded       = model.PaymentSucceeded
	PaymentCanceled        = model.PaymentCanceled
	PaymentCreateFailed    = model.PaymentCreateFailed
	PaymentAnomaly         = model.PaymentAnomaly
)

type (
	ChargeTransferInput    = charge.TransferInput
	ChargeTransferSnapshot = charge.TransferSnapshot
)

type (
	ChargeReversalInput    = charge.ReversalInput
	ChargeReversalSnapshot = charge.ReversalSnapshot
)

type (
	PaymentMovement       = model.Movement
	PaymentMovementKind   = model.MovementKind
	PaymentMovementStatus = model.MovementStatus
	SettleBlockedReason   = model.SettleBlockedReason
	SettlementRelease     = model.SettlementRelease
)

const (
	MovementTransfer  = model.MovementTransfer
	MovementReversal  = model.MovementReversal
	MovementCalling   = model.MovementCalling
	MovementSucceeded = model.MovementSucceeded
	MovementFailed    = model.MovementFailed
	MovementAnomaly   = model.MovementAnomaly

	SettleFactsPending      = model.SettleFactsPending
	SettleAccountInactive   = model.SettleAccountInactive
	SettleProviderRefused   = model.SettleProviderRefused
	SettlePlatformBalance   = model.SettlePlatformBalance
	SettleProviderThrottled = model.SettleProviderThrottled
	SettleReconcileError    = model.SettleReconcileError
	SettleSourceCapacity    = model.SettleSourceCapacity
)

var ErrChargeRetryableRefusal = charge.ErrRetryableRefusal

var (
	ErrChargeThrottled       = charge.ErrThrottled
	ErrChargePlatformBalance = charge.ErrPlatformBalance
)

type ChargeRefusalError = charge.RefusalError

const (
	SettleRetryBase        = charge.RetryBackoffBase
	SettleRetryMax         = charge.RetryBackoffMax
	SettleWaitingListAfter = charge.WaitingListAfter
)

type (
	AnomalyKind    = model.AnomalyKind
	AnomalyOutcome = model.AnomalyOutcome

	AnomalyResolutionReason = model.AnomalyResolutionReason
)

const (
	AnomalyPayment   = model.AnomalyPayment
	AnomalyMovement  = model.AnomalyMovement
	AnomalyRefund    = model.AnomalyRefund
	AnomalySucceeded = model.AnomalySucceeded
	AnomalyFailed    = model.AnomalyFailed

	ResolutionProviderExecutedNotRecorded = model.ResolutionProviderExecutedNotRecorded
	ResolutionProviderNotExecuted         = model.ResolutionProviderNotExecuted
	ResolutionDuplicate                   = model.ResolutionDuplicate
	ResolutionOther                       = model.ResolutionOther
)

const AnomalyResolutionNoteMaxRunes = model.ResolutionNoteMaxRunes

func AnomalyResolutionReasonValues() []AnomalyResolutionReason {
	return model.AnomalyResolutionReasonValues()
}

func (m *Module) ResolveAnomaly(ctx context.Context, actor AdminActor, kind AnomalyKind, id uuid.UUID, outcome AnomalyOutcome, reason AnomalyResolutionReason, note, evidence string) error {
	return m.charges.ResolveAnomaly(ctx, actor, kind, id, outcome, reason, note, evidence)
}

var ErrChargePermanent = charge.ErrPermanent

var ErrChargeInvalidEvent = charge.ErrInvalidEvent

var ErrChargeIgnoredEvent = charge.ErrIgnoredEvent

const PaymentResendWindow = charge.ResendWindow

const PaymentNotFoundAfter = charge.NotFoundAfter

const PaymentListClockSkew = charge.ListClockSkew

func TransferGroupOf(paymentID ids.PaymentID) string { return charge.TransferGroupOf(paymentID) }

const PaymentLookupFailureLimit = charge.LookupFailureLimit

const PaymentIdempotencyRetention = charge.IdempotencyRetention

func (m *Module) ChargeConfigured() bool { return m.charges.Configured() }

func (m *Module) CreatePayment(ctx context.Context, buyerID ids.BuyerID, orders []PaymentOrder) (Payment, error) {
	return m.charges.CreatePayment(ctx, buyerID, orders)
}

func (m *Module) GetPayment(ctx context.Context, buyerID ids.BuyerID, orderNo string) (Payment, error) {
	return m.charges.GetPayment(ctx, buyerID, orderNo)
}

func (m *Module) ReceivePaymentEvent(ctx context.Context, header http.Header, body []byte) error {
	return m.charges.ReceiveEvent(ctx, header, body)
}

func (m *Module) CreatePaymentIntent(ctx context.Context, paymentID ids.PaymentID, finalAttempt bool) error {
	return m.charges.Create(ctx, paymentID, finalAttempt)
}

func (m *Module) SyncPayment(ctx context.Context, paymentID ids.PaymentID) (again bool, err error) {
	return m.charges.Sync(ctx, paymentID)
}

func (m *Module) SyncPaymentJob(ctx context.Context, paymentID ids.PaymentID) (time.Duration, error) {
	return m.charges.SyncJob(ctx, paymentID)
}

func (m *Module) RefundSettlementWait(ctx context.Context, refundID ids.RefundID) (time.Duration, error) {
	return m.charges.RefundSettlementWait(ctx, refundID)
}

func (m *Module) PaymentSettlementWait(ctx context.Context, paymentID ids.PaymentID) (time.Duration, error) {
	return m.charges.SettlementWait(ctx, paymentID)
}

func (m *Module) CancelPaymentAttempt(ctx context.Context, attemptID ids.PaymentAttemptID) error {
	return m.charges.CancelAttempt(ctx, attemptID)
}

type ExcessPaid = model.ExcessPaid

func (m *Module) ExcessPaidPayments(ctx context.Context, afterID ids.PaymentAttemptID, limit int32) ([]ExcessPaid, error) {
	return m.charges.ExcessPaid(ctx, afterID, limit)
}

func (m *Module) SweepPayments(ctx context.Context) (created, synced int, err error) {
	return m.charges.Sweep(ctx)
}

func (m *Module) ReleaseOrderSettlement(ctx context.Context, orderNo string) (SettlementRelease, error) {
	return m.charges.ReleaseOrderSettlement(ctx, orderNo)
}

func (m *Module) SendMovement(ctx context.Context, movementID ids.MovementID, finalAttempt bool) error {
	return m.charges.SendMovement(ctx, movementID, finalAttempt)
}

func (m *Module) RunSettle(ctx context.Context) error { return m.charges.RunSettle(ctx) }

func (m *Module) RetryOrderSettlement(ctx context.Context, actor AdminActor, paymentOrderID ids.PaymentOrderID, note string) error {
	return m.charges.RetryOrderSettlement(ctx, actor, paymentOrderID, note)
}

func (m *Module) OrdersWaitingForAccount(ctx context.Context, storeID ids.StoreID) (int64, error) {
	return m.charges.OrdersWaitingForAccount(ctx, storeID)
}

type (
	RefundRequest = model.RefundRequest
	PaymentRefund = model.Refund
)

type PaymentRefundStatus = model.RefundStatus

const (
	RefundPending   = model.RefundPending
	RefundRefunding = model.RefundRefunding
	RefundSucceeded = model.RefundSucceeded
	RefundAnomaly   = model.RefundAnomaly

	RefundNeedsAction        = model.RefundNeedsAction
	RefundRefundedExternally = model.RefundRefundedExternally
	RefundRecoveredByDispute = model.RefundRecoveredByDispute
	RefundWaived             = model.RefundWaived
)

type (
	ChargeRefundInput    = charge.RefundInput
	ChargeRefundSnapshot = charge.RefundSnapshot
	ChargeRefundState    = charge.RefundState
)

const (
	ChargeRefundPending   = charge.RefundPending
	ChargeRefundSucceeded = charge.RefundSucceeded
	ChargeRefundFailed    = charge.RefundFailed
	ChargeRefundUnknown   = charge.RefundUnknown
)

type OrderDisputes = model.OrderDisputes

type (
	DisputeAllocation = model.DisputeAllocation
	DisputeFilter     = model.DisputeFilter
	DisputeOrder      = model.DisputeOrder
	DisputeOutcome    = model.DisputeOutcome
	SellerDispute     = model.SellerDispute
	DisputeRecord     = model.DisputeRecord
	DisputeRecordPage = model.DisputeRecordPage
)

const (
	DisputeAllocationAuto   = model.DisputeAllocationAuto
	DisputeAllocationManual = model.DisputeAllocationManual

	DisputeOutcomeOpen   = model.DisputeOutcomeOpen
	DisputeOutcomeWon    = model.DisputeOutcomeWon
	DisputeOutcomeLost   = model.DisputeOutcomeLost
	DisputeOutcomeClosed = model.DisputeOutcomeClosed
)

type OrderRefundClosure = model.OrderRefundClosure

func (m *Module) RefundClosureByOrderNos(ctx context.Context, orderNos []string) ([]OrderRefundClosure, error) {
	return m.charges.RefundClosureByOrderNos(ctx, orderNos)
}

func (m *Module) SyncPaymentDispute(ctx context.Context, externalDisputeID string) (again bool, err error) {
	return m.charges.SyncDispute(ctx, externalDisputeID)
}

func (m *Module) SweepPaymentDisputes(ctx context.Context) (queued int, err error) {
	return m.charges.SweepDisputes(ctx)
}

func (m *Module) ListDisputes(ctx context.Context, f DisputeFilter, after *RecordCursor[ids.DisputeID], size int32) (DisputeRecordPage, error) {
	return m.charges.ListDisputes(ctx, f, after, size)
}

func (m *Module) AssignDispute(ctx context.Context, actor adminaudit.Actor, disputeID ids.DisputeID, paymentOrderID ids.PaymentOrderID, reason string) error {
	return m.charges.AssignDispute(ctx, actor, disputeID, paymentOrderID, reason)
}

func (m *Module) SetDisputeAbsorbed(ctx context.Context, actor adminaudit.Actor, disputeID ids.DisputeID, absorbed bool, reason string) error {
	return m.charges.SetDisputeAbsorbed(ctx, actor, disputeID, absorbed, reason)
}

func (m *Module) DisputesByOrderNos(ctx context.Context, orderNos []string) ([]OrderDisputes, error) {
	return m.charges.DisputesByOrderNos(ctx, orderNos)
}

func (m *Module) CreatePaymentRefund(ctx context.Context, in RefundRequest) (PaymentRefund, error) {
	return m.charges.CreateRefund(ctx, in)
}

func (m *Module) RefundPayment(ctx context.Context, refundID ids.RefundID, finalAttempt bool) error {
	return m.charges.Refund(ctx, refundID, finalAttempt)
}

type DuplicateResolution = model.DuplicateResolution

const (
	DuplicateRecovered = model.DuplicateRecovered
	DuplicateAbsorbed  = model.DuplicateAbsorbed
)

func (m *Module) RetryRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, confirmedAtProvider bool, note string) error {
	return m.charges.RetryRefund(ctx, actor, refundID, confirmedAtProvider, note)
}

func (m *Module) RecordExternalRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, transferredOn time.Time, reference string) error {
	return m.charges.RecordExternalRefund(ctx, actor, refundID, transferredOn, reference)
}

func (m *Module) RecordDisputeRecovery(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, externalDisputeID string) error {
	return m.charges.RecordDisputeRecovery(ctx, actor, refundID, externalDisputeID)
}

func (m *Module) WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, reason string) error {
	return m.charges.WaiveRefund(ctx, actor, refundID, reason)
}

func (m *Module) ResolveDuplicateRefund(ctx context.Context, actor adminaudit.Actor, duplicateID ids.RefundDuplicateID, resolution DuplicateResolution, note string) error {
	return m.charges.ResolveDuplicateRefund(ctx, actor, duplicateID, resolution, note)
}

func (m *Module) SyncPaymentRefund(ctx context.Context, refundID ids.RefundID) (again bool, err error) {
	return m.charges.SyncRefund(ctx, refundID)
}

func (m *Module) AdoptPaymentRefund(ctx context.Context, externalID string) error {
	return m.charges.AdoptRefund(ctx, externalID)
}

func (m *Module) PaymentByOrderNo(ctx context.Context, orderNo string) (OrderPayment, error) {
	return m.charges.PaymentByOrderNo(ctx, orderNo)
}

func (m *Module) PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]OrderPayment, error) {
	return m.charges.PaymentsByOrderNos(ctx, orderNos)
}

func (m *Module) RefundByRequestKey(ctx context.Context, requestKey string) (PaymentRefund, error) {
	return m.charges.RefundByRequestKey(ctx, requestKey)
}

func (m *Module) RefundByID(ctx context.Context, refundID ids.RefundID) (PaymentRefund, error) {
	return m.charges.RefundByID(ctx, refundID)
}

func (m *Module) ListPaymentRefundDuplicates(ctx context.Context, orderNo string, after *RecordCursor[ids.RefundDuplicateID], size int32) (RefundDuplicatePage, error) {
	return m.charges.ListRefundDuplicates(ctx, orderNo, after, size)
}

func (m *Module) RefundsByRequestKeys(ctx context.Context, requestKeys []string) ([]PaymentRefund, error) {
	return m.charges.RefundsByRequestKeys(ctx, requestKeys)
}

func (m *Module) LatestRefundsByOrderNos(ctx context.Context, orderNos []string) ([]PaymentRefund, error) {
	return m.charges.LatestRefundsByOrderNos(ctx, orderNos)
}

func (m *Module) CloseOrderPayment(ctx context.Context, orderNo string) (bool, error) {
	return m.charges.CloseForOrder(ctx, orderNo)
}

func (m *Module) CloseOrderPaymentAttempt(ctx context.Context, paymentID ids.PaymentID) error {
	return m.charges.Close(ctx, paymentID)
}

type (
	RecordCursor[I comparable] = model.RecordCursor[I]
	PaymentRecord              = model.PaymentRecord
	PaymentFilter              = model.PaymentFilter
	PaymentRecordPage          = model.PaymentRecordPage
	MovementRecord             = model.MovementRecord
	MovementFilter             = model.MovementFilter
	MovementRecordPage         = model.MovementRecordPage
	ExternalPayout             = model.ExternalPayout
	BlockedSettlement          = model.BlockedSettlement
	BlockedSettlementFilter    = model.BlockedSettlementFilter
	BlockedSettlementPage      = model.BlockedSettlementPage
	BlockedCursor              = model.BlockedCursor
	RefundRecord               = model.RefundRecord
	RefundFilter               = model.RefundFilter
	RefundRecordPage           = model.RefundRecordPage
	RefundDuplicateRecord      = model.RefundDuplicateRecord
	RefundDuplicatePage        = model.RefundDuplicatePage
)

func (m *Module) ListPayments(ctx context.Context, f PaymentFilter, after *RecordCursor[ids.PaymentID], size int32) (PaymentRecordPage, error) {
	return m.charges.ListPayments(ctx, f, after, size)
}

func (m *Module) ListPaymentMovements(ctx context.Context, f MovementFilter, after *RecordCursor[ids.MovementID], size int32) (MovementRecordPage, error) {
	return m.charges.ListMovements(ctx, f, after, size)
}

func (m *Module) RecordExternalPayout(ctx context.Context, actor AdminActor, paymentOrderID ids.PaymentOrderID, in ExternalPayout) error {
	return m.charges.RecordExternalPayout(ctx, actor, paymentOrderID, in)
}

func (m *Module) StoreClosed(ctx context.Context, storeID ids.StoreID, closedAt time.Time) error {
	return m.accounts.StoreClosed(ctx, storeID, closedAt)
}

func (m *Module) StoreReopened(ctx context.Context, storeID ids.StoreID) error {
	return m.accounts.StoreReopened(ctx, storeID)
}

func (m *Module) LockStoreClosures(ctx context.Context, storeIDs []ids.StoreID) error {
	return m.accounts.LockStoreClosures(ctx, storeIDs)
}

func (m *Module) HasUnsettledPayouts(ctx context.Context, storeID ids.StoreID) (bool, error) {
	return m.accounts.HasUnsettledPayouts(ctx, storeID)
}

func (m *Module) ListBlockedSettlements(ctx context.Context, f BlockedSettlementFilter, after *BlockedCursor, size int32) (BlockedSettlementPage, error) {
	return m.charges.ListBlockedSettlements(ctx, f, after, size)
}

func (m *Module) ListPaymentRefunds(ctx context.Context, f RefundFilter, after *RecordCursor[ids.RefundID], size int32) (RefundRecordPage, error) {
	return m.charges.ListRefunds(ctx, f, after, size)
}

type (
	OrderEarnings            = model.OrderEarnings
	EarningsMismatch         = model.EarningsMismatch
	StoreBalances            = model.StoreBalances
	CurrencyBalance          = model.CurrencyBalance
	HoldAmount               = model.HoldAmount
	EarningsHoldReason       = model.EarningsHoldReason
	EarningsMonth            = model.EarningsMonth
	CurrencySummary          = model.CurrencySummary
	TimeCursor[I comparable] = model.TimeCursor[I]
	EarningsEntry            = model.EarningsEntry
	EarningsEntryPage        = model.EarningsEntryPage
	PayoutTransfer           = model.PayoutTransfer
	PayoutTransferPage       = model.PayoutTransferPage
	EarningsSource           = model.EarningsSource
	EarningsEntryKind        = model.EarningsEntryKind
	PayoutTransferKind       = model.PayoutTransferKind
)

func (m *Module) OrderEarnings(ctx context.Context, storeID ids.StoreID, orderNo string) (OrderEarnings, error) {
	return m.charges.OrderEarnings(ctx, storeID, orderNo)
}

func PaymentStatusValues() []PaymentStatus { return model.PaymentStatusValues() }

func DisputeOutcomeValues() []DisputeOutcome { return model.DisputeOutcomeValues() }

func PaymentRefundStatusValues() []PaymentRefundStatus { return model.RefundStatusValues() }

func PaymentMovementStatusValues() []PaymentMovementStatus { return model.MovementStatusValues() }

func PaymentMovementKindValues() []PaymentMovementKind { return model.MovementKindValues() }

func SettleBlockedReasonValues() []SettleBlockedReason { return model.SettleBlockedReasonValues() }

func EarningsHoldReasonValues() []EarningsHoldReason { return model.EarningsHoldReasonValues() }

func EarningsSourceValues() []EarningsSource { return model.EarningsSourceValues() }

func EarningsEntryKindValues() []EarningsEntryKind { return model.EarningsEntryKindValues() }

func PayoutTransferKindValues() []PayoutTransferKind { return model.PayoutTransferKindValues() }

const (
	EarningsSourceCapture = model.EarningsSourceCapture
)
