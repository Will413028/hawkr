package seller

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/block"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/closing"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/devseed"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/governance"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/kyc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/onboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/payout"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/profile"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/shipprofile"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/views"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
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

type calendar interface {
	Load(context.Context) (*bizcalendar.Calendar, error)
}

type contentMatch interface {
	RecordMatchEvent(context.Context, db.DBTX, contentmatch.MatchEventInput) (contentmatch.MatchEvent, error)
	MatchEventsByEntryMeasure(context.Context, db.DBTX, uuid.UUID) ([]contentmatch.MatchEvent, error)
	MatchEventByID(context.Context, db.DBTX, uuid.UUID) (contentmatch.MatchEvent, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     *jobs.Client
	Identity *identity.Module

	Media  *media.Module
	KYCMAC *seal.MAC

	Payment *payment.Module

	Registry *Registry

	ProductStores ProductStores
	Now           func() time.Time
	Logger        *slog.Logger
	Calendar      *bizcalendar.Store
	ContentMatch  *contentmatch.Module
	Audit         *adminaudit.Log
}

type ports struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.ReportingEnqueuer
	Identity *identity.Module

	Media  model.Media
	KYCMAC *seal.MAC

	Parties preservation.PartyAccounts

	Payment *payment.Module

	Registry kyc.Registry

	ProductStores ProductStores
	Now           func() time.Time
	StoreCode     func(now time.Time) (int64, error)
	Logger        *slog.Logger
	Calendar      calendar
	ContentMatch  contentMatch
	Audit         *adminaudit.Log
}

type Module struct {
	onboarding  *onboarding.Service
	profile     *profile.Service
	suspension  *suspension.Service
	closing     *closing.Service
	governance  *governance.Service
	measure     *measure.Service
	kyc         *kyc.Service
	payout      *payout.Service
	purge       *purge.Service
	prospect    *prospect.Service
	views       *views.Service
	block       *block.Service
	shipProfile *shipprofile.Service
	devSeed     *devseed.Service
}

func New(d Deps) *Module {
	required.Deps("seller.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Identity": d.Identity == nil, "Media": d.Media == nil, "KYCMAC": d.KYCMAC == nil, "Payment": d.Payment == nil, "Registry": d.Registry == nil, "ProductStores": d.ProductStores == nil, "Now": d.Now == nil, "Calendar": d.Calendar == nil, "ContentMatch": d.ContentMatch == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Identity: d.Identity, Media: d.Media, KYCMAC: d.KYCMAC, Payment: d.Payment,
		Calendar: d.Calendar, ContentMatch: d.ContentMatch,
		Parties:  preservation.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: AccountLookup(d.DB)},
		Registry: kyc.RegistryOf(d.Registry), ProductStores: d.ProductStores, Now: d.Now, Logger: d.Logger, Audit: d.Audit,
	}
}

func newModule(d ports) *Module {
	if d.DB == nil || d.Events == nil || d.Jobs == nil || d.Identity == nil || d.Media == nil || d.KYCMAC == nil || d.ProductStores == nil || d.Registry == nil || d.Payment == nil {
		panic("seller: missing dependency")
	}
	if d.Now == nil {
		panic("seller: Now is required")
	}
	if d.Audit == nil {
		d.Audit = adminaudit.New(d.DB, d.Now)
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	exposures := exposure.New()
	suspensions := suspension.New(suspension.Deps{DB: d.DB, Events: d.Events, Jobs: d.Jobs, Parties: d.Parties, Now: d.Now})
	closings := closing.New(closing.Deps{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Identity: d.Identity, Suspensions: suspensions, Payment: d.Payment, Now: d.Now,
	})
	kycService := kyc.New(kyc.Deps{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Payment: d.Payment, Identity: d.Identity, MAC: d.KYCMAC, Registry: d.Registry, Now: d.Now, Logger: d.Logger,
	})
	return &Module{
		onboarding: onboarding.New(onboarding.Deps{
			DB: d.DB, Events: d.Events, Jobs: d.Jobs, Identity: d.Identity, Now: d.Now, StoreCode: d.StoreCode,
		}),
		profile: profile.New(profile.Deps{
			DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Exposure: exposures,
			Now: d.Now, Logger: d.Logger, Audit: d.Audit,
		}),
		suspension: suspensions,
		closing:    closings,
		governance: governance.New(governance.Deps{
			DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Identity: d.Identity, Now: d.Now, Logger: d.Logger,
		}),
		measure: measure.New(measure.Deps{
			DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Identity: d.Identity, Linked: kycService, Closing: closings, Suspensions: suspensions, Now: d.Now,
			Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Payment: d.Payment,
		}),
		kyc:    kycService,
		payout: payout.New(payout.Deps{DB: d.DB, Jobs: d.Jobs, Identities: kyc.NewFingerprints(d.KYCMAC)}),
		purge:  purge.New(purge.Deps{DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Payment: d.Payment, Now: d.Now, Parties: d.Parties}),
		prospect: prospect.New(prospect.Deps{
			DB: d.DB, Events: d.Events, Media: d.Media, Now: d.Now,
		}),
		block:       block.New(block.Deps{DB: d.DB, Jobs: d.Jobs, Now: d.Now, Parties: d.Parties}),
		shipProfile: shipprofile.New(shipprofile.Deps{DB: d.DB, Events: d.Events, Now: d.Now}),
		views:       views.New(views.Deps{DB: d.DB, ProductStores: d.ProductStores, Now: d.Now}),
		devSeed:     devseed.New(devseed.Deps{DB: d.DB, KYC: kycService, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Now: d.Now}),
	}
}

type Reader struct{ profile *profile.Service }

func NewReader(d *db.DB, now func() time.Time) *Reader {
	if d == nil || now == nil {
		panic("seller: NewReader missing dependency")
	}
	return &Reader{profile: profile.New(profile.Deps{DB: d, Now: now})}
}

func (r *Reader) Store(ctx context.Context, storeID int64) (Store, error) {
	return r.profile.Store(ctx, storeID)
}

type Status = model.Status

type Profile = model.Profile

type Store = model.Store

type Sanctions = model.Sanctions

func NoSanctions() *Sanctions { return model.NoSanctions() }

func SanctionedBy(measures ...EffectiveMeasure) *Sanctions { return model.SanctionedBy(measures...) }

type ExposableStore = model.ExposableStore

type PublicStore = model.PublicStore

type PublicStoreCursor = model.PublicStoreCursor

type ListPublicStoresInput = model.ListPublicStoresInput

type PublicStorePage = model.PublicStorePage

type CardStatus = model.CardStatus

type StoreCard = model.StoreCard

type StoreFacts = model.StoreFacts

const (
	CardOpen = model.CardOpen

	CardPaused = model.CardPaused

	CardClosed = model.CardClosed
)

func CardStatusValues() []CardStatus { return model.CardStatusValues() }

type Requirement = model.Requirement

const (
	RequirementActive = model.RequirementActive

	RequirementNotSuspended = model.RequirementNotSuspended

	RequirementOnboardingComplete = model.RequirementOnboardingComplete

	RequirementStoreName = model.RequirementStoreName

	RequirementLogo = model.RequirementLogo

	RequirementAddress = model.RequirementAddress

	RequirementNotClosing = model.RequirementNotClosing
)

func Requirements() []Requirement { return model.Requirements() }

const MissingRequirementsMetadataKey = model.MissingRequirementsMetadataKey

type CapabilityStatus = model.CapabilityStatus

const MaxBatchSize = model.MaxBatchSize

type ApplyInput = model.ApplyInput

type AgreementKind = model.AgreementKind

type Agreement = model.Agreement

type AgreementAcceptance = model.AgreementAcceptance

const (
	AgreementSellerTerms      = model.AgreementSellerTerms
	AgreementKYCPrivacyNotice = model.AgreementKYCPrivacyNotice
)

func CurrentAgreement(k AgreementKind) (Agreement, bool) {
	a, ok := model.CurrentAgreements[k]
	return a, ok
}

func AgreementKinds() []AgreementKind { return model.AgreementKinds() }

func CurrentApplyAcceptances() []AgreementAcceptance {
	return currentAcceptances(model.ApplyAgreements)
}

func CurrentKYCAcceptances() []AgreementAcceptance {
	return currentAcceptances(model.SubmitKYCAgreements)
}

func currentAcceptances(kinds []AgreementKind) []AgreementAcceptance {
	out := make([]AgreementAcceptance, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, AgreementAcceptance{Kind: k, Version: model.CurrentAgreements[k].Version})
	}
	return out
}

type UpdateProfileInput = model.UpdateProfileInput

type ClosedBy = model.ClosedBy

type Closure = model.Closure

type ClosingReason = model.ClosingReason

func WithdrawableByOwner(status Status, reasons []ClosingReason) bool {
	return model.WithdrawableByOwner(status, reasons)
}

type StoreOpening = model.StoreOpening

type OpeningBlocker = model.OpeningBlocker

type OpeningUnavailability = model.OpeningUnavailability

const (
	OpeningTerminated = model.OpeningTerminated

	OpeningSuspended = model.OpeningSuspended

	OpeningAccountDeleting = model.OpeningAccountDeleting

	OpeningStoreExists = model.OpeningStoreExists
)

func OpeningBlockerValues() []OpeningBlocker { return model.OpeningBlockerValues() }

type (
	Onboarding                = model.Onboarding
	OnboardingTask            = model.OnboardingTask
	OnboardingInput           = model.OnboardingInput
	OnboardingKYCRead         = model.OnboardingKYCRead
	OnboardingPaymentRead     = model.OnboardingPaymentRead
	OnboardingShippingFeeRead = model.OnboardingShippingFeeRead
	OnboardingTaskID          = model.OnboardingTaskID
	OnboardingTaskState       = model.OnboardingTaskState
	OnboardingAction          = model.OnboardingAction
)

const (
	OnboardingProfile = model.OnboardingProfile

	OnboardingPlatformReview = model.OnboardingPlatformReview

	OnboardingPaymentAccount        = model.OnboardingPaymentAccount
	OnboardingShippingFee           = model.OnboardingShippingFee
	OnboardingActionEditShippingFee = model.OnboardingActionEditShippingFee

	OnboardingCompleted = model.OnboardingCompleted
)

func OnboardingTasksOf(l uitext.Locale, in OnboardingInput) Onboarding {
	return model.OnboardingTasksOf(l, in)
}

func OnboardingTaskIDValues() []OnboardingTaskID { return model.OnboardingTaskIDValues() }

func OnboardingTaskStateValues() []OnboardingTaskState { return model.OnboardingTaskStateValues() }

func OnboardingActionValues() []OnboardingAction { return model.OnboardingActionValues() }

type StoreCursor = model.StoreCursor

type StoreListInput = model.StoreListInput

type StoreListItem = model.StoreListItem

type StorePage = model.StorePage

type StoreStats = model.StoreStats

const (
	ClosedByOwner = model.ClosedByOwner

	ClosedByTermination = model.ClosedByTermination

	ClosedByDeletion = model.ClosedByDeletion
)

func ClosedByValues() []ClosedBy { return model.ClosedByValues() }

const (
	Active = model.Active

	Closing = model.Closing

	Closed = model.Closed
)

func StatusValues() []Status { return model.StatusValues() }

type Capability = model.Capability

func Capabilities() []Capability { return model.Capabilities() }

func AllCapabilities() []Capability { return model.AllCapabilities() }

func ActiveCapabilities(statuses []CapabilityStatus) []Capability {
	return model.ActiveCapabilities(statuses)
}

func CapabilitiesOf(s Store) []CapabilityStatus {
	return model.CapabilitiesOf(s)
}

func Authorize(l uitext.Locale, s Store, c Capability) error { return model.Authorize(l, s, c) }

type Conditions = model.Conditions

const (
	CapAccountSelfRead = model.CapAccountSelfRead
	CapStorefrontWrite = model.CapStorefrontWrite
	CapProductManage   = model.CapProductManage
	CapOrderFulfill    = model.CapOrderFulfill
	CapOrderContract   = model.CapOrderContract
	CapMarketing       = model.CapMarketing
	CapContentContract = model.CapContentContract
	CapChatSend        = model.CapChatSend
	CapChatRead        = model.CapChatRead
	CapNotification    = model.CapNotification
	CapAccountClose    = model.CapAccountClose
	CapPublicListing   = model.CapPublicListing
)

func (m *Module) Apply(ctx context.Context, in ApplyInput) (Store, error) {
	return m.onboarding.Apply(ctx, in)
}

func (m *Module) StoreOpening(ctx context.Context, accountID int64) (StoreOpening, error) {
	return m.onboarding.Opening(ctx, accountID)
}

func (m *Module) CurrentStore(ctx context.Context, accountID int64) (Store, error) {
	return m.profile.CurrentStore(ctx, accountID)
}

func (m *Module) Store(ctx context.Context, storeID int64) (Store, error) {
	return m.profile.Store(ctx, storeID)
}

func (m *Module) StoreCurrency(ctx context.Context, storeID int64) (string, error) {
	return m.profile.StoreCurrency(ctx, storeID)
}

func (m *Module) StoresByIDs(ctx context.Context, storeIDs []int64) ([]Store, error) {
	return m.profile.StoresByIDs(ctx, storeIDs)
}

func (m *Module) ExposableStores(ctx context.Context, storeIDs []int64) ([]ExposableStore, error) {
	return m.profile.ExposableStores(ctx, storeIDs)
}

func (m *Module) PublicStores(ctx context.Context, storeIDs []int64) ([]Store, error) {
	return m.profile.PublicStores(ctx, storeIDs)
}

func (m *Module) PublicStoreByCode(ctx context.Context, storeCode int64) (PublicStore, error) {
	return m.profile.PublicStoreByCode(ctx, storeCode)
}

func (m *Module) ListPublicStores(ctx context.Context, in ListPublicStoresInput) (PublicStorePage, error) {
	return m.profile.ListPublicStores(ctx, in)
}

func (m *Module) StoreCards(ctx context.Context, storeIDs []int64) ([]StoreCard, error) {
	return m.profile.StoreCards(ctx, storeIDs)
}

func (m *Module) StoreFacts(ctx context.Context, storeID int64) (StoreFacts, error) {
	return m.profile.StoreFacts(ctx, storeID)
}

type StoreExposure = model.StoreExposure

func (m *Module) BatchStores(ctx context.Context, storeIDs []int64) ([]Store, error) {
	return m.profile.BatchStores(ctx, storeIDs)
}

func (m *Module) StoresWithExposure(ctx context.Context, storeIDs []int64) ([]StoreExposure, error) {
	return m.profile.StoresWithExposure(ctx, storeIDs)
}

func (m *Module) ResolvePrincipals(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
	return m.profile.ResolvePrincipals(ctx, storeIDs)
}

func (m *Module) StoreIDsByAccount(ctx context.Context, accountID int64) ([]int64, error) {
	return m.profile.StoreIDsByAccount(ctx, accountID)
}

func (m *Module) ExposableStoreIDsByCounty(ctx context.Context, countyCodes []string) (map[string][]int64, error) {
	return m.profile.ExposableStoreIDsByCounty(ctx, countyCodes)
}

func (m *Module) ActingStore(ctx context.Context, accountID int64, c Capability) (Store, error) {
	return m.suspension.ActingStore(ctx, accountID, c)
}

func (m *Module) UpdateProfile(ctx context.Context, in UpdateProfileInput, actor *delegatedactor.Actor) (Store, error) {
	return m.profile.UpdateProfile(ctx, in, actor)
}

func (m *Module) CompleteOnboarding(ctx context.Context, storeID, expectedVersion int64) (Store, error) {
	return m.profile.CompleteOnboarding(ctx, storeID, expectedVersion)
}

func (m *Module) CloseCurrent(ctx context.Context, accountID int64) (Store, error) {
	return m.closing.CloseCurrent(ctx, accountID)
}

func (m *Module) CancelClosing(ctx context.Context, accountID int64) (Store, error) {
	return m.closing.CancelClosing(ctx, accountID)
}

func (m *Module) ListClosingStores(ctx context.Context, afterStoreID int64, limit int) ([]StoreAccount, error) {
	return m.closing.ListClosingStores(ctx, afterStoreID, limit)
}

func (m *Module) StoreIsClosing(ctx context.Context, storeID int64) (bool, error) {
	return m.closing.StoreIsClosing(ctx, storeID)
}

func (m *Module) CancelsUnshippedOrders(ctx context.Context, storeID int64) (bool, error) {
	return m.closing.CancelsUnshippedOrders(ctx, storeID)
}

func StorePaymentTask(l uitext.Locale, s Store, p OnboardingPaymentRead) OnboardingTask {
	return model.StorePaymentTask(l, s, p)
}

func (m *Module) AccountStores(ctx context.Context, accountID int64) ([]Store, error) {
	return m.profile.AccountStores(ctx, accountID)
}

func (m *Module) CloseIfClosing(ctx context.Context, storeID int64) (bool, error) {
	return m.closing.CloseIfClosing(ctx, storeID)
}

func (m *Module) EffectTermination(ctx context.Context, measureID uuid.UUID) error {
	return m.closing.EffectTermination(ctx, measureID)
}

func (m *Module) ReconcileTerminations(ctx context.Context) (int, error) {
	return m.closing.ReconcileTerminations(ctx)
}

func (m *Module) AdminStores(ctx context.Context, in StoreListInput) (StorePage, error) {
	return m.profile.AdminList(ctx, in)
}

func (m *Module) AdminRevealContact(ctx context.Context, actor adminaudit.Actor, storeID int64, grounds reveal.ContactGrounds) (Store, error) {
	return m.profile.AdminRevealContact(ctx, actor, storeID, grounds)
}

func (m *Module) AdminStoreStats(ctx context.Context) (StoreStats, error) {
	return m.profile.AdminStats(ctx)
}

func (m *Module) LockForDeletion(ctx context.Context, storeID int64) error {
	return m.closing.Lock(ctx, storeID)
}

func (m *Module) LockNotRetired(ctx context.Context, storeID int64) error {
	return m.closing.LockNotRetired(ctx, storeID)
}

func (m *Module) LockOpen(ctx context.Context, storeIDs []int64) error {
	return m.profile.LockOpen(ctx, storeIDs)
}

type StoreAccount = model.StoreAccount

const MaxLiveStoresPage = model.MaxLiveStoresPage

func (m *Module) ListLiveStoreAccounts(ctx context.Context, afterStoreID int64, limit int) ([]StoreAccount, error) {
	return m.closing.ListLiveStoreAccounts(ctx, afterStoreID, limit)
}

func (m *Module) BeginDeletion(ctx context.Context, storeID int64) error {
	return m.closing.BeginDeletion(ctx, storeID)
}

func (m *Module) CloseForDeletion(ctx context.Context, storeID int64) error {
	return m.closing.CloseForDeletion(ctx, storeID)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	m.suspension.AddWorkers(workers)
	m.closing.AddWorkers(workers)
	m.measure.AddWorkers(workers)
	m.kyc.AddWorkers(workers)
	m.purge.AddWorkers(workers)
	m.profile.AddWorkers(workers)
	m.views.AddWorkers(workers)
	m.block.AddWorkers(workers)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	jobs := append(m.suspension.PeriodicJobs(), m.closing.PeriodicJobs()...)
	jobs = append(jobs, m.measure.PeriodicJobs()...)
	jobs = append(jobs, m.purge.PeriodicJobs()...)
	jobs = append(jobs, m.profile.PeriodicJobs()...)
	jobs = append(jobs, m.views.PeriodicJobs()...)
	jobs = append(jobs, m.block.PeriodicJobs()...)
	jobs = append(jobs, m.kyc.PeriodicJobs()...)
	return jobs
}

func (m *Module) StampFirstExposed(ctx context.Context) (int, error) {
	return m.profile.StampFirstExposed(ctx)
}

type DevSeedStore = devseed.Store

func (m *Module) SeedDevStores(ctx context.Context, stores []DevSeedStore, seedAccountIDs []int64) error {
	return m.devSeed.Seed(ctx, stores, seedAccountIDs)
}

func (m *Module) CheckDevSeed(ctx context.Context, stores []DevSeedStore, seedAccountIDs []int64) error {
	return m.devSeed.Check(ctx, stores, seedAccountIDs)
}

func (m *Module) PurgePII(ctx context.Context) (int, error) {
	return m.purge.Run(ctx)
}

func (m *Module) ExpireMeasure(ctx context.Context, measureID uuid.UUID, endsAt time.Time) error {
	return m.suspension.Expire(ctx, measureID, endsAt)
}

func (m *Module) MeasureLinkedAccountIDs(ctx context.Context, q db.DBTX, measureID uuid.UUID, accountID int64) ([]int64, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("seller: measure linked account IDs require the caller's transaction")
	}
	if q == nil || measureID == uuid.Nil() || accountID <= 0 {
		return nil, errors.New("seller: invalid measure linked account ID query")
	}
	return m.kyc.MeasureLinkedAccountIDs(ctx, q, measureID, accountID)
}

func (m *Module) CloseEndedMeasureRequests(ctx context.Context) (int, error) {
	return m.measure.CloseEndedRequests(ctx)
}

func (m *Module) ReconcileSuspensions(ctx context.Context) (int, error) {
	return m.suspension.Reconcile(ctx)
}

func AccountLookup(database *db.DB) func(context.Context, []int64) (map[int64]int64, error) {
	return profile.AccountLookup(database)
}
